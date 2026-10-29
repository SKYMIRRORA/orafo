package data

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func TestMediaCandidateRecheckPGOriginalIssuesIndependentActorActualBytesAndOriginalUsage(t *testing.T) {
	for _, media := range []struct{ name, mime, track string }{{"image", "image/png", "video"}, {"audio", "audio/wav", "audio"}, {"video", "video/mp4", "video"}} {
		t.Run(media.name, func(t *testing.T) {
			f := newTimelineFixture(t)
			s, p, pr := f.store, f.actor, f.project
			ctx := context.Background()
			// Fixed-byte fixtures exercise the exact source and command gates.
			// The human observation statements below are synthetic declarations,
			// never an assertion that the test process watched or heard media.
			if media.track == "audio" {
				if _, e := s.Pool.Exec(ctx, `UPDATE tracks SET kind='audio' WHERE id=$1`, f.track); e != nil {
					t.Fatal(e)
				}
			}
			files := map[string]string{}
			s.MediaCandidateVerifier = func(ctx context.Context, row domain.Row) error {
				file := files[domain.String(row, "id")]
				sum, n, e := objectstore.HashFileContext(ctx, file)
				if e != nil || sum != domain.String(row, "sha256") || n != int64(domain.Number(row, "size")) {
					return domain.E("media_review_source_changed", "actual owned fixture bytes changed")
				}
				return nil
			}
			register := func(label string) (string, string) {
				t.Helper()
				asset, take := domain.ID(), domain.ID()
				body := []byte("exact-owned-recheck-byte-fixture:" + media.name + ":" + label)
				path := filepath.Join(t.TempDir(), "original")
				if e := os.WriteFile(path, body, 0600); e != nil {
					t.Fatal(e)
				}
				files[asset] = path
				duration := 8000
				if media.name == "image" {
					duration = 0
				}
				_, e := executeWithEditLeases(t, s, ctx, p, envelope(p, pr, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": label, "mime_type": media.mime, "size": len(body), "sha256": Hash(string(body)), "storage_key": "owned-recheck-" + asset, "duration_ms": duration}, "take": domain.Row{"id": take, "entity_id": f.entity, "asset_id": asset, "label": label}}, []string{f.entity}, nil))
				if e != nil {
					t.Fatal(e)
				}
				return asset, take
			}
			_, originalTake := register("original issue media")
			candidateAsset, candidateTake := register("explicit repair candidate")
			src, e := s.MediaCandidateSource(ctx, p, pr.ID, pr.BranchID, f.a, originalTake)
			if e != nil {
				t.Fatal(e)
			}
			observation := func() domain.MediaReviewObservationEvidence {
				v := domain.MediaReviewObservationEvidence{Playback: domain.MediaReviewPlayback{Loaded: true, Coverage: []domain.MediaReviewCoverage{}}, Picture: domain.MediaReviewObservation{State: "not_reviewed"}, Sound: domain.MediaReviewObservation{State: "not_reviewed"}}
				if media.name != "image" {
					v.Playback.Coverage = []domain.MediaReviewCoverage{{StartTick: 0, EndTick: 8000}}
				}
				if media.track == "video" {
					v.Picture = domain.MediaReviewObservation{State: "observed", Text: "synthetic human fixture picture declaration"}
				}
				if media.name != "image" {
					v.Sound = domain.MediaReviewObservation{State: "observed", Text: "synthetic human fixture sound declaration"}
				}
				return v
			}
			window := domain.MediaReviewWindow{Kind: "range", StartTick: 0, EndTick: 8000, Timebase: 1000}
			if media.name == "image" {
				window.Kind = "still"
				window.EndTick = 0
			}
			o := observation()
			original := domain.MediaCandidateReview{SchemaVersion: 1, Source: src.Pin, Window: window, Playback: o.Playback, Picture: o.Picture, Sound: o.Sound, Decision: "needs_changes", Issues: []string{"Original fixed issue one", "Original fixed issue two"}, Confirmed: true, Reason: "Synthetic human issue declaration"}
			originalID := domain.ID()
			originalCommand := envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": originalID, "document": asRow(original)}, []string{f.entity}, map[string]int64{originalID: 0})
			if _, e = s.Execute(ctx, p, originalCommand); e != nil {
				t.Fatal(e)
			}
			var originalBytes []byte
			if e = s.Pool.QueryRow(ctx, `SELECT document FROM media_candidate_reviews WHERE id=$1`, originalID).Scan(&originalBytes); e != nil {
				t.Fatal(e)
			}
			bob := collabMember(t, s, p, "editor")
			pin := domain.MediaCandidateReviewUsePin{ID: originalID, Revision: 1, Digest: domain.MediaCandidateReviewDigest(original)}
			fixed, e := s.MediaCandidateRecheckSource(ctx, bob, pr.ID, pr.BranchID, pin, candidateTake)
			if e != nil || !fixed.Independent || len(fixed.OriginalSnapshot.Issues) != 2 {
				t.Fatal(fixed, e)
			}
			candidate := domain.MediaCandidateReview{SchemaVersion: 1, Source: fixed.CandidatePin, Window: window, Playback: o.Playback, Picture: o.Picture, Sound: o.Sound, Decision: "usable", Issues: []string{}, Confirmed: true, Reason: "Synthetic independent human repair declaration", Recheck: &domain.MediaCandidateRecheck{OriginalReview: pin, OriginalSnapshot: fixed.OriginalSnapshot, OriginalObservation: observation(), Mapping: domain.MediaReviewRepairMapping{OriginalWindow: window, CandidateWindow: window, Evidence: "Explicit complete original window maps to complete candidate window"}, Resolutions: []domain.MediaReviewIssueResolution{}}}
			for _, issue := range fixed.OriginalSnapshot.Issues {
				candidate.Recheck.Resolutions = append(candidate.Recheck.Resolutions, domain.MediaReviewIssueResolution{IssueID: issue.IssueID, State: "supported", Evidence: "Synthetic human declaration supporting this exact issue within fixed range"})
			}
			save := func(actor Principal, d domain.MediaCandidateReview) (MediaCandidateReviewView, domain.Command) {
				t.Helper()
				id := domain.ID()
				c := envelope(actor, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": id, "document": asRow(d)}, []string{f.entity}, map[string]int64{id: 0})
				if _, e := s.Execute(ctx, actor, c); e != nil {
					t.Fatal(e)
				}
				v, e := s.MediaCandidateReview(ctx, actor, pr.ID, pr.BranchID, id)
				if e != nil {
					t.Fatal(e)
				}
				return v, c
			}
			self, _ := save(p, candidate)
			if self.RecheckAssessment == nil || self.RecheckAssessment.Status != "self_checked" || self.RecheckAssessment.Independent {
				t.Fatal("self check became independent support", self)
			}
			independent, command := save(bob, candidate)
			if independent.RecheckAssessment == nil || independent.RecheckAssessment.Status != "independently_supported" || !independent.RecheckAssessment.OriginalCurrent {
				t.Fatal("real exact independent recheck missing", independent)
			}
			receipt, e := s.MediaCandidateReviewCommandReceipt(ctx, bob, pr.ID, pr.BranchID, command.CommandID)
			if e != nil || receipt.RequestHash == "" || receipt.Result.CommandID != command.CommandID {
				t.Fatal(receipt, e)
			}
			replayed, e := s.Execute(ctx, bob, command)
			if e != nil || !replayed.Replayed {
				t.Fatal("original save ID was redispatched or not replayed", replayed, e)
			}
			if _, e = s.MediaCandidateReviewCommandReceipt(ctx, p, pr.ID, pr.BranchID, command.CommandID); e == nil {
				t.Fatal("another human recovered this person's private full command")
			}
			var unchanged []byte
			if e = s.Pool.QueryRow(ctx, `SELECT document FROM media_candidate_reviews WHERE id=$1`, originalID).Scan(&unchanged); e != nil || !reflect.DeepEqual(unchanged, originalBytes) {
				t.Fatal("recheck rewrote original issue review", e)
			}
			clone := func() domain.MediaCandidateReview {
				var d domain.MediaCandidateReview
				b, _ := json.Marshal(candidate)
				_ = json.Unmarshal(b, &d)
				return d
			}
			for _, variant := range []string{"changed-original-text", "incomplete-resolution", "wrong-map", "drop-original-observation"} {
				d := clone()
				switch variant {
				case "changed-original-text":
					d.Recheck.OriginalSnapshot.Issues[0].Text = "forged issue"
					d.Recheck.OriginalSnapshot.Issues[0].IssueID = domain.MediaReviewIssueID(pin, 0, "forged issue")
					d.Recheck.Resolutions[0].IssueID = d.Recheck.OriginalSnapshot.Issues[0].IssueID
				case "incomplete-resolution":
					d.Recheck.Resolutions = d.Recheck.Resolutions[:1]
				case "wrong-map":
					d.Recheck.Mapping.CandidateWindow.EndTick++
				case "drop-original-observation":
					d.Recheck.OriginalObservation.Playback.Loaded = false
				}
				id := domain.ID()
				_, e := s.Execute(ctx, bob, envelope(bob, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": id, "document": asRow(d)}, []string{f.entity}, map[string]int64{id: 0}))
				if e == nil {
					t.Fatal("invalid original issue closure saved", variant)
				}
			}
			newIssue := clone()
			newIssue.Issues = []string{"A real new issue remains"}
			open, _ := save(bob, newIssue)
			if open.RecheckAssessment.Status != "needs_revision" {
				t.Fatal("new issues falsely closed original recheck", open.RecheckAssessment)
			}
			// Referencing any recheck still uses the original clip.replaceTake and
			// receipt; self-check and unresolved rows may not satisfy its guard.
			use := func(review MediaCandidateReviewView) domain.Command {
				c := envelope(bob, pr, "clip.replaceTake", domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": candidateTake, "sourceMap": domain.Row{"oldStartTick": 1000, "oldEndTick": 5000, "newStartTick": 2000, "newEndTick": 6000, "evidence": "Explicit one-use fixed source correspondence"}, "mediaReview": domain.Row{"id": review.ID, "revision": review.Revision, "digest": review.Digest}}, []string{f.entity}, map[string]int64{f.a: fixed.CandidatePin.UsageRevision, review.ID: review.Revision})
				c.Scope.UsageIDs = []string{f.a}
				return c
			}
			// Setup used the owner's real Timeline client. Release only its own
			// exact lease before the independently authenticated editor acquires
			// a new proof; never force-take over or delete a held lease in SQL.
			seed := p.UserID + ":" + pr.ID + ":" + pr.BranchID
			ownerClient := uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String()
			lease, e := s.EditLease(ctx, p, pr.ID, "timeline", fixed.CandidatePin.TimelineID)
			if e != nil {
				t.Fatal(e)
			}
			if lease.ClientID != "" {
				if lease.ClientID != ownerClient {
					t.Fatal("setup lease belongs to another client", lease)
				}
				_, e = s.ApplyLeaseAction(ctx, p, pr.ID, "timeline", fixed.CandidatePin.TimelineID, domain.LeaseAction{OperationID: domain.ID(), Action: "release", ClientID: ownerClient, ClientToken: Hash("test-client:" + seed), Token: Hash("test-lease:" + seed), ExpectedGeneration: lease.Generation})
				if e != nil {
					t.Fatal(e)
				}
				lease, e = s.EditLease(ctx, p, pr.ID, "timeline", fixed.CandidatePin.TimelineID)
				if e != nil || lease.ClientID != "" {
					t.Fatal("owner setup lease was not released", lease, e)
				}
			}
			for _, v := range []MediaCandidateReviewView{self, open} {
				if _, e := executeWithEditLeases(t, s, ctx, bob, use(v)); e == nil {
					t.Fatal("non-independent or open recheck passed adoption guard")
				}
			}
			// The record cannot shed its lineage to bypass the independent gate.
			stripped := clone()
			stripped.Recheck = nil
			if _, e = s.Execute(ctx, bob, envelope(bob, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": independent.ID, "document": asRow(stripped)}, []string{f.entity}, map[string]int64{independent.ID: 1})); e == nil {
				t.Fatal("existing recheck discarded its original issue lineage")
			}
			original.Reason = "Original author explicitly revised this issue declaration"
			if _, e = s.Execute(ctx, p, envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": originalID, "document": asRow(original)}, []string{f.entity}, map[string]int64{originalID: 1})); e != nil {
				t.Fatal(e)
			}
			historic, e := s.MediaCandidateReview(ctx, bob, pr.ID, pr.BranchID, independent.ID)
			if e != nil || historic.RecheckAssessment.Status != "source_changed" || historic.Document.Recheck.OriginalSnapshot.Issues[0].Text != "Original fixed issue one" {
				t.Fatal("original CAS edit erased history or kept old recheck current", historic, e)
			}
			if _, e = executeWithEditLeases(t, s, ctx, bob, use(independent)); e == nil {
				t.Fatal("stale original review revision passed recheck adoption")
			}
			pin = domain.MediaCandidateReviewUsePin{ID: originalID, Revision: 2, Digest: domain.MediaCandidateReviewDigest(original)}
			fixed, e = s.MediaCandidateRecheckSource(ctx, bob, pr.ID, pr.BranchID, pin, candidateTake)
			if e != nil {
				t.Fatal(e)
			}
			candidate.Recheck.OriginalReview = pin
			candidate.Recheck.OriginalSnapshot = fixed.OriginalSnapshot
			for i, issue := range fixed.OriginalSnapshot.Issues {
				candidate.Recheck.Resolutions[i].IssueID = issue.IssueID
			}
			independent, _ = save(bob, candidate)
			body, e := os.ReadFile(files[candidateAsset])
			if e != nil {
				t.Fatal(e)
			}
			bad := append([]byte(nil), body...)
			bad[0] = 'X'
			if e = os.WriteFile(files[candidateAsset], bad, 0600); e != nil {
				t.Fatal(e)
			}
			if _, e = executeWithEditLeases(t, s, ctx, bob, use(independent)); e == nil {
				t.Fatal("changed actual repair bytes passed independent support")
			}
			if e = os.WriteFile(files[candidateAsset], body, 0600); e != nil {
				t.Fatal(e)
			}
			if _, e = executeWithEditLeases(t, s, ctx, bob, use(independent)); e != nil {
				t.Fatal(e)
			}
			a, b := findTimelineClip(t, f.snapshot(t), f.a), findTimelineClip(t, f.snapshot(t), f.b)
			if a["takeId"] != candidateTake || b["takeId"] != f.take {
				t.Fatal("independent recheck changed another usage", a, b)
			}
			v, e := s.MediaCandidateReview(ctx, bob, pr.ID, pr.BranchID, independent.ID)
			if e != nil || v.Current || v.RecheckAssessment.Status != "source_changed" {
				t.Fatal("adopted historical review was reported current", v, e)
			}
			var runs int
			if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
				t.Fatal("human recheck dispatched model work", runs, e)
			}
		})
	}
}

func TestMediaCandidateRecheckPGOriginalReviewRemainsLockedThroughCommitGate(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	files := map[string]string{}
	verify := func(ctx context.Context, row domain.Row) error {
		sum, n, e := objectstore.HashFileContext(ctx, files[domain.String(row, "id")])
		if e != nil || sum != domain.String(row, "sha256") || n != int64(domain.Number(row, "size")) {
			return domain.E("media_review_source_changed", "actual source mismatch")
		}
		return nil
	}
	s.MediaCandidateVerifier = verify
	register := func(label string) (string, string) {
		t.Helper()
		asset, take := domain.ID(), domain.ID()
		body := []byte("owned recheck row lock byte fixture:" + label)
		path := filepath.Join(t.TempDir(), "source")
		if e := os.WriteFile(path, body, 0600); e != nil {
			t.Fatal(e)
		}
		files[asset] = path
		_, e := executeWithEditLeases(t, s, ctx, p, envelope(p, pr, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": label, "mime_type": "image/png", "size": len(body), "sha256": Hash(string(body)), "storage_key": "owned-recheck-" + asset}, "take": domain.Row{"id": take, "entity_id": f.entity, "asset_id": asset, "label": label}}, []string{f.entity}, nil))
		if e != nil {
			t.Fatal(e)
		}
		return asset, take
	}
	originalAsset, oldTake := register("original")
	_, newTake := register("repair")
	src, e := s.MediaCandidateSource(ctx, p, pr.ID, pr.BranchID, f.a, oldTake)
	if e != nil {
		t.Fatal(e)
	}
	obs := domain.MediaReviewObservationEvidence{Playback: domain.MediaReviewPlayback{Loaded: true, Coverage: []domain.MediaReviewCoverage{}}, Picture: domain.MediaReviewObservation{State: "observed", Text: "synthetic human still declaration"}, Sound: domain.MediaReviewObservation{State: "not_reviewed"}}
	window := domain.MediaReviewWindow{Kind: "still", Timebase: 1000}
	d := domain.MediaCandidateReview{SchemaVersion: 1, Source: src.Pin, Window: window, Playback: obs.Playback, Picture: obs.Picture, Sound: obs.Sound, Decision: "needs_changes", Issues: []string{"original fixed issue"}, Confirmed: true, Reason: "synthetic human fixture"}
	id := domain.ID()
	if _, e = s.Execute(ctx, p, envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": id, "document": asRow(d)}, []string{f.entity}, map[string]int64{id: 0})); e != nil {
		t.Fatal(e)
	}
	ref := domain.MediaCandidateReviewUsePin{ID: id, Revision: 1, Digest: domain.MediaCandidateReviewDigest(d)}
	source, e := s.MediaCandidateRecheckSource(ctx, p, pr.ID, pr.BranchID, ref, newTake)
	if e != nil {
		t.Fatal(e)
	}
	d.Source = source.CandidatePin
	d.Decision = "usable"
	d.Issues = []string{}
	d.Recheck = &domain.MediaCandidateRecheck{OriginalReview: ref, OriginalSnapshot: source.OriginalSnapshot, OriginalObservation: obs, Mapping: domain.MediaReviewRepairMapping{OriginalWindow: window, CandidateWindow: window, Evidence: "exact still source correspondence"}, Resolutions: []domain.MediaReviewIssueResolution{{IssueID: source.OriginalSnapshot.Issues[0].IssueID, State: "supported", Evidence: "synthetic human fixture comparison"}}}
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	s.MediaCandidateVerifier = func(ctx context.Context, row domain.Row) error {
		if e := verify(ctx, row); e != nil {
			return e
		}
		if domain.String(row, "id") == originalAsset {
			once.Do(func() { close(entered) })
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	}
	newID := domain.ID()
	done := make(chan error, 1)
	go func() {
		_, e := s.Execute(ctx, p, envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": newID, "document": asRow(d)}, []string{f.entity}, map[string]int64{newID: 0}))
		done <- e
	}()
	select {
	case <-entered:
	case e := <-done:
		t.Fatal("did not reach original source gate", e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, `SET LOCAL lock_timeout='100ms'`); e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(ctx, `UPDATE media_candidate_reviews SET revision=revision+1 WHERE id=$1`, id)
	_ = tx.Rollback(ctx)
	var pe *pgconn.PgError
	if !errors.As(e, &pe) || pe.Code != "55P03" {
		t.Fatal("original review changed before recheck commit gate", e)
	}
	close(release)
	released = true
	if e = <-done; e != nil {
		t.Fatal(e)
	}
}
