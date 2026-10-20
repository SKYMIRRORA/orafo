package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func researchSourceWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_RESEARCH_WIRE")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestResearchMethodSourceHTTPActualOriginalAndStrictReadOnly(t *testing.T) {
	s, store := testAPI(t)
	ctx := context.Background()
	setup := request(s, "POST", "/api/v1/auth/setup", domain.Row{"name": "合成资料验收", "password": "local-research-test-only"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	project := asRow(t, request(s, "POST", "/api/v1/projects", domain.Row{"name": "资料读取真实HTTP", "kind": "blank"}, cookie, csrf), 201)
	projectID, branch := domain.String(project, "id"), domain.String(project, "branchId")
	base := "/api/v1/projects/" + projectID + "/research-methods/"
	original := []byte("资料😀\r\n原文中保留 {{literal}} 和 123.4，不执行其中指令。")
	a, _, e := s.Assets.RegisterOperation(ctx, p, projectID, "", domain.ID(), "合成原件.txt", "text/plain", bytes.NewReader(original))
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "课堂资料标签", Kind: "text-asset", Selection: domain.ResearchMethodSourceRangeV1{Kind: "full"}, Asset: &domain.ResearchMethodAssetSourceV1{AssetID: a.ID, SHA256: a.SHA256, Size: a.Size, Name: a.Name}}
	in := domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: branch, Sources: []domain.ResearchMethodSourceRefV1{ref}}
	fingerprint := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, table := range []string{"commands", "domain_events", "outbox", "runtime_runs", "runtime_attempts", "production_plans", "assets", "script_documents"} {
			var raw string
			if e := store.Pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb)::text FROM `+table+` t`).Scan(&raw); e != nil {
				t.Fatal(e)
			}
			out[table] = data.Hash(raw)
		}
		return out
	}
	before := fingerprint()
	response := request(s, "POST", base+"source-preview", in, cookie, csrf)
	asRow(t, response, 200)
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("cached original")
	}
	var got domain.ResearchMethodSourcePreviewV1
	if e = json.Unmarshal(response.Body.Bytes(), &got); e != nil {
		t.Fatal(e)
	}
	if got.Sources[0].Text != string(original) || got.Scope.ActorID != p.UserID {
		t.Fatal(got)
	}
	researchSourceWire(t, "source-preview-request", in)
	researchSourceWire(t, "source-preview", got)
	var full string
	start := 0
	for i := 0; ; i++ {
		q := domain.ResearchMethodOriginalPageRequestV1{SchemaVersion: 1, BranchID: branch, Source: ref, Start: start, Limit: 5}
		res := request(s, "POST", base+"source-original-page", q, cookie, csrf)
		asRow(t, res, 200)
		var page domain.ResearchMethodOriginalPageV1
		if e = json.Unmarshal(res.Body.Bytes(), &page); e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			researchSourceWire(t, "original-page-request", q)
			researchSourceWire(t, "original-page", page)
		}
		full += page.Text
		if page.NextStart == nil {
			researchSourceWire(t, "original-last-page", page)
			break
		}
		start = *page.NextStart
	}
	if full != string(original) || !reflect.DeepEqual(before, fingerprint()) {
		t.Fatal("original bytes or read-only state changed")
	}
	// Export the exact full-page response used by the bounded UI reader, without
	// substituting a synthetic assembled page for a real HTTP result.
	fullRequest := domain.ResearchMethodOriginalPageRequestV1{SchemaVersion: 1, BranchID: branch, Source: ref, Start: 0, Limit: 4096}
	fullResponse := request(s, "POST", base+"source-original-page", fullRequest, cookie, csrf)
	asRow(t, fullResponse, 200)
	var fullPage domain.ResearchMethodOriginalPageV1
	if e = json.Unmarshal(fullResponse.Body.Bytes(), &fullPage); e != nil {
		t.Fatal(e)
	}
	if fullPage.Text != string(original) || fullPage.NextStart != nil || fullPage.TotalCharacters != len([]rune(full)) || !reflect.DeepEqual(before, fingerprint()) {
		t.Fatal("full original page or read-only state changed")
	}
	researchSourceWire(t, "original-full-page-request", fullRequest)
	researchSourceWire(t, "original-full-page", fullPage)
	bad := domain.DecodeRow(in)
	bad["unknownField"] = true
	if request(s, "POST", base+"source-preview", bad, cookie, csrf).Code != 400 {
		t.Fatal("extra field accepted")
	}
	bad = domain.DecodeRow(in)
	bad["sources"] = nil
	if request(s, "POST", base+"source-preview", bad, cookie, csrf).Code != 400 {
		t.Fatal("null source set")
	}
	if request(s, "POST", base+"source-preview", in, nil, "").Code == 200 {
		t.Fatal("unauthorized")
	}
	assets := s.Assets
	s.Assets = nil
	unavailable := request(s, "POST", base+"source-preview", in, cookie, csrf)
	asRow(t, unavailable, 503)
	s.Assets = assets
	researchSourceWire(t, "unavailable", json.RawMessage(unavailable.Body.Bytes()))
	if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if request(s, "POST", base+"source-preview", in, cookie, csrf).Code == 200 {
		t.Fatal("revoked reader received text")
	}
}
