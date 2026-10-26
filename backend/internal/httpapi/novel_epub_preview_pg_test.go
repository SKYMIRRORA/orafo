package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestNovelEPUBPreviewHTTPPostgresScopeAndNoBusinessWrites(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	ss, e := store.Setup(ctx, "epub-http-owner", "epub-http-test-password")
	if e != nil {
		t.Fatal(e)
	}
	project, e := store.CreateProject(ctx, ss.Principal, "EPUB 独立验证", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	script := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": script, "type": "text", "title": "原文稿", "content": ""})
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: ss.Principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Type: "entity.create", Actor: domain.Actor{Kind: "user", ID: ss.Principal.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: payload}
	if _, e = store.Execute(ctx, ss.Principal, command); e != nil {
		t.Fatal(e)
	}
	raw := epubHTTPFixture(t)
	request := func(session data.Session, branch, entity string, hook func(), change func(*http.Request)) *httptest.ResponseRecorder {
		api.novelPreviewGate = novelPreviewGate{} // Deliberately isolate scope tests from the separate admission tests.
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		part, _ := form.CreateFormFile("file", "原书.epub")
		part.Write(raw)
		form.Close()
		r := httptest.NewRequest("POST", "/api/v1/projects/"+project.ID+"/novel-source-preview?branchId="+branch+"&scriptId="+entity, &novelDocxHookReader{r: &b, hook: hook})
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.Header.Set("X-CSRF-Token", session.CSRFToken)
		r.Header.Set("X-ORAFO-Actor-ID", session.Principal.UserID)
		r.Header.Set("X-ORAFO-Workspace-ID", session.Principal.WorkspaceID)
		r.AddCookie(&http.Cookie{Name: "orafo_session", Value: session.Token})
		if change != nil {
			change(r)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	before := novelDocxBusinessDigest(t, store)
	for i := 0; i < 2; i++ {
		w := request(ss, project.BranchID, script, nil, nil)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
		var out novelEPUBPreviewResponse
		if e = json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		if out.Origin.Format != "epub_spine_text" || out.Origin.OriginalStored || len(out.Origin.Spine) != 2 || out.Origin.Spine[1].Linear || !strings.Contains(out.Text, "第二章 来信") {
			t.Fatal(out)
		}
		var fields map[string]json.RawMessage
		root := map[string]json.RawMessage{}
		json.Unmarshal(w.Body.Bytes(), &root)
		json.Unmarshal(root["origin"], &fields)
		if len(fields) != 12 {
			t.Fatal("origin is not closed", len(fields))
		}
	}
	if after := novelDocxBusinessDigest(t, store); after != before {
		t.Fatal("preview changed business data")
	}
	t.Log("15 business table digests unchanged after two actual cookie/CSRF EPUB previews; existing auth_sessions TouchSession renewal is excluded and allowed")
	for _, test := range []struct {
		name   string
		change func(*http.Request)
		want   int
	}{
		{"anonymous", func(r *http.Request) { r.Header.Del("Cookie") }, 401},
		{"invalid-bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer not-permitted") }, 401},
		{"csrf", func(r *http.Request) { r.Header.Set("X-CSRF-Token", "wrong") }, 403},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := request(ss, project.BranchID, script, nil, test.change)
			if w.Code != test.want || strings.Contains(w.Body.String(), "第一章") {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	for _, tokenScope := range []string{"read", "write"} {
		t.Run("valid-bearer-"+tokenScope, func(t *testing.T) {
			token := domain.ID()
			if _, e = store.Pool.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'epub-preview-test',$4,$5,now()+interval '1 day')`, domain.ID(), ss.Principal.UserID, ss.Principal.WorkspaceID, data.Hash(token), tokenScope); e != nil {
				t.Fatal(e)
			}
			w := request(ss, project.BranchID, script, nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
			if w.Code != 403 || strings.Contains(w.Body.String(), "第一章") {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	t.Run("wrong-branch", func(t *testing.T) {
		w := request(ss, domain.ID(), script, nil, nil)
		if w.Code != 404 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("missing-script", func(t *testing.T) {
		w := request(ss, project.BranchID, domain.ID(), nil, nil)
		if w.Code != 404 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("other-workspace-actor", func(t *testing.T) {
		other, e := store.Register(ctx, "epub-http-other", "epub-http-test-password")
		if e != nil {
			t.Fatal(e)
		}
		w := request(other, project.BranchID, script, nil, nil)
		if w.Code != 404 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("current-viewer", func(t *testing.T) {
		if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, ss.Principal.UserID, ss.Principal.WorkspaceID); e != nil {
			t.Fatal(e)
		}
		defer store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE user_id=$1 AND workspace_id=$2`, ss.Principal.UserID, ss.Principal.WorkspaceID)
		w := request(ss, project.BranchID, script, nil, nil)
		if w.Code != 403 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("revoked-during-upload", func(t *testing.T) {
		w := request(ss, project.BranchID, script, func() {
			if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, ss.Principal.UserID, ss.Principal.WorkspaceID); e != nil {
				t.Fatal(e)
			}
		}, nil)
		if w.Code != 404 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("original-cookie-revoked", func(t *testing.T) {
		w := request(ss, project.BranchID, script, nil, nil)
		if w.Code != 401 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
}
