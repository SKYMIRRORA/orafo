package data

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestResearchMethodSourcePGFixedSavedRevisionAndOriginalPages(t *testing.T) {
	s, p, pr, old := manualStorySource(t)
	ctx := context.Background()
	row, e := one(ctx, s.Pool, "script_documents", old.ScriptDocumentID, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	doc, e := decodeScript(row)
	if e != nil {
		t.Fatal(e)
	}
	text := domain.ScriptText(doc)
	ref := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "实际保存稿修订1", Kind: "script-revision", Selection: domain.ResearchMethodSourceRangeV1{Kind: "full"}, Script: &domain.ResearchMethodScriptSourceV1{ScriptID: old.ScriptDocumentID, Revision: 1, SHA256: domain.ScriptHash(text)}}
	r := domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: pr.BranchID, Sources: []domain.ResearchMethodSourceRefV1{ref}}
	before := storySourceBusiness(t, s)
	preview, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	if preview.Sources[0].Text != text || preview.Proofs[0].ScriptCommandID == "" || preview.Proofs[0].ScriptRevisionID == "" {
		t.Fatal(preview)
	}
	var read strings.Builder
	start := 0
	for {
		page, e := s.ResearchMethodOriginalPage(ctx, p, pr.ID, pr.BranchID, ref, start, 3)
		if e != nil {
			t.Fatal(e)
		}
		if page.Start != start || page.End-page.Start > 3 || page.TextSHA256 != domain.ScriptHash(text) {
			t.Fatal(page)
		}
		read.WriteString(page.Text)
		if page.NextStart == nil {
			break
		}
		start = *page.NextStart
	}
	if read.String() != text || !reflect.DeepEqual(before, storySourceBusiness(t, s)) {
		t.Fatal("read changed business or original")
	}
	entity, e := one(ctx, s.Pool, "creative_entities", domain.String(row, "entity_id"), pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	doc.Blocks[len(doc.Blocks)-1].Text = "后来作者改写的新版本，不属于本次资料。"
	c := envelope(p, pr, "script.save", domain.Row{"id": old.ScriptDocumentID, "blocks": doc.Blocks, "scenes": doc.Scenes}, []string{domain.String(entity, "id")}, map[string]int64{old.ScriptDocumentID: 1, domain.String(entity, "id"): int64(domain.Number(entity, "revision"))})
	if _, e = executeWithEditLeases(t, s, ctx, p, c); e != nil {
		t.Fatal(e)
	}
	after, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, r)
	if e != nil || !reflect.DeepEqual(preview, after) {
		t.Fatal("fixed revision followed newer head", e)
	}
	r.Sources[0].Script.Revision = 2
	if _, e = s.PreviewResearchMethodSources(ctx, p, pr.ID, r); errorCode(e) != "research_source_changed" {
		t.Fatal("different bytes accepted at new revision", e)
	}
}

func TestResearchMethodSourcePGCurrentScopeAndTransientDoNotBecomeMissing(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	r := domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: pr.BranchID, Sources: []domain.ResearchMethodSourceRefV1{}, NoSources: true}
	if _, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, r); e != nil {
		t.Fatal(e)
	}
	other := p
	other.UserID = domain.ID()
	if _, e := s.PreviewResearchMethodSources(ctx, other, pr.ID, r); e == nil {
		t.Fatal("other actor")
	}
	bad := r
	bad.BranchID = domain.ID()
	if _, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, bad); e == nil {
		t.Fatal("other branch")
	}
	bad = r
	bad.NoSources = false
	if _, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, bad); e == nil {
		t.Fatal("implicit no sources")
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, r); e == nil {
		t.Fatal("disabled identity used source")
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	s.Pool.Close()
	if _, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, r); e == nil || errorCode(e) == "research_source_unavailable" || errorCode(e) == "not_found" {
		t.Fatal("database outage disguised as absence", e)
	}
}

func TestResearchMethodSourcePGFullContextBeyondSelectedRange(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	original := "原文开头😀选中的话\r\n原文末尾"
	start, end := 5, 10
	runes := []rune(original)
	ref := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "作者资料", Kind: "provided-text", Selection: domain.ResearchMethodSourceRangeV1{Kind: "range", Start: &start, End: &end, SHA256: domain.ScriptHash(string(runes[start:end]))}, Provided: &domain.ResearchMethodProvidedTextV1{Text: original, Locator: "https://example.invalid/only-an-author-label"}}
	preview, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: pr.BranchID, Sources: []domain.ResearchMethodSourceRefV1{ref}})
	if e != nil {
		t.Fatal(e)
	}
	if preview.Sources[0].Text != string(runes[start:end]) {
		t.Fatal("selection silently expanded")
	}
	page, e := s.ResearchMethodOriginalPage(ctx, p, pr.ID, pr.BranchID, ref, 0, 4096)
	if e != nil || page.Text != original || page.NextStart != nil {
		t.Fatal("full surrounding original not readable", page, e)
	}
}
