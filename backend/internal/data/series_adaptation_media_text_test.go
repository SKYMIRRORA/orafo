package data

import (
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSeriesMediaTextPGOriginalManuscriptReadOnlyHeadAndRevocation(t *testing.T) {
	f, ctx, selection := seriesSourceFixture(t)
	id, text := domain.ID(), "原作者完整文稿 <>&🙂\n第二段"
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content) VALUES($1,$2,$3,$4,'note','作者原稿',$5)`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, text); e != nil {
		t.Fatal(e)
	}
	selection.Media.Text = &domain.SeriesMediaTextSelectionV1{Kind: "manuscript", Manuscript: &domain.SeriesManuscriptV1{Text: text, Confirmed: true, Document: &domain.SeriesManuscriptPinV1{EntityID: id, Revision: 1, TextSHA256: domain.ScriptHash(text)}}}
	before := storySourceBusiness(t, f.store)
	frozen, e := f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, selection)
	if e != nil {
		t.Fatal(e)
	}
	seriesMediaTextWire(t, "manuscript-master", frozen)
	units, e := domain.SeriesMasterTextUnitsV1(frozen)
	if e != nil || len(units) != 2 || !reflect.DeepEqual(before, storySourceBusiness(t, f.store)) {
		t.Fatal("preview wrote or lost source", e)
	}
	read := func() error {
		return narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenSeriesMasterTx(ctx, tx, f.actor, frozen) })
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1,content='新稿' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if e = read(); e != nil {
		t.Fatal("new head erased admitted original", e)
	}
	if _, e = f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, selection); e == nil {
		t.Fatal("stale new selection accepted")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if e = read(); errorCode(e) != "not_found" {
		t.Fatal("revoked member read fixed text", e)
	}
}

func TestSeriesMediaTextPGTranscriptUsesOriginalTakeAndHumanRevision(t *testing.T) {
	f, ctx, selection := seriesSourceFixture(t)
	tid := domain.ID()
	m := selection.Media
	source := domain.TranscriptSource{EntityID: m.EntityID, TakeID: m.TakeID, AssetID: m.AssetID, SHA256: m.SHA256, StartTick: 0, EndTick: 9000, Timebase: 1000}
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "原说话人"}}, Segments: []domain.TranscriptSegment{{ID: domain.ID(), StartTick: 1200, EndTick: 3000, Text: "原片中已校对的原话", SpeakerID: "s1", Alignment: "human_checked"}}}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, tid, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, sqlValue(asRow(source)), sqlValue(asRow(doc))); e != nil {
		t.Fatal(e)
	}
	m.Text = &domain.SeriesMediaTextSelectionV1{Kind: "transcript", Transcript: &domain.SeriesTranscriptPinV1{ID: tid, Revision: 1}}
	frozen, e := f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, selection)
	if e != nil {
		t.Fatal(e)
	}
	original, _ := json.Marshal(frozen)
	seriesMediaTextWire(t, "transcript-master", frozen)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE transcripts SET revision=revision+1,document=jsonb_set(document,'{segments,0,text}','"后来改稿"') WHERE id=$1`, tid); e != nil {
		t.Fatal(e)
	}
	read := func() error {
		return narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenSeriesMasterTx(ctx, tx, f.actor, frozen) })
	}
	if e = read(); e != nil {
		t.Fatal("current text head erased original", e)
	}
	after, _ := json.Marshal(frozen)
	if string(original) != string(after) {
		t.Fatal("frozen text changed")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE transcripts SET source=jsonb_set(source,'{takeId}',to_jsonb($2::text)) WHERE id=$1`, tid, domain.ID()); e != nil {
		t.Fatal(e)
	}
	if e = read(); errorCode(e) != "series_source_unavailable" {
		t.Fatal("rebound transcript accepted", e)
	}
}

func seriesMediaTextWire(t *testing.T, name string, v any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_SERIES_SOURCE_WIRE"); dir != "" {
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		raw, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
}
