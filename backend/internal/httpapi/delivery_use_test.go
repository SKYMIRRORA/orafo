package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"testing"
	"time"
)

func TestDeliveryUseHTTPDownloadAdmissionRangeClockAndNoWrites(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var original bytes.Buffer
	if e := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 128, 72))); e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "真实固定封面.png", original.String())
	snap, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	briefID := domain.String(snap.Brief, "id")
	req, draft, fixedID := domain.ID(), domain.ID(), domain.ID()
	command := func(kind string, payload any, revisions map[string]int64) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revisions, Payload: b, CorrelationID: domain.ID()}
	}
	cp := "/api/v1/projects/" + f.project.ID + "/commands"
	base := "/api/v1/projects/" + f.project.ID + "/delivery"
	query := "?branchId=" + f.project.BranchID
	doc := domain.BriefDocument{SchemaVersion: 1, Goal: "用户明确选择的固定封面", Deliverables: []domain.DeliverableRequirement{{ID: req, Title: "封面", Format: "png", Required: true, Quantity: 1, ApproverID: f.actor.UserID}}}
	asRow(t, request(f.api, "POST", cp, command("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "交付使用检查 HTTP 测试"}, map[string]int64{briefID: 1}), f.cookie, f.csrf), 200)
	asRow(t, request(f.api, "POST", cp, command("delivery.saveDraft", domain.Row{"id": draft, "briefId": briefID, "bindings": []domain.DeliveryBinding{{RequirementID: req, Kind: "cover", AssetID: a.ID, Language: "不适用"}}}, map[string]int64{briefID: 2, draft: 0}), f.cookie, f.csrf), 200)
	preflight := asRow(t, request(f.api, "GET", base+query, nil, f.cookie, ""), 200)
	digest := domain.String(domain.DecodeRow(domain.DecodeRow(preflight["preflight"])["useCheck"]), "checkDigest")
	freeze := command("delivery.freeze", domain.Row{"id": fixedID, "draftId": draft, "useCheckDigest": digest}, map[string]int64{f.project.ID: int64(domain.Number(preflight, "projectRevision")), briefID: 2, draft: 1})
	asRow(t, request(f.api, "POST", base+"/freeze", freeze, f.cookie, f.csrf), 200)
	fixed := asRow(t, request(f.api, "GET", base+"/"+fixedID+query, nil, f.cookie, ""), 200)
	round := domain.String(domain.DecodeRow(fixed["round"]), "id")
	asRow(t, request(f.api, "POST", cp, command("review.decide", domain.Row{"roundId": round, "decision": "approved", "note": "已核对真实 PNG 字节"}, map[string]int64{round: 1}), f.cookie, f.csrf), 200)
	asRow(t, request(f.api, "POST", base+"/seal", command("delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": fixedID}, map[string]int64{fixedID: 1, round: 2}), f.cookie, f.csrf), 200)
	download := base + "/" + fixedID + "/download" + query
	get := func(headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", download, nil)
		r.AddCookie(f.cookie)
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, r)
		return w
	}
	first := get(nil)
	if first.Code != 200 || first.Header().Get("Content-Type") != "application/zip" || first.Header().Get("X-Asset-Use-Check-Digest") == "" || !strings.Contains(first.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("missing actual checked ZIP", first.Code, first.Body.String())
	}
	zipSHA := data.Hash(first.Body.String())
	manifestSHA := first.Header().Get("X-Manifest-SHA256")
	r := useHTTPRead(t, f, a.ID)
	values := r.Values
	values.OriginalDistribution = "forbidden"
	asRow(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", useHTTPCommand(f, r, values), f.cookie, f.csrf), 200)
	before := f.state(t)
	for _, headers := range []map[string]string{nil, {"Range": "bytes=0-9"}, {"If-Modified-Since": time.Now().Add(time.Hour).UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT")}} {
		w := get(headers)
		asRow(t, w, 409)
		if !bytes.Contains(w.Body.Bytes(), []byte("delivery_use_blocked")) || strings.HasPrefix(w.Body.String(), "PK") || w.Header().Get("Content-Disposition") != "" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("restriction bypassed through download/range/condition", w.Code, w.Body.String())
		}
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("download checks wrote project or tasks")
	}
	receipt := asRow(t, request(f.api, "GET", base+"/commands/"+freeze.CommandID+query, nil, f.cookie, ""), 200)
	if receipt["commandId"] != freeze.CommandID {
		t.Fatal("historical receipt lost")
	}
	// A real policy write during the final lock wait must be observed. The ZIP
	// has been verified and prepared before the handler requests its SHARE lock.
	r = useHTTPRead(t, f, a.ID)
	values = domain.UnknownAssetUseValues()
	expires := time.Now().Add(1800 * time.Millisecond).UTC()
	values.Expiry = domain.AssetUseExpiry{Mode: "at", At: expires.Format(time.RFC3339Nano)}
	values.TimeZone = "UTC"
	asRow(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", useHTTPCommand(f, r, values), f.cookie, f.csrf), 200)
	tx, e := f.store.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	var locked string
	if e = tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.project.ID).Scan(&locked); e != nil {
		t.Fatal(e)
	}
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- get(nil) }()
	waiting := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND query LIKE 'SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR SHARE%')`).Scan(&waiting)
		if waiting {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("download did not reach final admission lock")
	}
	if remain := time.Until(expires.Add(30 * time.Millisecond)); remain > 0 {
		time.Sleep(remain)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	late := <-result
	asRow(t, late, 409)
	if !bytes.Contains(late.Body.Bytes(), []byte("delivery_use_blocked")) || late.Header().Get("Content-Disposition") != "" {
		t.Fatal("expired during preparation leaked ZIP headers/body", late.Body.String())
	}
	// Restoring unknown data is not approval, but no explicit conflict is invented.
	r = useHTTPRead(t, f, a.ID)
	asRow(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", useHTTPCommand(f, r, domain.UnknownAssetUseValues()), f.cookie, f.csrf), 200)
	final := get(nil)
	if final.Code != 200 || data.Hash(final.Body.String()) != zipSHA || final.Header().Get("X-Manifest-SHA256") != manifestSHA {
		t.Fatal("current check mutated historical ZIP")
	}
	// A policy commit ordered before final admission must defeat a permissive
	// earlier preflight. This isolated SQL transaction simulates the policy
	// writer under the same aggregate lock, without changing a production row.
	change, e := f.store.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer change.Rollback(context.Background())
	if e = change.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.project.ID).Scan(&locked); e != nil {
		t.Fatal(e)
	}
	changedResult := make(chan *httptest.ResponseRecorder, 1)
	go func() { changedResult <- get(nil) }()
	waiting = false
	deadline = time.Now().Add(3 * time.Second)
	pid := int64(change.Conn().PgConn().PID())
	for time.Now().Before(deadline) {
		if e = f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)))`, pid).Scan(&waiting); e != nil {
			t.Fatal(e)
		}
		if waiting {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("concurrent policy test did not reach final lock")
	}
	changedValues := domain.UnknownAssetUseValues()
	changedValues.OriginalDistribution = "forbidden"
	raw, _ := json.Marshal(changedValues)
	if _, e = change.Exec(ctx, `UPDATE asset_use_records SET body=$2,values_digest=$3,revision=revision+1,registered_by=$4,registered_at=clock_timestamp(),updated_at=clock_timestamp() WHERE asset_id=$1`, a.ID, raw, domain.AssetUseValuesDigest(changedValues), f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if e = change.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	blocked := <-changedResult
	asRow(t, blocked, 409)
	if !bytes.Contains(blocked.Body.Bytes(), []byte("delivery_use_blocked")) || blocked.Header().Get("Content-Disposition") != "" {
		t.Fatal("stale preflight survived concurrent declaration commit", blocked.Body.String())
	}
	f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp(),revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID)
	denied := get(map[string]string{"Range": "bytes=0-9"})
	if denied.Code != 401 && denied.Code != 403 && denied.Code != 404 {
		t.Fatal("revoked member downloaded", denied.Code)
	}
}
