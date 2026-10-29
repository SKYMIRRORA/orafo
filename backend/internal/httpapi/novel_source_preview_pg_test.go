package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func novelDocxBusinessDigest(t *testing.T, s *data.Store) string {
	t.Helper()
	var b strings.Builder
	for _, table := range []string{"projects", "branches", "creative_entities", "board_items", "script_documents", "commands", "assets", "upload_sessions", "runtime_runs", "runtime_attempts", "billing_holds", "billing_hold_slices", "billing_admit", "billing_inflight", "provider_usage"} {
		var raw string
		if e := s.Pool.QueryRow(context.Background(), "SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb)::text FROM "+table+" t").Scan(&raw); e != nil {
			t.Fatal(table, e)
		}
		b.WriteString(table + ":" + data.Hash(raw) + "\n")
	}
	return data.Hash(b.String())
}

type novelDocxHookReader struct {
	r    io.Reader
	hook func()
}

func (r *novelDocxHookReader) Read(p []byte) (int, error) {
	if r.hook != nil {
		f := r.hook
		r.hook = nil
		f()
	}
	return r.r.Read(p)
}

func TestNovelDocxPreviewHTTPPostgresScopeAndNoBusinessWrites(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	ss, e := store.Setup(ctx, "docx-http-owner", "docx-http-password")
	if e != nil {
		t.Fatal(e)
	}
	project, e := store.CreateProject(ctx, ss.Principal, "DOCX 隔离验证", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	script := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": script, "type": "text", "title": "原文稿", "content": ""})
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: ss.Principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Type: "entity.create", Actor: domain.Actor{Kind: "user", ID: ss.Principal.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: payload}
	if _, e = store.Execute(ctx, ss.Principal, c); e != nil {
		t.Fatal(e)
	}
	makeRequest := func(session data.Session, branch, entity string, hook func()) *httptest.ResponseRecorder {
		api.novelPreviewGate = novelPreviewGate{} // Each scope assertion is independent of the separately tested throttle.
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		part, _ := form.CreateFormFile("file", "书.docx")
		part.Write(docxFixture(t))
		form.Close()
		r := httptest.NewRequest("POST", "/api/v1/projects/"+project.ID+"/novel-source-preview?branchId="+branch+"&scriptId="+entity, &novelDocxHookReader{&b, hook})
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.Header.Set("X-CSRF-Token", session.CSRFToken)
		r.Header.Set("X-ORAFO-Actor-ID", session.Principal.UserID)
		r.Header.Set("X-ORAFO-Workspace-ID", session.Principal.WorkspaceID)
		r.AddCookie(&http.Cookie{Name: "orafo_session", Value: session.Token})
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	before := novelDocxBusinessDigest(t, store)
	for i := 0; i < 2; i++ {
		w := makeRequest(ss, project.BranchID, script, nil)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if after := novelDocxBusinessDigest(t, store); after != before {
		t.Fatal("stateless preview changed a business table")
	}
	t.Log("15 business table digests unchanged after two actual cookie/CSRF previews; existing auth_sessions TouchSession renewal is excluded and allowed")
	t.Run("wrong-branch", func(t *testing.T) {
		w := makeRequest(ss, domain.ID(), script, nil)
		if w.Code != 404 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("missing-script", func(t *testing.T) {
		w := makeRequest(ss, project.BranchID, domain.ID(), nil)
		if w.Code != 404 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("other-workspace", func(t *testing.T) {
		other, e := store.Register(ctx, "docx-http-other", "docx-http-password")
		if e != nil {
			t.Fatal(e)
		}
		w := makeRequest(other, project.BranchID, script, nil)
		if w.Code != 404 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("current-viewer", func(t *testing.T) {
		if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, ss.Principal.UserID, ss.Principal.WorkspaceID); e != nil {
			t.Fatal(e)
		}
		w := makeRequest(ss, project.BranchID, script, nil)
		if w.Code != 403 {
			t.Fatal(w.Code, w.Body.String())
		}
		store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE user_id=$1 AND workspace_id=$2`, ss.Principal.UserID, ss.Principal.WorkspaceID)
	})
	t.Run("revoked-during-upload", func(t *testing.T) {
		w := makeRequest(ss, project.BranchID, script, func() {
			if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, ss.Principal.UserID, ss.Principal.WorkspaceID); e != nil {
				t.Fatal(e)
			}
		})
		if w.Code != 404 || strings.Contains(w.Body.String(), "第一章") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	t.Run("pre-revoked-cookie", func(t *testing.T) {
		w := makeRequest(ss, project.BranchID, script, nil)
		if w.Code != 401 {
			t.Fatal(w.Code, w.Body.String())
		}
	})
}
