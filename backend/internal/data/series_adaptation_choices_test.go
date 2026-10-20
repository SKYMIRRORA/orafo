package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSeriesAdaptationSourceChoicesPGScopePagingAndUntruncatedRange(t *testing.T) {
	f, ctx, original := seriesSourceFixture(t)
	if _, e := f.store.Pool.Exec(ctx, `UPDATE takes SET selected=true WHERE id=$1`, f.take); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE assets SET mime_type='video/mp4',width=1280,height=720,duration_ms=600123 WHERE id=$1`, original.Media.AssetID); e != nil {
		t.Fatal(e)
	}
	props := domain.SeriesDesignDocumentV1{Width: 640, Height: 480, Background: "#ffffff", Elements: []domain.SeriesDesignLayerV1{{ID: domain.ID(), Type: "text", X: 10, Y: 10, Width: 620, Height: 460, Opacity: 1, Text: "实际原文 <>&🙂", FontFamily: "noto-sans-sc-v1", FontSize: 32, FontWeight: 400, LineHeight: 1.3, Color: "#111111"}}}
	ids := []string{domain.ID(), domain.ID()}
	raw, _ := json.Marshal(props)
	for _, id := range ids {
		if _, e := f.store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties) VALUES($1,$2,$3,$4,'design','相同标题',$5)`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, raw); e != nil {
			t.Fatal(e)
		}
	}
	before := storySourceBusiness(t, f.store)
	media, e := f.store.SeriesMasterChoices(ctx, f.actor, f.project.ID, f.project.BranchID, "media", "", 30)
	if e != nil {
		t.Fatal(e)
	}
	if len(media.Items) != 1 || media.Items[0].DurationMS != 600123 || media.Items[0].TakeID != f.take || media.Items[0].SHA256 != original.Media.SHA256 || media.Items[0].UnavailableReason != "" {
		t.Fatal("actual original was truncated/rebound", media)
	}
	first, e := f.store.SeriesMasterChoices(ctx, f.actor, f.project.ID, f.project.BranchID, "design", "", 1)
	if e != nil {
		t.Fatal(e)
	}
	second, e := f.store.SeriesMasterChoices(ctx, f.actor, f.project.ID, f.project.BranchID, "design", first.NextBeforeID, 1)
	if e != nil {
		t.Fatal(e)
	}
	digest, _ := domain.SeriesDesignDocumentDigestV1(props)
	if len(first.Items) != 1 || len(second.Items) != 1 || first.Items[0].ID == second.Items[0].ID || first.Items[0].DocumentSHA256 != digest || second.Items[0].DocumentSHA256 != digest || second.NextBeforeID != "" {
		t.Fatal("actual stable pages/digest", first, second)
	}
	if dir := os.Getenv("ORAFO_SERIES_CHOICES_WIRE"); dir != "" {
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, v := range map[string]domain.SeriesMasterChoicesV1{"media": media, "design-first": first, "design-second": second} {
			raw, e := json.MarshalIndent(v, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if !reflect.DeepEqual(before, storySourceBusiness(t, f.store)) {
		t.Fatal("source choices wrote business rows")
	}
	if _, e = f.store.SeriesMasterChoices(ctx, f.actor, f.project.ID, domain.ID(), "design", "", 30); e == nil {
		t.Fatal("foreign branch accepted")
	}
	if _, e = f.store.SeriesMasterChoices(ctx, f.actor, f.project.ID, f.project.BranchID, "design", "not-id", 30); e == nil {
		t.Fatal("bad cursor accepted")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.SeriesMasterChoices(ctx, f.actor, f.project.ID, f.project.BranchID, "media", "", 30); e != nil {
		t.Fatal("viewer could not read metadata", e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.SeriesMasterChoices(ctx, f.actor, f.project.ID, f.project.BranchID, "media", "", 30); e == nil {
		t.Fatal("revoked reader got metadata")
	}
}
