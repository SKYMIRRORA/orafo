package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestStoryMethodSubjectLifecycleHTTPActualPreviewLostResponseOriginalGET(t *testing.T) {
	f, svc, sc, in, calls := storySubjectsHTTPFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + sc.ProjectID + "/story-method/"
	wire := func(name string, b []byte) {
		t.Helper()
		if root := os.Getenv("ORAFO_STORY_SUBJECT_WIRE"); root != "" {
			if e := os.MkdirAll(root, 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(root, name+".json"), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	post := func(path string, body, out any) []byte {
		t.Helper()
		r := request(f.api, "POST", base+path, body, f.cookie, f.csrf)
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body.String())
		}
		if out != nil {
			if e := json.Unmarshal(r.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		return append([]byte{}, r.Body.Bytes()...)
	}
	action := func() domain.StoryMethodActionIdentityV1 {
		t.Helper()
		v, e := svc.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		g := v.Groups[0]
		i := g.Items[0]
		return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, MessageID: domain.ID(), InvocationID: in.InvocationID, BranchID: sc.BranchID, GroupID: g.ID, ItemID: i.ID, Generation: i.Generation, SourceDigest: v.SourceDigest, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, ExpectedItemRevision: i.Revision}
	}
	v, e := svc.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	block := v.Source.Document.Blocks[1]
	requirements := []string{domain.ID(), domain.ID()}
	for _, req := range requirements {
		proposal := domain.ID()
		for _, op := range []domain.StoryMethodStructureOperationV1{{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: req, Text: "原话动作", BlockID: block.ID, Start: 0, End: len([]rune(block.Text)), Disposition: "active"}}, {Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: req, Title: "原镜", Description: block.Text, DurationSeconds: 4}}, {Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}}} {
			var p domain.StoryMethodStepPlanV1
			post("step-preview", domain.StoryMethodStepRequestV1{Action: action(), Operation: op}, &p)
			post("steps", domain.StoryMethodExecuteStepV1{Plan: p}, nil)
		}
	}
	create := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Create: &domain.StoryMethodSubjectCreateV1{Title: "茶壶", Description: "青色 <>& English 😀", Protection: "不要字"}, RequirementIDs: requirements[:1]}}
	var cp domain.StoryMethodStepPlanV1
	post("step-preview", domain.StoryMethodStepRequestV1{Action: action(), Operation: create}, &cp)
	post("steps", domain.StoryMethodExecuteStepV1{Plan: cp}, nil)
	for _, kind := range []string{"subject-update", "subject-remove"} {
		v, e = svc.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		ref := v.Source.Document.SubjectReferences[0]
		op := domain.StoryMethodStructureOperationV1{Kind: kind}
		entity := domain.FilmEntityRefV1{EntityID: ref.EntityID, Revision: 1}
		if kind == "subject-update" {
			op.SubjectUpdate = &domain.StoryMethodSubjectUpdateV1{ReferenceID: ref.ID, Entity: entity, ScriptRevision: v.Source.Source.ScriptRevision, RequirementIDs: requirements, Reason: "明确补齐第二镜"}
		} else {
			op.SubjectRemove = &domain.StoryMethodSubjectRemoveV1{ReferenceID: ref.ID, Entity: entity, ScriptRevision: v.Source.Source.ScriptRevision, Reason: "明确移除此稿关联"}
		}
		req := domain.StoryMethodStepRequestV1{Action: action(), Operation: op}
		var plan domain.StoryMethodStepPlanV1
		wire(kind+"-preview", post("step-preview", req, &plan))
		var original []byte
		var posts atomic.Int32
		lost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("actual API before dropped reply: %d %s", rr.Code, rr.Body.String())
			}
			original = append([]byte{}, rr.Body.Bytes()...)
			w.Header().Set("Content-Length", "9999999")
			w.WriteHeader(200)
			w.Write(original[:16])
		}))
		b, _ := json.Marshal(domain.StoryMethodExecuteStepV1{Plan: plan})
		q, _ := http.NewRequest("POST", lost.URL+base+"steps", bytes.NewReader(b))
		q.AddCookie(f.cookie)
		q.Header.Set("X-CSRF-Token", f.csrf)
		q.Header.Set("Content-Type", "application/json")
		response, e := lost.Client().Do(q)
		if e != nil {
			t.Fatal(e)
		}
		_, e = io.ReadAll(response.Body)
		response.Body.Close()
		lost.Close()
		if e == nil || posts.Load() != 1 {
			t.Fatal("test did not lose one actual response")
		}
		before := f.state(t)
		getPath := base + "invocations/" + in.InvocationID + "/steps/" + req.Action.MessageID + "?branchId=" + sc.BranchID
		r := request(f.api, "GET", getPath, nil, f.cookie, "")
		if r.Code != 200 || !bytes.Equal(r.Body.Bytes(), original) || !bytes.Equal(before, f.state(t)) {
			t.Fatal("GET did not recover original without writes", r.Code)
		}
		wire(kind+"-applied", original)
		wire(kind+"-get", r.Body.Bytes())
		wrong := request(f.api, "GET", base+"invocations/"+domain.ID()+"/steps/"+req.Action.MessageID+"?branchId="+sc.BranchID, nil, f.cookie, "")
		if wrong.Code != 404 {
			t.Fatal("foreign invocation read proof", wrong.Code)
		}
		bad := plan
		bad.Request.Action.SourceDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		bad.Digest = ""
		bb, _ := json.Marshal(bad)
		bad.Digest = domain.ScriptHash(string(bb))
		if r := request(f.api, "POST", base+"steps", domain.StoryMethodExecuteStepV1{Plan: bad}, f.cookie, f.csrf); r.Code == 200 {
			t.Fatal("same ID accepted changed plan")
		}
	}
	r := request(f.api, "GET", base+"invocations/"+in.InvocationID+"/steps/"+domain.ID()+"?branchId="+sc.BranchID, nil, f.cookie, "")
	if r.Code != 200 {
		t.Fatal(r.Code)
	}
	wire("not-found", r.Body.Bytes())
	records := request(f.api, "GET", base+"invocations/"+in.InvocationID+"/records?branchId="+sc.BranchID, nil, f.cookie, "")
	if records.Code != 200 {
		t.Fatal(records.Code)
	}
	wire("records", records.Body.Bytes())
	if calls.Load() != 0 {
		t.Fatal("metadata invoked provider")
	}
}
