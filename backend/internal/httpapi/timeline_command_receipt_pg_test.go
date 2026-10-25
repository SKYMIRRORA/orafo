package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type timelineReceiptHTTPFixture struct {
	assetSearchHTTPFixture
	entity, take, track, clip, prefix string
}

func newTimelineReceiptHTTPFixture(t *testing.T) timelineReceiptHTTPFixture {
	t.Helper()
	base := newAssetSearchHTTPFixture(t)
	f := timelineReceiptHTTPFixture{assetSearchHTTPFixture: base, entity: domain.ID(), take: domain.ID(), clip: domain.ID(), prefix: "/api/v1/projects/" + base.project.ID}
	textHTTPExecute(t, base, textHTTPCommand(base, "entity.create", domain.Row{"id": f.entity, "type": "video", "title": "timeline HTTP metadata fixture"}, nil, nil))
	asset := domain.ID()
	if _, e := f.store.Execute(context.Background(), f.actor, textHTTPCommand(base, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "timeline-http-metadata.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("c", 64), "storage_key": "synthetic/" + asset, "duration_ms": 8000}, "take": domain.Row{"id": f.take, "entity_id": f.entity, "asset_id": asset, "label": "receipt protocol only; no renderer or supplier"}}, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, tr := range snap.Tracks {
		if tr["kind"] == "video" {
			f.track = domain.String(tr, "id")
		}
	}
	textHTTPExecute(t, base, textHTTPCommand(base, "clip.upsert", domain.Row{"id": f.clip, "entityId": f.entity, "takeId": f.take, "kind": "media", "trackId": f.track, "startTick": 0, "sourceInTick": 0, "durationTick": 4000}, []string{f.entity}, nil))
	return f
}
func (f timelineReceiptHTTPFixture) path(id string) string {
	return f.prefix + "/commands/" + id + "/receipt?branchId=" + f.project.BranchID
}
func (f timelineReceiptHTTPFixture) command(t *testing.T, body domain.Row) domain.Command {
	t.Helper()
	snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	revs := map[string]int64{}
	ids := []string{}
	for _, r := range snap.Clips {
		revs[domain.String(r, "id")] = int64(domain.Number(r, "revision"))
		ids = append(ids, domain.String(r, "id"))
	}
	for _, r := range snap.Tracks {
		revs[domain.String(r, "id")] = int64(domain.Number(r, "revision"))
	}
	c := textHTTPCommand(f.assetSearchHTTPFixture, "timeline.edit", body, []string{f.entity}, revs)
	c.Scope.UsageIDs = ids
	return c
}
func TestTimelineCommandReceiptHTTPDroppedCommitUndoAndRejectedOriginal(t *testing.T) {
	f := newTimelineReceiptHTTPFixture(t)
	var posts atomic.Int32
	results := make(chan []byte, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == f.prefix+"/commands" {
			posts.Add(1)
			inner := httptest.NewRecorder()
			f.api.ServeHTTP(inner, r)
			if inner.Code != http.StatusOK && inner.Code != http.StatusConflict {
				t.Errorf("inner POST %d %s", inner.Code, inner.Body.String())
			}
			results <- append([]byte(nil), inner.Body.Bytes()...)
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
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		req, e := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		req.AddCookie(f.cookie)
		req.Header.Set("Content-Type", "application/json")
		if method != http.MethodGet {
			req.Header.Set("X-CSRF-Token", f.csrf)
		}
		res, e := server.Client().Do(req)
		if status == 0 {
			if e == nil {
				res.Body.Close()
				t.Fatal("expected committed response loss")
			}
			return nil
		}
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("%s: %d %s", path, res.StatusCode, b)
		}
		return b
	}
	get := func(id string) domain.CommandReceiptV1 {
		t.Helper()
		var r domain.CommandReceiptV1
		if e := json.Unmarshal(call(http.MethodGet, f.path(id), nil, http.StatusOK), &r); e != nil {
			t.Fatal(e)
		}
		return r
	}
	edit := f.command(t, domain.Row{"operation": "trim", "usageId": f.clip, "startTick": 100, "endTick": 3500})
	wire := httpLeaseCommand(t, f.api, f.cookie, f.csrf, edit)
	call(http.MethodPost, f.prefix+"/commands", wire, 0)
	raw := <-results
	var result domain.Result
	if e := json.Unmarshal(raw, &result); e != nil {
		t.Fatal(e)
	}
	r := get(edit.CommandID)
	if r.State != "accepted" || r.Result == nil || !reflect.DeepEqual(*r.Result, result) || r.Request == nil || len(r.Request.EditLeases) != 0 || data.Hash(r.CanonicalRequest) != r.RequestHash || !reflect.DeepEqual(r, get(edit.CommandID)) {
		t.Fatal("lost ACK not recovered by original proof", r)
	}
	original, _ := json.Marshal(edit)
	returned, _ := json.Marshal(*r.Request)
	var a, b any
	json.Unmarshal(original, &a)
	json.Unmarshal(returned, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("original semantic request changed")
	}
	undo := textHTTPCommand(f.assetSearchHTTPFixture, "command.undo", domain.Row{"commandId": edit.CommandID}, []string{f.entity}, nil)
	undo.Scope.UsageIDs = []string{f.clip}
	call(http.MethodPost, f.prefix+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, undo), 0)
	<-results
	u := get(undo.CommandID)
	parent := get(edit.CommandID)
	if u.State != "accepted" || parent.UndoneBy == nil || *parent.UndoneBy != undo.CommandID || posts.Load() != 2 {
		t.Fatal("undo original proof lost", u, parent, posts.Load())
	}
	stale := f.command(t, domain.Row{"operation": "move", "usageId": f.clip, "startTick": 1000})
	staleWire := httpLeaseCommand(t, f.api, f.cookie, f.csrf, stale)
	revisions := domain.DecodeRow(staleWire["expectedRevisions"])
	revisions[f.clip] = 999
	staleWire["expectedRevisions"] = revisions
	call(http.MethodPost, f.prefix+"/commands", staleWire, 0)
	<-results
	rejected := get(stale.CommandID)
	if rejected.State != "rejected" || rejected.Code != "revision_conflict" || rejected.Result != nil || rejected.Request == nil || posts.Load() != 3 {
		t.Fatal("rejected original proof lost", rejected, posts.Load())
	}
}

