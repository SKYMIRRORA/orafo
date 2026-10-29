package data

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestMediaCandidateReviewPGDependenciesStayLockedThroughActualByteGate(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	asset, take := domain.ID(), domain.ID()
	body := []byte("actual fixed media byte gate")
	file := filepath.Join(t.TempDir(), "original")
	if e := os.WriteFile(file, body, 0600); e != nil {
		t.Fatal(e)
	}
	verify := func(ctx context.Context, row domain.Row) error {
		sum, n, e := objectstore.HashFileContext(ctx, file)
		if e != nil || sum != domain.String(row, "sha256") || n != int64(domain.Number(row, "size")) {
			return domain.E("media_review_source_changed", "actual mismatch")
		}
		return nil
	}
	s.MediaCandidateVerifier = verify
	_, e := executeWithEditLeases(t, s, ctx, p, envelope(p, pr, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "lock-source.mp4", "mime_type": "video/mp4", "size": len(body), "sha256": Hash(string(body)), "storage_key": "owned-lock-fixture", "duration_ms": 8000}, "take": domain.Row{"id": take, "entity_id": f.entity, "asset_id": asset, "label": "original lock source"}}, []string{f.entity}, nil))
	if e != nil {
		t.Fatal(e)
	}
	src, e := s.MediaCandidateSource(ctx, p, pr.ID, pr.BranchID, f.a, take)
	if e != nil {
		t.Fatal(e)
	}
	d := domain.MediaCandidateReview{SchemaVersion: 1, Source: src.Pin, Window: domain.MediaReviewWindow{Kind: "range", StartTick: 0, EndTick: 8000, Timebase: 1000}, Playback: domain.MediaReviewPlayback{Loaded: true, Coverage: []domain.MediaReviewCoverage{{StartTick: 0, EndTick: 8000}}}, Picture: domain.MediaReviewObservation{State: "observed", Text: "本人明确的合成夹具画面声明"}, Sound: domain.MediaReviewObservation{State: "observed", Text: "同范围声音的合成夹具人审声明"}, Decision: "usable", Issues: []string{}, Confirmed: true, Reason: "测试并发来源边界"}
	entered, release := make(chan struct{}), make(chan struct{})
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
		close(entered)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	reviewID := domain.ID()
	save := envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": reviewID, "document": asRow(d)}, []string{f.entity}, map[string]int64{reviewID: 0})
	done := make(chan error, 1)
	go func() { _, e := s.Execute(ctx, p, save); done <- e }()
	select {
	case <-entered:
	case e := <-done:
		t.Fatal("save did not reach real-byte gate", e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for _, tc := range []struct {
		name, sql string
		args      []any
	}{
		{"reject candidate", `UPDATE takes SET status='rejected',revision=revision+1 WHERE id=$1`, []any{take}},
		{"change provenance", `UPDATE takes SET provenance='{"changed":true}',revision=revision+1 WHERE id=$1`, []any{take}},
		{"lock target track", `UPDATE tracks SET locked=true,revision=revision+1 WHERE id=$1`, []any{f.track}},
		{"insert absent trash record", `INSERT INTO asset_trash(asset_id,workspace_id,trashed,revision,updated_by) VALUES($1,$2,true,1,$3)`, []any{asset, p.WorkspaceID, p.UserID}},
	} {
		tx, e := s.Pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, `SET LOCAL lock_timeout='100ms'`); e != nil {
			tx.Rollback(ctx)
			t.Fatal(e)
		}
		_, e = tx.Exec(ctx, tc.sql, tc.args...)
		tx.Rollback(ctx)
		var pe *pgconn.PgError
		if !errors.As(e, &pe) || pe.Code != "55P03" {
			t.Fatalf("%s changed during media commit gate: %v", tc.name, e)
		}
	}
	// The public trash endpoint's workspace -> project -> asset order must
	// also stop behind the original aggregate while the review is committing.
	if _, e = s.ChangeAssetTrash(ctx, p, asset, AssetTrashInput{RequestID: domain.ID(), Action: "trash", ExpectedRevision: 0}); e == nil {
		t.Fatal("public trash crossed held project gate")
	}
	close(release)
	released = true
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	s.MediaCandidateVerifier = verify
	var status string
	if e = s.Pool.QueryRow(ctx, `SELECT status FROM takes WHERE id=$1`, take).Scan(&status); e != nil || status == "rejected" {
		t.Fatal(status, e)
	}
	// A rejection committed after our transaction is visible to the next use.
	if _, e = s.Pool.Exec(ctx, `UPDATE takes SET status='rejected',revision=revision+1 WHERE id=$1`, take); e != nil {
		t.Fatal(e)
	}
	use := envelope(p, pr, "clip.replaceTake", domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": take, "sourceMap": domain.Row{"oldStartTick": 1000, "oldEndTick": 5000, "newStartTick": 2000, "newEndTick": 6000, "evidence": "明确对应"}, "mediaReview": domain.Row{"id": reviewID, "revision": 1, "digest": domain.MediaCandidateReviewDigest(d)}}, []string{f.entity}, map[string]int64{f.a: src.Pin.UsageRevision, reviewID: 1})
	use.Scope.UsageIDs = []string{f.a}
	if _, e = executeWithEditLeases(t, s, ctx, p, use); e == nil {
		t.Fatal("post-commit candidate rejection was ignored")
	}
}

func TestMediaCandidateReviewPGOriginalBytesScopeHumanReceiptAndExactUsage(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	asset, take := domain.ID(), domain.ID()
	body := []byte("byte-identity fixture; decoded playback is separately HTTP/browser verified")
	file := filepath.Join(t.TempDir(), "original")
	if e := os.WriteFile(file, body, 0600); e != nil {
		t.Fatal(e)
	}
	sum := Hash(string(body))
	s.MediaCandidateVerifier = func(ctx context.Context, row domain.Row) error {
		actual, n, e := objectstore.HashFileContext(ctx, file)
		if e != nil || actual != domain.String(row, "sha256") || n != int64(domain.Number(row, "size")) {
			return domain.E("media_review_source_changed", "actual byte mismatch")
		}
		return nil
	}
	_, e := executeWithEditLeases(t, s, ctx, p, envelope(p, pr, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "exact-byte-fixture.mp4", "mime_type": "video/mp4", "size": len(body), "sha256": sum, "storage_key": "owned-byte-fixture", "duration_ms": 8000}, "take": domain.Row{"id": take, "entity_id": f.entity, "asset_id": asset, "label": "new exact candidate"}}, []string{f.entity}, nil))
	if e != nil {
		t.Fatal(e)
	}
	src, e := s.MediaCandidateSource(ctx, p, pr.ID, pr.BranchID, f.a, take)
	if e != nil {
		t.Fatal(e)
	}
	d := domain.MediaCandidateReview{SchemaVersion: 1, Source: src.Pin, Window: domain.MediaReviewWindow{Kind: "range", StartTick: 0, EndTick: 8000, Timebase: 1000}, Playback: domain.MediaReviewPlayback{Loaded: true, Coverage: []domain.MediaReviewCoverage{{StartTick: 0, EndTick: 8000}}}, Picture: domain.MediaReviewObservation{State: "observed", Text: "本人检查了固定范围画面"}, Sound: domain.MediaReviewObservation{State: "not_reviewed"}, Decision: "usable", Issues: []string{"声音仍未核对，不用于声音轨"}, Confirmed: true, Reason: "只明确使用到当前画面轨"}
	// The actual render can use a video track's embedded sound. Neither a
	// picture-only declaration nor unverified metadata claiming silence may
	// license adoption; they must leave the original usage and selection alone.
	for _, metadata := range []string{`{}`, `{"hasAudio":false,"streams":[]}`} {
		if _, e = s.Pool.Exec(ctx, `UPDATE assets SET metadata=$2 WHERE id=$1`, asset, metadata); e != nil {
			t.Fatal(e)
		}
		deniedID := domain.ID()
		denied := envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": deniedID, "document": asRow(d)}, []string{f.entity}, map[string]int64{deniedID: 0})
		if _, e = s.Execute(ctx, p, denied); e == nil {
			t.Fatal("video picture-only review accepted as usable", metadata)
		}
		var count int
		if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM media_candidate_reviews WHERE id=$1`, deniedID).Scan(&count); e != nil || count != 0 {
			t.Fatal("invalid review persisted", count, e)
		}
	}
	d.Sound = domain.MediaReviewObservation{State: "observed", Text: "本人已核对同一固定范围的原声音，保留实际问题"}
	d.Issues = []string{"已核对的片段仍有节奏问题，采用不关闭该问题"}
	d.Reason = "明确核对同范围的画面和原声音"
	id := domain.ID()
	save := envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": id, "document": asRow(d)}, []string{f.entity}, map[string]int64{id: 0})
	result, e := s.Execute(ctx, p, save)
	if e != nil {
		t.Fatal(e)
	}
	if result.Revisions[id] != 1 {
		t.Fatal(result)
	}
	receipt, e := s.MediaCandidateReviewCommandReceipt(ctx, p, pr.ID, pr.BranchID, save.CommandID)
	if e != nil || receipt.Result.CommandID != save.CommandID {
		t.Fatal(receipt, e)
	}
	bob := collabMember(t, s, p, "editor")
	if _, e = s.MediaCandidateReview(ctx, bob, pr.ID, pr.BranchID, id); e != nil {
		t.Fatal("project review is intentionally readable", e)
	}
	if _, e = s.MediaCandidateReviewCommandReceipt(ctx, bob, pr.ID, pr.BranchID, save.CommandID); e == nil {
		t.Fatal("Bob cannot recover author's full command as his own")
	}
	if _, e = s.Execute(ctx, bob, envelope(bob, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": id, "document": asRow(d)}, []string{f.entity}, map[string]int64{id: 1})); e == nil {
		t.Fatal("Bob overwrote original human declaration")
	}
	forged := d
	forged.Source.SHA256 = strings.Repeat("f", 64)
	bad := envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": domain.ID(), "document": asRow(forged)}, []string{f.entity}, map[string]int64{})
	var badPayload domain.MediaCandidateReviewSaveInput
	_ = json.Unmarshal(bad.Payload, &badPayload)
	bad.ExpectedRevisions[badPayload.ID] = 0
	if _, e = s.Execute(ctx, p, bad); e == nil {
		t.Fatal("client-supplied SHA trusted")
	}
	useBody := domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": take, "sourceMap": domain.Row{"oldStartTick": 1000, "oldEndTick": 5000, "newStartTick": 2000, "newEndTick": 6000, "evidence": "本次明确原四秒对应新候选2至6秒"}, "mediaReview": domain.Row{"id": id, "revision": 1, "digest": domain.MediaCandidateReviewDigest(d)}}
	use := envelope(p, pr, "clip.replaceTake", useBody, []string{f.entity}, map[string]int64{f.a: src.Pin.UsageRevision, id: 1})
	use.Scope.UsageIDs = []string{f.a}
	// A forged client cannot widen a real review to an unreviewed range.
	limited := d
	limited.Window.StartTick = 3000
	limited.Window.EndTick = 6000
	limitedID := domain.ID()
	if _, e = s.Execute(ctx, p, envelope(p, pr, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": limitedID, "document": asRow(limited)}, []string{f.entity}, map[string]int64{limitedID: 0})); e != nil {
		t.Fatal(e)
	}
	limitedUse := use
	limitedUse.CommandID = domain.ID()
	limitedUse.ExpectedRevisions = map[string]int64{f.a: src.Pin.UsageRevision, limitedID: 1}
	limitedBody := cloneTimelineRow(useBody)
	limitedBody["mediaReview"] = domain.Row{"id": limitedID, "revision": 1, "digest": domain.MediaCandidateReviewDigest(limited)}
	limitedUse.Payload, _ = json.Marshal(limitedBody)
	if _, e = executeWithEditLeases(t, s, ctx, p, limitedUse); e == nil {
		t.Fatal("use exceeded confirmed window")
	}
	changed := append([]byte(nil), body...)
	changed[0] = 'X'
	if e = os.WriteFile(file, changed, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = executeWithEditLeases(t, s, ctx, p, use); e == nil {
		t.Fatal("changed real file admitted")
	}
	if e = os.WriteFile(file, body, 0600); e != nil {
		t.Fatal(e)
	}
	// A rejected command keeps its original admission receipt. Use a fresh
	// explicit command after restoring the exact bytes, never replay it as new.
	use.CommandID = domain.ID()
	result, e = executeWithEditLeases(t, s, ctx, p, use)
	if e != nil {
		t.Fatal(e)
	}
	a := findTimelineClip(t, f.snapshot(t), f.a)
	b := findTimelineClip(t, f.snapshot(t), f.b)
	if a["takeId"] != take || b["takeId"] != f.take || timelineTick(a, "sourceInTick") != 2000 || timelineTick(a, "durationTick") != 4000 || domain.Number(a, "volume") != 1 {
		t.Fatal(a, b)
	}
	var selected int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE id=ANY($1::uuid[]) AND selected`, []string{f.take, take}).Scan(&selected); e != nil || selected != 0 {
		t.Fatal("Timeline use changed selected node take", selected, e)
	}
	full, e := s.CommandReceipt(ctx, p, pr.ID, pr.BranchID, use.CommandID)
	if e != nil || full.Result == nil || full.Result.CommandID != use.CommandID {
		t.Fatal(full, e)
	}
	v, e := s.MediaCandidateReview(ctx, p, pr.ID, pr.BranchID, id)
	if e != nil || v.Current {
		t.Fatal("review remains historical after usage revision changes", v, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, bob.WorkspaceID, bob.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.MediaCandidateReview(ctx, bob, pr.ID, pr.BranchID, id); e == nil {
		t.Fatal("revoked member read historical human declaration")
	}
	var runs int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
		t.Fatal(runs, e)
	}
}
