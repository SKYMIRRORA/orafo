package assets

import (
	"bytes"
	"context"
	"os"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestResearchMethodSourceActualUTF8AssetHashBOMAndRevocation(t *testing.T) {
	f := newProductVisualFixture(t)
	ctx := context.Background()
	text := "原件😀\r\n没有自动修复或截断。"
	raw := append([]byte{0xef, 0xbb, 0xbf}, []byte(text)...)
	a, _, e := f.a.RegisterOperation(ctx, f.p, f.pr.ID, "", domain.ID(), "实际资料.md", "text/plain", bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "明确的资料标签", Kind: "text-asset", Selection: domain.ResearchMethodSourceRangeV1{Kind: "full"}, Asset: &domain.ResearchMethodAssetSourceV1{AssetID: a.ID, SHA256: a.SHA256, Size: a.Size, Name: a.Name}}
	r := domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.pr.BranchID, Sources: []domain.ResearchMethodSourceRefV1{ref}}
	if _, e = f.s.PreviewResearchMethodSources(ctx, f.p, f.pr.ID, r); e == nil {
		t.Fatal("unverified metadata accepted")
	}
	verified := data.WithResearchMethodTextLoader(ctx, f.a.LoadResearchMethodText)
	preview, e := f.s.PreviewResearchMethodSources(verified, f.p, f.pr.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	if preview.Sources[0].Text != text || !preview.Sources[0].BOMRemoved || preview.Sources[0].OriginalSHA256 != domain.ScriptHash(string(raw)) || preview.Proofs[0].AssetUseRecord == nil || preview.Proofs[0].UseEvaluation.Findings[0].Status != "unknown" {
		t.Fatal(preview)
	}
	page, e := f.s.ResearchMethodOriginalPage(verified, f.p, f.pr.ID, f.pr.BranchID, ref, 0, 4)
	if e != nil || page.Text != "原件😀\r" {
		t.Fatal(page, e)
	}
	path, e := f.a.Resolve(ctx, f.p, a.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.PreviewResearchMethodSources(verified, f.p, f.pr.ID, r); e == nil {
		t.Fatal("corrupt bytes accepted")
	}
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	called := false
	changed := data.WithResearchMethodTextLoader(ctx, func(ctx context.Context, p data.Principal, ref domain.ResearchMethodAssetSourceV1) ([]byte, error) {
		body, e := f.a.LoadResearchMethodText(ctx, p, ref)
		if e != nil {
			return nil, e
		}
		called = true
		_, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
		return body, e
	})
	if _, e = f.s.PreviewResearchMethodSources(changed, f.p, f.pr.ID, r); e == nil || !called {
		t.Fatal("permission revoked while reading returned source", e)
	}
}
