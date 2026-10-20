package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestStoryReferenceHTTPActualPreviewDropGETStrictAndPermissions(t *testing.T) {
	f, svc, sc, parent, calls := storyReferenceHTTPSetup(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + sc.ProjectID + "/story-method/"
	getView := func() harness.StoryMethodInvocationV1 {
		v, e := svc.Repo.StoryMethodInvocation(ctx, sc, parent.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	action := func(index int) domain.StoryMethodActionIdentityV1 {
		v := getView()
		g := v.Groups[index]
		i := g.Items[0]
		return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: parent.InvocationID, MessageID: domain.ID(), BranchID: sc.BranchID, GroupID: g.ID, ItemID: i.ID, Generation: i.Generation, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, ExpectedItemRevision: i.Revision, SourceDigest: v.SourceDigest}
	}
	v := getView()
	block := v.Source.Document.Blocks[1]
	req, proposal := domain.ID(), domain.ID()
	ops := []domain.StoryMethodStructureOperationV1{
		{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: req, Text: "举伞", BlockID: block.ID, Start: 0, End: 2, Disposition: "active"}},
		{Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: req, Title: "举伞", Description: "她举起伞", DurationSeconds: 4}},
		{Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}},
		{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "character", Create: &domain.StoryMethodSubjectCreateV1{Title: "实际角色", Description: "蓝雨衣", Protection: "保留角色"}, RequirementIDs: []string{req}}},
	}
	for _, op := range ops {
		in := domain.StoryMethodStepRequestV1{Action: action(0), Operation: op}
		p, e := f.store.PreviewStoryMethodStep(ctx, f.actor, sc.ProjectID, in)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.store.ExecuteStoryMethodStep(ctx, f.actor, sc.ProjectID, domain.StoryMethodExecuteStepV1{Plan: p}); e != nil {
			t.Fatal(e)
		}
	}
	a := action(0)
	check, e := f.store.CheckStoryMethodStructure(ctx, f.actor, sc.ProjectID, a)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	if _, e = f.store.AcceptStoryMethodStructure(ctx, f.actor, sc.ProjectID, domain.StoryMethodStageReviewV1{Action: a, CheckerDigest: check.Digest, Reason: "测试人工逐项核对"}); e != nil {
		t.Fatal(e)
	}
	v = getView()
	entity := v.Source.ReferencedEntities[0]
	in := harness.StoryMethodMediaRequestV1{Action: action(1), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: entity.ID, Revision: entity.Revision}, Generation: harness.StoryMethodMediaGenerationV1{Kind: "image", Prompt: "灰背景，无字。<>& 😀\n作者原文", Size: "1024x1024", ReferenceSet: &domain.StoryReferenceSelectionV1{SchemaVersion: 1, Bindings: []domain.FilmRevisionRefV1{}}}, Budget: harness.Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 4096, MaxDurationSeconds: 300}}
	rr := request(f.api, "POST", base+"media-preview", in, f.cookie, f.csrf)
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body.String())
	}
	var preview harness.StoryMethodMediaPreviewV1
	if json.Unmarshal(rr.Body.Bytes(), &preview) != nil {
		t.Fatal("invalid preview")
	}
	bad := in
	bad.Generation.ReferenceSet = nil
	if r := request(f.api, "POST", base+"media-preview", bad, f.cookie, f.csrf); r.Code != 400 {
		t.Fatal("missing explicit set", r.Code, r.Body.String())
	}
	body := harness.CreateStoryMethodMediaV1{Request: in, ExpectedPreviewDigest: preview.Digest}
	var posts atomic.Int32
	replies := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			x := httptest.NewRecorder()
			f.api.ServeHTTP(x, r)
			if x.Code != 200 {
				t.Errorf("before drop: %d %s", x.Code, x.Body.String())
			}
			replies <- append([]byte{}, x.Body.Bytes()...)
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	raw, _ := json.Marshal(body)
	q, _ := http.NewRequest("POST", server.URL+base+"media", bytes.NewReader(raw))
	q.AddCookie(f.cookie)
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-CSRF-Token", f.csrf)
	response, e := server.Client().Do(q)
	if e == nil {
		response.Body.Close()
		t.Fatal("actual response not lost")
	}
	original := <-replies
	path := base + "invocations/" + parent.InvocationID + "/media/" + in.Action.MessageID + "?branchId=" + sc.BranchID
	response, e = server.Client().Do(func() *http.Request {
		q, _ := http.NewRequest("GET", server.URL+path, nil)
		q.AddCookie(f.cookie)
		return q
	}())
	if e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(response.Body)
	response.Body.Close()
	if e != nil || response.StatusCode != 200 || !bytes.Equal(got, original) || posts.Load() != 1 || calls.Load() != 0 {
		t.Fatal("original GET mismatch or external dispatch", e, string(got))
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	viewer := request(f.api, "GET", path, nil, f.cookie, "")
	if viewer.Code != 200 || !bytes.Equal(viewer.Body.Bytes(), original) {
		t.Fatal("readable original changed after edit revocation", viewer.Code)
	}
	if _, e = f.store.Pool.Exec(ctx, `DELETE FROM memberships WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	denied := request(f.api, "GET", path, nil, f.cookie, "")
	if denied.Code < 400 {
		t.Fatal("revoked read leaked original")
	}
	if dir := os.Getenv("ORAFO_STORY_EXECUTION_WIRE"); dir != "" {
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, b := range map[string][]byte{"reference-http-request": raw, "reference-http-preview": rr.Body.Bytes(), "reference-http-post": original, "reference-http-get": got, "reference-http-revoked": denied.Body.Bytes()} {
			if e = os.WriteFile(filepath.Join(dir, name+".json"), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}

func TestStoryReferenceOpenAPIExplicitSetAndLegacyBranches(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerStoryMethodExecutionOpenAPI(paths, schemas)
	choices := schemas["StoryMethodMediaGenerationV1"].(domain.Row)["oneOf"].([]domain.Row)
	if len(choices) != 3 {
		t.Fatal("closed generation union", len(choices))
	}
	for _, v := range choices[:2] {
		if _, ok := v["properties"].(domain.Row)["referenceSet"]; ok {
			t.Fatal("legacy generation shape altered")
		}
	}
	p := choices[2]["properties"].(domain.Row)
	b, _ := json.Marshal(p["referenceSet"])
	if string(b) != `{"$ref":"#/components/schemas/StoryReferenceSelectionV1"}` {
		t.Fatal("explicit set may be null", string(b))
	}
	if p["imageBinding"].(domain.Row)["type"] != "null" || p["video"].(domain.Row)["type"] != "null" {
		t.Fatal("legacy input mixed")
	}
}
