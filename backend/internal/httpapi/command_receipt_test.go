package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCompleteCommandReceiptHTTPDroppedAdoptionUndoAndReadFailures(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	prefix := "/api/v1/projects/" + f.project.ID
	ctx := context.Background()
	entity, take := domain.ID(), domain.ID()
	textHTTPExecute(t, f, textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "image", "title": "synthetic image"}, nil, nil))
	asset := domain.ID()
	_, e := f.store.Execute(ctx, f.actor, textHTTPCommand(f, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "metadata-only.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("c", 64), "storage_key": "synthetic/" + asset, "width": 3, "height": 2}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "synthetic; no provider"}}, []string{entity}, nil))
	if e != nil {
		t.Fatal(e)
	}
	var posts atomic.Int32
	var drops atomic.Int32
	results := make(chan []byte, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == prefix+"/commands" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 && rr.Code != 409 {
				t.Errorf("inner command %d %s", rr.Code, rr.Body.String())
			}
			results <- append([]byte{}, rr.Body.Bytes()...)
			drops.Add(1)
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
	call := func(method, path string, body any, status int) []byte {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			reader = bytes.NewReader(b)
		}
		q, _ := http.NewRequest(method, server.URL+path, reader)
		q.AddCookie(f.cookie)
		q.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			q.Header.Set("X-CSRF-Token", f.csrf)
		}
		r, e := server.Client().Do(q)
		if status == 0 {
			if e == nil {
				r.Body.Close()
				t.Fatal("response not dropped")
			}
			return nil
		}
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != status {
			t.Fatalf("%s %s: %d %s", method, path, r.StatusCode, b)
		}
		return b
	}
	get := func(id string) domain.CommandReceiptV1 {
		t.Helper()
		var out domain.CommandReceiptV1
		raw := call("GET", prefix+"/commands/"+id+"/receipt?branchId="+f.project.BranchID, nil, 200)
		if e := json.Unmarshal(raw, &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	save := func(name string, v any) {
		t.Helper()
		dir := os.Getenv("ORAFO_PROTECTED_WIRE_DIR")
		if dir == "" {
			return
		}
		os.MkdirAll(dir, 0755)
		b, _ := json.MarshalIndent(v, "", "  ")
		if e := os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
	adopt := textHTTPCommand(f, "take.select", domain.Row{"id": take}, []string{entity}, map[string]int64{entity: 1, take: 1})
	call("POST", prefix+"/commands", adopt, 0)
	actual := <-results
	receipt := get(adopt.CommandID)
	var result domain.Result
	json.Unmarshal(actual, &result)
	if receipt.State != "accepted" || receipt.Result.EventID != result.EventID || len(receipt.Result.Changes) != 2 || data.Hash(receipt.CanonicalRequest) != receipt.RequestHash {
		t.Fatal(receipt)
	}
	save("http-adoption-command", adopt)
	save("http-adoption-post-before-loss", json.RawMessage(actual))
	save("http-adoption-get", receipt)
	undo := textHTTPCommand(f, "command.undo", domain.Row{"commandId": adopt.CommandID}, []string{entity}, nil)
	call("POST", prefix+"/commands", undo, 0)
	actual = <-results
	ur := get(undo.CommandID)
	parent := get(adopt.CommandID)
	if ur.State != "accepted" || parent.UndoneBy == nil || *parent.UndoneBy != undo.CommandID || posts.Load() != 2 || drops.Load() != 2 {
		t.Fatal("unknown undo not proven", ur)
	}
	save("http-undo-command", undo)
	save("http-undo-post-before-loss", json.RawMessage(actual))
	save("http-undo-get", ur)
	save("http-adoption-after-undo", parent)
	stale := adopt
	stale.CommandID = domain.ID()
	call("POST", prefix+"/commands", stale, 0)
	raw := <-results
	rejection := get(stale.CommandID)
	if rejection.State != "rejected" || rejection.Code != "revision_conflict" {
		t.Fatal(rejection)
	}
	save("http-rejected-post-before-loss", json.RawMessage(raw))
	save("http-command-rejected", rejection)
	if get(domain.ID()).State != "not_found" {
		t.Fatal("missing explicit absent")
	}
	if _, e = f.store.Pool.Exec(ctx, `ALTER TABLE commands RENAME COLUMN command_request_json TO temporarily_hidden`); e != nil {
		t.Fatal(e)
	}
	call("GET", prefix+"/commands/"+adopt.CommandID+"/receipt?branchId="+f.project.BranchID, nil, 503)
	if _, e = f.store.Pool.Exec(ctx, `ALTER TABLE commands RENAME COLUMN temporarily_hidden TO command_request_json`); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if get(adopt.CommandID).State != "accepted" {
		t.Fatal("viewer lost read permission")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	rr := request(f.api, "GET", prefix+"/commands/"+adopt.CommandID+"/receipt?branchId="+f.project.BranchID, nil, f.cookie, "")
	if rr.Code == 200 {
		t.Fatal("revoked member read receipt")
	}
	if posts.Load() != 3 {
		t.Fatal("recovery resent commands", posts.Load())
	}
}

func TestCompleteReceiptsOpenAPIPreservesLegacyAndTypedStates(t *testing.T) {
	api := OpenAPI()
	schemas := api["components"].(domain.Row)["schemas"].(domain.Row)
	paths := api["paths"].(domain.Row)
	for name, expected := range map[string][]string{
		"RunAdmission":     {"RunAdmissionAccepted", "RunAdmissionRejected", "RunAdmissionNotFound", "RunAdmissionLegacyUnverifiable"},
		"CommandReceiptV1": {"CommandReceiptAccepted", "CommandReceiptRejected", "CommandReceiptNotFound", "CommandReceiptLegacyUnverifiable", "InterviewOriginalCommandReceiptV1"},
	} {
		variants := schemas[name].(domain.Row)["oneOf"].([]domain.Row)
		if len(variants) != len(expected) {
			t.Fatal("unexpected receipt variants", name, len(variants))
		}
		for i, reference := range expected {
			if variants[i]["$ref"] != "#/components/schemas/"+reference {
				t.Fatal("missing explicit receipt variant", name, reference)
			}
		}
	}
	post := paths["/runtime/runs"].(domain.Row)["post"].(domain.Row)
	request := post["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
	options := request["oneOf"].([]domain.Row)
	if len(options) != 2 || options[0]["$ref"] != "#/components/schemas/RuntimeCreateRun" || options[1]["$ref"] != "#/components/schemas/ProtectedImageRunRequest" {
		t.Fatal("legacy contract removed")
	}
}
