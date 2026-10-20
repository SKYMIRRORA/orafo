package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// These callbacks explicitly isolate PG scope/CAS tests. Complete-file probing
// is independently exercised by media/TestSeriesAdaptationSourceActualFiles.
func seriesSourceFixture(t *testing.T) (timelineFixture, context.Context, domain.SeriesMasterSelectionV1) {
	t.Helper()
	f := newTimelineFixture(t)
	var asset string
	var er, tr int64
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT t.asset_id::text,e.revision,t.revision FROM takes t JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1`, f.take).Scan(&asset, &er, &tr); e != nil {
		t.Fatal(e)
	}
	selection := domain.SeriesMasterSelectionV1{Kind: "media", Media: &domain.SeriesMediaSelectionV1{EntityID: f.entity, EntityRevision: er, TakeID: f.take, TakeRevision: tr, AssetID: asset, SHA256: strings.Repeat("0", 64), Range: domain.SeriesTimeRangeV1{StartTick: 1000, EndTick: 5000, Timebase: 1000}}}
	ctx := WithSeriesSourceVerifiersV1(context.Background(), func(_ context.Context, _ Principal, a domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
		return domain.SeriesAssetProofV1{AssetSHA256: a.SHA256, Size: a.Size, Streams: []domain.RenderStream{{Index: 0, Type: "video", Codec: "h264", Timebase: domain.RenderRational{Numerator: 1, Denominator: 1000}, DurationPTS: 9000, Width: 1280, Height: 720}}}, nil
	}, func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
		return domain.SeriesFontProofV1{FontID: id, SHA256: strings.Repeat("f", 64)}, nil
	})
	return f, ctx, selection
}
func TestSeriesAdaptationSourcePGFrozenOriginalAndReadOnly(t *testing.T) {
	f, ctx, selection := seriesSourceFixture(t)
	before := storySourceBusiness(t, f.store)
	frozen, e := f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, selection)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, storySourceBusiness(t, f.store)) {
		t.Fatal("preview wrote business rows")
	}
	original, _ := json.Marshal(frozen)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET title='之后的新标题',revision=revision+1 WHERE id=$1`, f.entity); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE takes SET selected=false,status='rejected',revision=revision+1 WHERE id=$1`, f.take); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE assets SET name='新名字',duration_ms=1,mime_type='application/octet-stream' WHERE id=$1`, selection.Media.AssetID); e != nil {
		t.Fatal(e)
	}
	read := func() error {
		return narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenSeriesMasterTx(ctx, tx, f.actor, frozen) })
	}
	if e = read(); e != nil {
		t.Fatal("head/metadata update erased fixed original", e)
	}
	after, _ := json.Marshal(frozen)
	if string(original) != string(after) {
		t.Fatal("frozen source mutated")
	}
	if _, e = f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, selection); errorCode(e) != "series_source_changed" {
		t.Fatal("stale new selection bypassed CAS", e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if e = read(); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if e = read(); errorCode(e) != "not_found" {
		t.Fatal("revoked reader got original", e)
	}
}
func TestSeriesAdaptationSourcePGRebindingHashRangeAndMissingVerifier(t *testing.T) {
	f, ctx, s := seriesSourceFixture(t)
	frozen, e := f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, s)
	if e != nil {
		t.Fatal(e)
	}
	bad := s
	copy := *s.Media
	bad.Media = &copy
	bad.Media.Range.EndTick = 9001
	if _, e = f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, bad); e == nil {
		t.Fatal("range outside real stream accepted")
	}
	if _, e = f.store.SeriesMasterPreview(context.Background(), f.actor, f.project.ID, f.project.BranchID, s); errorCode(e) != "series_source_unavailable" {
		t.Fatal("missing physical verifier invented proof", e)
	}
	sentinel := errors.New("storage unavailable")
	failed := WithSeriesSourceVerifiersV1(ctx, func(context.Context, Principal, domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
		return domain.SeriesAssetProofV1{}, sentinel
	}, nil)
	if _, e = f.store.SeriesMasterPreview(failed, f.actor, f.project.ID, f.project.BranchID, s); !errors.Is(e, sentinel) {
		t.Fatal("transport failure lost", e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, s.Media.AssetID, strings.Repeat("b", 64)); e != nil {
		t.Fatal(e)
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenSeriesMasterTx(ctx, tx, f.actor, frozen) }); errorCode(e) != "series_source_unavailable" {
		t.Fatal("changed original bytes accepted", e)
	}
}
func TestSeriesAdaptationSourcePGDesignSnapshotKeepsTextAndRequiresFont(t *testing.T) {
	f, ctx, _ := seriesSourceFixture(t)
	props := domain.SeriesDesignDocumentV1{Width: 640, Height: 480, Background: "#ffffff", Elements: []domain.SeriesDesignLayerV1{{ID: domain.ID(), Type: "text", X: 10, Y: 10, Width: 620, Height: 460, Opacity: 1, Text: "原文 <>&\n🙂", FontFamily: "noto-sans-sc-v1", FontSize: 32, FontWeight: 400, LineHeight: 1.3, Color: "#111111"}}}
	id := domain.ID()
	b, _ := json.Marshal(props)
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties) VALUES($1,$2,$3,$4,'design','完整原设计',$5)`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, b); e != nil {
		t.Fatal(e)
	}
	digest, _ := domain.SeriesDesignDocumentDigestV1(props)
	s := domain.SeriesMasterSelectionV1{Kind: "design", Design: &domain.SeriesDesignSelectionV1{EntityID: id, Revision: 1, DocumentSHA256: digest}}
	original, e := f.store.SeriesMasterPreview(ctx, f.actor, f.project.ID, f.project.BranchID, s)
	if e != nil {
		t.Fatal(e)
	}
	if len(original.Assets) != 0 || len(original.Fonts) != 1 || original.Design.Properties.Elements[0].Text != props.Elements[0].Text {
		t.Fatal("source altered")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1,properties=jsonb_set(properties,'{elements,0,text}','"新版本"') WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenSeriesMasterTx(ctx, tx, f.actor, original) }); e != nil {
		t.Fatal("new head blocked original design", e)
	}
	bad := WithSeriesSourceVerifiersV1(ctx, nil, func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
		return domain.SeriesFontProofV1{FontID: id, SHA256: strings.Repeat("e", 64)}, nil
	})
	if e = narrationReadTx(t, f, func(tx pgx.Tx) error { return VerifyFrozenSeriesMasterTx(bad, tx, f.actor, original) }); errorCode(e) != "series_source_unavailable" {
		t.Fatal("font changed silently", e)
	}
}
