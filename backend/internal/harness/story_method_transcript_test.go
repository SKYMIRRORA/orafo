package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/assets"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/transcription"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Explicit synthetic ASR adapter, but the original transcription activity reads
// and trims actual registered PCM bytes and durably saves its real receipt.
type storyASRFixture struct {
	t     *testing.T
	calls int
}

func (f *storyASRFixture) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (f *storyASRFixture) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	f.calls++
	if in.DurationMillis != 4000 || len(in.Data) < 128000 || string(in.Data[:4]) != "RIFF" {
		f.t.Fatal("ASR did not receive actual complete trimmed audio")
	}
	return gateway.Transcript{Text: "她在渡口，举起雨伞。", Duration: 4, ProviderRequestID: "synthetic-story-asr-receipt", Speakers: 1, Segments: []gateway.TranscriptSegment{{ID: 0, Start: 0.10, End: 1.8, Speaker: "narrator", Text: "她在渡口，"}, {ID: 1, Start: 1.9, End: 3.8, Speaker: "narrator", Text: "举起雨伞。"}}}, nil
}

func storyVerifyTranscriptAndEditGate(t *testing.T, f *promptFixture, parent string, target domain.FilmEntityRefV1, usage domain.FilmUsageUpsertInputV1, assetID string) {
	t.Helper()
	ctx := context.Background()
	groupAction := func() StoryMethodGroupActionV1 {
		a := storyItemAction(t, f, parent, 4)
		return StoryMethodGroupActionV1{SchemaVersion: 1, InvocationID: parent, MessageID: domain.ID(), BranchID: f.scope.BranchID, GroupID: a.GroupID, ExpectedInvocationRevision: a.ExpectedInvocationRevision, ExpectedGroupRevision: a.ExpectedGroupRevision, SourceDigest: a.SourceDigest}
	}
	check := func() StoryMethodGroupCheckV1 {
		v, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, groupAction(), false)
		if e != nil {
			t.Fatal("actual edit check", e)
		}
		return v
	}
	if v := check(); v.Ready || !strings.Contains(strings.Join(v.Blockers, "/"), "字幕") {
		t.Fatal("empty captions falsely passed", v)
	}
	var usageRevision int64
	if e := f.s.Pool.QueryRow(ctx, `SELECT revision FROM clips WHERE id=$1`, usage.UsageID).Scan(&usageRevision); e != nil {
		t.Fatal(e)
	}
	u := &domain.FilmUsageRefV1{ID: usage.UsageID, Revision: usageRevision, TakeID: usage.TakeID}
	start := storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Usage: u, Operation: domain.FilmStepOperationV1{Kind: "transcript-start", Target: target, Input: marshal(domain.FilmTranscriptStartInputV1{TakeID: usage.TakeID, SourceRange: domain.FilmSourceRangeV1{StartTick: 0, EndTick: 4000, Timebase: 1000}, Language: "zh", Granularity: "sentence"})}})
	job := start.Request.Command.CommandID
	// Copy only the actual immutable asset bytes to this ASR test service's
	// private root. Its original database identity/SHA is not changed.
	assetStore := &assets.Service{Store: f.s, Root: t.TempDir()}
	var key string
	if e := f.s.Pool.QueryRow(ctx, `SELECT storage_key FROM assets WHERE id=$1`, assetID).Scan(&key); e != nil {
		t.Fatal(e)
	}
	path, e := assetStore.Path(key)
	if e != nil {
		t.Fatal(e)
	}
	b, e := f.a.LoadAsset(ctx, f.scope, assetID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	provider := &storyASRFixture{t: t}
	asr := &transcription.Activities{Store: f.s, Assets: assetStore, Gateway: provider, SpoolRoot: t.TempDir()}
	if v := check(); v.Ready || !strings.Contains(strings.Join(v.Blockers, "/"), "原转录") {
		t.Fatal("pending ASR passed", v)
	}
	if e = asr.Execute(ctx, job); e != nil {
		t.Fatal(e)
	}
	if e = asr.Execute(ctx, job); e != nil {
		t.Fatal(e)
	}
	if provider.calls != 1 {
		t.Fatal("ASR replay made another provider operation")
	}
	var doc domain.TranscriptDocument
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM transcripts WHERE id=$1`, job).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(raw, &doc); e != nil || len(doc.Segments) != 2 {
		t.Fatal(e)
	}
	apply := func(ids []string) {
		storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Usage: u, Operation: domain.FilmStepOperationV1{Kind: "transcript-apply-captions", Target: target, Input: marshal(domain.FilmTranscriptApplyCaptionsInputV1{TranscriptID: job, UsageID: usage.UsageID, SegmentIDs: ids, ReplaceCaptionIDs: []string{}})}})
	}
	apply([]string{doc.Segments[0].ID})
	if v := check(); v.Ready || !strings.Contains(strings.Join(v.Blockers, "/"), "人核对") {
		t.Fatal("provider timing counted as human review", v)
	}
	patches := []domain.TranscriptSegmentPatch{}
	for _, s := range doc.Segments {
		patches = append(patches, domain.TranscriptSegmentPatch{ID: s.ID, ConfirmTiming: true})
	}
	storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Usage: u, Operation: domain.FilmStepOperationV1{Kind: "transcript-correct", Target: target, Input: marshal(domain.FilmTranscriptCorrectInputV1{TranscriptID: job, Patches: patches, Reason: "已试听原声音并逐句核对实际时间"})}})
	if v := check(); v.Ready || !strings.Contains(strings.Join(v.Blockers, "/"), "缺失") {
		t.Fatal("one caption pretended full transcript", v)
	}
	// Original transcript.correct intentionally marks existing mappings for
	// review, including a timing confirmation. Explicitly replace that caption;
	// do not erase needsReview in a fixture or in the checker.
	var firstCaption string
	if e = f.s.Pool.QueryRow(ctx, `SELECT id::text FROM captions WHERE source_anchor->>'transcriptId'=$1 AND source_anchor->>'segmentId'=$2`, job, doc.Segments[0].ID).Scan(&firstCaption); e != nil {
		t.Fatal(e)
	}
	storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Usage: u, Operation: domain.FilmStepOperationV1{Kind: "transcript-apply-captions", Target: target, Input: marshal(domain.FilmTranscriptApplyCaptionsInputV1{TranscriptID: job, UsageID: usage.UsageID, SegmentIDs: []string{doc.Segments[0].ID}, ReplaceCaptionIDs: []string{firstCaption}})}})
	apply([]string{doc.Segments[1].ID})
	verified := check()
	if !verified.Ready || verified.Editing == nil || verified.Editing.DurationTick != 4000 {
		t.Fatal("actual aligned edit did not pass", verified)
	}
	var captionID string
	if e = f.s.Pool.QueryRow(ctx, `SELECT id::text FROM captions WHERE source_anchor->>'transcriptId'=$1 AND source_anchor->>'segmentId'=$2`, job, doc.Segments[1].ID).Scan(&captionID); e != nil {
		t.Fatal(e)
	}
	editText := func(text string) {
		storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Usage: u, Operation: domain.FilmStepOperationV1{Kind: "caption-upsert", Target: target, Input: marshal(domain.FilmCaptionUpsertInputV1{CaptionID: captionID, StartTick: doc.Segments[1].StartTick, EndTick: doc.Segments[1].EndTick, Text: text})}})
	}
	editText("与已试听原话完全无关的字幕")
	if v := check(); v.Ready || !strings.Contains(strings.Join(v.Blockers, "/"), "文字与已核对转录不同") {
		t.Fatal("independent caption text inherited unrelated human timing proof", v)
	}
	editText(doc.Segments[1].Text)
	verified = check()
	if !verified.Ready {
		t.Fatal("restored exact human checked subtitle", verified)
	}
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, parent)
	if e != nil {
		t.Fatal(e)
	}
	accepted, e := f.svc.ApplyStoryMethodGroup(ctx, f.scope, StoryMethodGroupRequestV1{Action: verified.Action, Kind: "accept-group", CheckerDigest: verified.Digest, Reason: "已完整审看实际四秒画面、声音和全部已确认字幕"})
	if e != nil || accepted.State != "applied" {
		t.Fatal("real edit human gate", accepted, e)
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, parent)
	if e != nil || after.Groups[4].State != "accepted" || after.Groups[5].State != "waiting_input" || !reflect.DeepEqual(before.Groups[:4], after.Groups[:4]) {
		t.Fatal("edit gate did not preserve accepted upstream", e)
	}
	var jobCount, providerReserved int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM transcription_jobs WHERE id=$1`, job).Scan(&jobCount); e != nil {
		t.Fatal(e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT (allocation->>'providerOperations')::integer FROM story_method_budget_allocations WHERE operation_id IN(SELECT id FROM story_method_operations WHERE command_id=$1)`, job).Scan(&providerReserved); e != nil || jobCount != 1 || providerReserved != 1 {
		t.Fatal("ASR absent from parent budget or duplicated", e)
	}
}
