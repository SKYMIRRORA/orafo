package data

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// PG tests isolate source authorization/version behavior. The callback is an
// explicit deterministic verifier fixture; real WAV/MOV full-byte and PCM
// verification lives in media/TestNarrationSourceActual*.
func narrationSourceFixture(t *testing.T) (timelineFixture, context.Context, domain.NarrationMethodSourceV1) {
	t.Helper()
	f := newTimelineFixture(t)
	var asset string
	var er, tr int64
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT t.asset_id::text,e.revision,t.revision FROM takes t JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1`, f.take).Scan(&asset, &er, &tr); e != nil {
		t.Fatal(e)
	}
	source := domain.NarrationMethodSourceV1{Kind: "media", Media: &domain.NarrationMediaSourceV1{EntityID: f.entity, EntityRevision: er, TakeID: f.take, TakeRevision: tr, AssetID: asset, SHA256: strings.Repeat("0", 64), StartTick: 1000, EndTick: 5000, Timebase: 1000}}
	ctx := WithNarrationMethodAudioVerifier(context.Background(), func(_ context.Context, _ Principal, m domain.NarrationMethodMediaPinV1) (domain.NarrationMethodAudioProofV1, error) {
		return domain.NarrationMethodAudioProofV1{AssetSHA256: m.SHA256, Size: m.Size, StartMS: m.StartMS, EndMS: m.EndMS, DecodedSamples: (m.EndMS - m.StartMS) * 24, SampleRate: 24000, PCM_SHA256: strings.Repeat("a", 64)}, nil
	})
	return f, ctx, source
}
func narrationReadTx(t *testing.T, f timelineFixture, fn func(pgx.Tx) error) error {
	t.Helper()
	tx, e := f.store.Pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	return fn(tx)
}
func TestNarrationMethodSourcePGFrozenHeadChangeStillReadsOriginal(t *testing.T) {
	f, ctx, source := narrationSourceFixture(t)
	before := storySourceBusiness(t, f.store)
	var frozen domain.NarrationMethodSourceSnapshotV1
	e := narrationReadTx(t, f, func(tx pgx.Tx) error {
		var e error
		frozen, e = ResolveNarrationMethodSourceTx(ctx, tx, f.actor, f.project.ID, f.project.BranchID, source)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, storySourceBusiness(t, f.store)) {
		t.Fatal("preview wrote business rows")
	}
	hash, e := domain.NarrationSourceSnapshotDigestV1(frozen)
	if e != nil {
		t.Fatal(e)
	}
	// A different current selection/title/status is not the captured original.
	if _, e = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET title='下一版',revision=revision+1 WHERE id=$1`, f.entity); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE takes SET selected=false,status='rejected',revision=revision+1 WHERE id=$1`, f.take); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE assets SET name='重新命名',duration_ms=0,mime_type='application/octet-stream' WHERE id=$1`, source.Media.AssetID); e != nil {
		t.Fatal(e)
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenNarrationMethodSourceTx(ctx, tx, f.actor, frozen) }); e != nil {
		t.Fatal("new head invalidated immutable bytes", e)
	}
	if got, _ := domain.NarrationSourceSnapshotDigestV1(frozen); got != hash {
		t.Fatal("frozen snapshot mutated")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, source.Media.AssetID, strings.Repeat("b", 64)); e != nil {
		t.Fatal(e)
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenNarrationMethodSourceTx(ctx, tx, f.actor, frozen) }); errorCode(e) != "narration_source_unavailable" {
		t.Fatal("changed bytes accepted", e)
	}
}
func TestNarrationMethodSourcePGTranscriptScopeAndOriginalRetention(t *testing.T) {
	f, ctx, source := narrationSourceFixture(t)
	tid := domain.ID()
	original := domain.TranscriptSource{EntityID: f.entity, TakeID: f.take, AssetID: source.Media.AssetID, SHA256: source.Media.SHA256, StartTick: 0, EndTick: 9000, Timebase: 1000}
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "原说话人"}}, Segments: []domain.TranscriptSegment{{ID: domain.ID(), Text: "原转录🙂", SpeakerID: "s1", StartTick: 1200, EndTick: 3000, Alignment: "provider"}}}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, tid, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, sqlValue(asRow(original)), sqlValue(asRow(doc))); e != nil {
		t.Fatal(e)
	}
	source.Media.Transcript = &domain.NarrationTranscriptPinV1{ID: tid, Revision: 1}
	var frozen domain.NarrationMethodSourceSnapshotV1
	e := narrationReadTx(t, f, func(tx pgx.Tx) error {
		var e error
		frozen, e = ResolveNarrationMethodSourceTx(ctx, tx, f.actor, f.project.ID, f.project.BranchID, source)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	orig, _ := json.Marshal(frozen.Transcript)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE transcripts SET revision=revision+1,document=jsonb_set(document,'{segments,0,text}','"新校正"') WHERE id=$1`, tid); e != nil {
		t.Fatal(e)
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenNarrationMethodSourceTx(ctx, tx, f.actor, frozen) }); e != nil {
		t.Fatal(e)
	}
	now, _ := json.Marshal(frozen.Transcript)
	if string(now) != string(orig) {
		t.Fatal("original transcript rewritten")
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error {
		_, e := ResolveNarrationMethodSourceTx(ctx, tx, f.actor, f.project.ID, f.project.BranchID, source)
		return e
	}); errorCode(e) != "narration_source_changed" {
		t.Fatal("new selection did not CAS transcript", e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenNarrationMethodSourceTx(ctx, tx, f.actor, frozen) }); e != nil {
		t.Fatal("downgraded readable source blocked", e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenNarrationMethodSourceTx(ctx, tx, f.actor, frozen) }); errorCode(e) != "not_found" {
		t.Fatal("revoked source leaked", e)
	}
}
func TestNarrationMethodSourcePGNoVerifierNoInventedProofOrTransientRejection(t *testing.T) {
	f, ctx, source := narrationSourceFixture(t)
	e := narrationReadTx(t, f, func(tx pgx.Tx) error {
		_, e := ResolveNarrationMethodSourceTx(context.Background(), tx, f.actor, f.project.ID, f.project.BranchID, source)
		return e
	})
	if errorCode(e) != "narration_source_unavailable" {
		t.Fatal(e)
	}
	sentinel := errors.New("actual storage transport unavailable")
	ctx = WithNarrationMethodAudioVerifier(ctx, func(context.Context, Principal, domain.NarrationMethodMediaPinV1) (domain.NarrationMethodAudioProofV1, error) {
		return domain.NarrationMethodAudioProofV1{}, sentinel
	})
	e = narrationReadTx(t, f, func(tx pgx.Tx) error {
		_, e := ResolveNarrationMethodSourceTx(ctx, tx, f.actor, f.project.ID, f.project.BranchID, source)
		return e
	})
	if !errors.Is(e, sentinel) {
		t.Fatal("transient cause converted", e)
	}
}