func TestTimelineCommandReceiptHTTPActorReadTokenRevocationAndStrictReads(t *testing.T) {
	f := newTimelineReceiptHTTPFixture(t)
	ctx := context.Background()
	c := f.command(t, domain.Row{"operation": "trim", "usageId": f.clip, "startTick": 100, "endTick": 3500})
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	path := f.path(c.CommandID)
	original := request(f.api, http.MethodGet, path, nil, f.cookie, "")
	asRow(t, original, http.StatusOK)
	before, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		name, path string
		body       any
	}{
		{"unknown-query", path + "&ignored=true", nil},
		{"duplicate-branch", path + "&branchId=" + f.project.BranchID, nil},
		{"missing-branch", f.prefix + "/commands/" + c.CommandID + "/receipt", nil},
		{"body", path, domain.Row{"read": true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			asRow(t, request(f.api, http.MethodGet, test.path, test.body, f.cookie, ""), http.StatusBadRequest)
		})
	}
	nf := asRow(t, request(f.api, http.MethodGet, f.path(domain.ID()), nil, f.cookie, ""), http.StatusOK)
	if nf["state"] != "not_found" || nf["request"] != nil || nf["result"] != nil {
		t.Fatal("unknown inferred completion", nf)
	}
	if e = f.store.GrantTier(ctx, f.actor.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	token, e := f.store.IssueToken(ctx, f.actor, "timeline original read", "read")
	if e != nil {
		t.Fatal(e)
	}
	bearer := func(method, path string, body any) *httptest.ResponseRecorder {
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		q := httptest.NewRequest(method, path, bytes.NewReader(raw))
		q.Header.Set("Authorization", "Bearer "+domain.String(token, "token"))
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, q)
		return w
	}
	read := bearer(http.MethodGet, path, nil)
	asRow(t, read, http.StatusOK)
	if !bytes.Equal(original.Body.Bytes(), read.Body.Bytes()) {
		t.Fatal("read token changed original receipt")
	}
	asRow(t, bearer(http.MethodPost, f.prefix+"/commands", c), http.StatusForbidden)
	invitation := asRow(t, request(f.api, http.MethodPost, "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 24}, f.cookie, f.csrf), http.StatusCreated)
	joined := request(f.api, http.MethodPost, "/api/v1/invitations/accept", domain.Row{"token": domain.String(invitation, "token"), "name": "another timeline viewer", "password": "synthetic-timeline-viewer-only"}, nil, "")
	asRow(t, joined, http.StatusCreated)
	other := joined.Result().Cookies()[0]
	asRow(t, request(f.api, http.MethodGet, "/api/v1/projects/"+f.project.ID, nil, other, ""), http.StatusOK)
	asRow(t, request(f.api, http.MethodGet, path, nil, other, ""), http.StatusConflict)
	after, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("receipt reads changed authoring state", e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	for _, w := range []*httptest.ResponseRecorder{request(f.api, http.MethodGet, path, nil, f.cookie, ""), bearer(http.MethodGet, path, nil)} {
		if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
			t.Fatal("revoked reader retained receipt", w.Code)
		}
		if bytes.Contains(w.Body.Bytes(), []byte(c.CommandID)) {
			t.Fatal("revoked reply exposed original content")
		}
	}
}
