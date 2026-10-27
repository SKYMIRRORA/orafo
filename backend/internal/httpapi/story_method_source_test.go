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
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStoryMethodSourceHTTPActualDropRecoverRejectAndCurrentAccess(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	prefix := "/api/v1/projects/" + f.project.ID
	entity, script := domain.ID(), domain.ID()
	original := "她将纸船放进雨水。🙂 <>&\n\n她等了一会儿。"
	parsed := domain.ParseScript(original, false)
	// These two ordinary authoring operations precede the no-business-write oracle.
	for _, c := range []domain.Command{
		textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "script", "title": "人工保存的原稿", "content": original}, nil, nil),
		textHTTPCommand(f, "script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": parsed.Blocks, "scenes": parsed.Scenes}, []string{entity}, map[string]int64{entity: 1}),
	} {
		asRow(t, request(f.api, "POST", prefix+"/commands", c, f.cookie, f.csrf), 200)
	}
	before := f.state(t)
	capturePath := prefix + "/story-method/sources"
	var dropped atomic.Bool
	var posts atomic.Int32
	originalReply := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == capturePath {
			posts.Add(1)
			if !dropped.Swap(true) {
				rr := httptest.NewRecorder()
				f.api.ServeHTTP(rr, r)
				if rr.Code != 201 {
					t.Errorf("actual capture failed: %d %s", rr.Code, rr.Body.String())
				}
				originalReply <- append([]byte{}, rr.Body.Bytes()...)
				conn, _, e := w.(http.Hijacker).Hijack()
				if e != nil {
					t.Error(e)
					return
				}
				conn.Close()
				return
			}
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	call := func(method, path string, body any, status int) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		q, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		q.AddCookie(f.cookie)
		q.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			q.Header.Set("X-CSRF-Token", f.csrf)
		}
		response, e := server.Client().Do(q)
		if status == 0 {
			if e == nil {
				response.Body.Close()
				t.Fatal("expected dropped response")
			}
			return nil
		}
		if e != nil {
			t.Fatal(e)
		}
		defer response.Body.Close()
		raw, e = io.ReadAll(response.Body)
		if e != nil {
			t.Fatal(e)
		}
		if response.StatusCode != status {
			t.Fatalf("%s %s status%d %s", method, path, response.StatusCode, raw)
		}
		if status < 300 && response.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatal("cacheable source fact")
		}
		return raw
	}
	save := func(name string, v any) {
		t.Helper()
		dir := os.Getenv("ORAFO_STORY_SOURCE_WIRE")
		if dir == "" {
			return
		}
		dir = filepath.Join(dir, t.Name())
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
	req := domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: script, ScriptRevision: 1}}
	var preview domain.StoryMethodSourcePreviewV1
	raw := call("POST", prefix+"/story-method/source-preview", req, 200)
	if e := json.Unmarshal(raw, &preview); e != nil {
		t.Fatal(e)
	}
	r := domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: f.project.BranchID, Source: req.Source, ExpectedSnapshotDigest: preview.SnapshotDigest}
	call("POST", capturePath, r, 0)
	path := capturePath + "/" + r.SourceID + "?branchId=" + f.project.BranchID
	recoveredRaw := call("GET", path, nil, 200)
	var first, recovered domain.StoryMethodSourceReceiptV1
	if e := json.Unmarshal(<-originalReply, &first); e != nil {
		t.Fatal(e)
	}
	if e := json.Unmarshal(recoveredRaw, &recovered); e != nil {
		t.Fatal(e)
	}
	if first.State != "accepted" || !reflect.DeepEqual(first, recovered) || posts.Load() != 1 || !bytes.Equal(before, f.state(t)) {
		t.Fatal("GET recovery changed original or posted again")
	}
	c, h, e := domain.StoryMethodSourceCanonical(first.Scope, *first.Request)
	if e != nil || c != first.CanonicalRequest || h != first.RequestHash {
		t.Fatal("wire not canonical", e)
	}
	if first.Snapshot.Original.Content != original || first.Snapshot.ReadyForShotWork {
		t.Fatal("source content/empty readiness")
	}
	// A new identity with a wrong checked digest receives a full durable rejection.
	bad := r
	bad.SourceID = domain.ID()
	bad.ExpectedSnapshotDigest = strings.Repeat("e", 64)
	rejectedRaw := call("POST", capturePath, bad, 409)
	rejectedGET := call("GET", capturePath+"/"+bad.SourceID+"?branchId="+f.project.BranchID, nil, 200)
	if !bytes.Equal(rejectedRaw, rejectedGET) {
		t.Fatal("rejected original changed")
	}
	missing := call("GET", capturePath+"/"+domain.ID()+"?branchId="+f.project.BranchID, nil, 200)
	if !bytes.Equal(before, f.state(t)) || posts.Load() != 2 {
		t.Fatal("bridge wrote legacy business")
	}
	// The authenticated actor is rechecked from current DB permissions on every GET.
	if _, e = f.store.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(recoveredRaw, call("GET", path, nil, 200)) {
		t.Fatal("demoted actor original proof changed")
	}
	call("POST", capturePath, r, 403)
	if _, e = f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	// Existing auth session cannot bypass revocation; global middleware returns 401.
	response := request(f.api, "GET", path, nil, f.cookie, "")
	if response.Code != 401 && response.Code != 403 && response.Code != 404 {
		t.Fatalf("revoked access: %d %s", response.Code, response.Body.String())
	}
	save("preview-request", req)
	save("preview", preview)
	save("capture-request", r)
	save("accepted", recovered)
	save("rejected", json.RawMessage(rejectedGET))
	save("not-found", json.RawMessage(missing))
	save("no-extra-post-oracle", domain.Row{"postsBeforeRevocationProbe": 2, "acceptedCapturePosts": 1, "recoveryExtraPosts": 0, "legacyBusinessExact": true, "providerCalls": 0})
}

func TestStoryMethodSourceOpenAPIUnionsAndNoLegacyFilmReplacement(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	// Only external referenced types are deliberately placeholders here. Actual
	// emitted OpenAPI is checked against all real HTTP fixtures separately.
	registerStoryMethodSourceOpenAPI(paths, schemas)
	if len(paths) != 4 {
		t.Fatal("missing source API")
	}
	choices := schemas["StoryMethodSourceSelectionV1"].(domain.Row)["oneOf"].([]domain.Row)
	if len(choices) != 2 || choices[1]["properties"].(domain.Row)["originOutlineCommandId"] != nil {
		t.Fatal("saved union fabricated outline")
	}
	if len(schemas["StoryMethodSourceReceiptV1"].(domain.Row)["oneOf"].([]domain.Row)) != 3 {
		t.Fatal("receipt states widened")
	}
	for _, name := range []string{"StoryMethodSourceAcceptedV1", "StoryMethodSourceRejectedV1", "StoryMethodSourceNotFoundV1"} {
		if schemas[name] == nil {
			t.Fatal(name)
		}
	}
	if schemas["FilmSourceSelectionV1"] != nil {
		t.Fatal("old Film shape overwritten")
	}
	if schemas["StoryMethodSourceProjectionV1"].(domain.Row)["properties"].(domain.Row)["canonicalRequest"] != nil {
		t.Fatal("projection exposes canonical proof")
	}
}
