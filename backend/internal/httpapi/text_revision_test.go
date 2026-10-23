package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type textHTTPFixture struct {
	assetSearchHTTPFixture
	targets      []domain.TextRevisionTarget
	original     string
	req          domain.TextRevisionRequestV1
	scriptEntity string
}

func textHTTPCommand(f assetSearchHTTPFixture, kind string, payload any, ids []string, revs map[string]int64) domain.Command {
	raw, _ := json.Marshal(payload)
	return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: ids}, ExpectedRevisions: revs, Payload: raw, CorrelationID: domain.ID()}
}
func textHTTPExecute(t *testing.T, f assetSearchHTTPFixture, c domain.Command) domain.Row {
	t.Helper()
	cmd := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	return asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", cmd, f.cookie, f.csrf), 200)
}
func newTextHTTPFixture(t *testing.T) textHTTPFixture {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	out := textHTTPFixture{assetSearchHTTPFixture: f, original: "从 20 增至 30"}
	plain, design, caption, script, doc, block := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	out.scriptEntity = script
	props := domain.Row{"width": 600, "height": 400, "elements": []domain.Row{{"id": "heading", "type": "text", "x": 10, "y": 20, "width": 200, "height": 40, "text": out.original}, {"id": "other", "type": "text", "x": 10, "y": 90, "width": 100, "height": 30, "text": "其它文字"}}}
	for _, spec := range []struct {
		id, kind string
		props    domain.Row
	}{{plain, "text", domain.Row{}}, {design, "design", props}, {script, "script", domain.Row{}}} {
		textHTTPExecute(t, f, textHTTPCommand(f, "entity.create", domain.Row{"id": spec.id, "type": spec.kind, "title": "文字测试 " + spec.kind, "content": out.original, "properties": spec.props}, []string{}, map[string]int64{}))
	}
	textHTTPExecute(t, f, textHTTPCommand(f, "caption.upsert", domain.Row{"id": caption, "startTick": 0, "endTick": 2000, "text": out.original}, []string{}, map[string]int64{}))
	textHTTPExecute(t, f, textHTTPCommand(f, "script.initialize", domain.Row{"id": doc, "entityId": script, "blocks": []domain.ScriptBlock{{ID: block, Kind: "action", Text: out.original, ContentRevision: 1}}, "scenes": []domain.ScriptScene{}}, []string{script}, map[string]int64{script: 1}))
	out.targets = []domain.TextRevisionTarget{{Kind: "entity-content", ResourceID: plain}, {Kind: "design-layer", ResourceID: design, PartID: "heading"}, {Kind: "caption-text", ResourceID: caption}, {Kind: "script-block", ResourceID: doc, PartID: block}}
	out.req = domain.TextRevisionRequestV1{ProposalID: domain.ID(), BranchID: f.project.BranchID, Changes: []domain.TextRevisionEdit{}, SpeechMarks: []domain.SpeechRevisionMark{}}
	for _, target := range out.targets {
		out.req.Changes = append(out.req.Changes, domain.TextRevisionEdit{Target: target, ExpectedRevision: 1, BeforeSHA256: domain.ScriptHash(out.original), After: "从 20 增至 35"})
	}
	return out
}
func textPreview(t *testing.T, f textHTTPFixture) data.TextRevisionPreview {
	t.Helper()
	w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/preview", f.req, f.cookie, f.csrf)
	asRow(t, w, 200)
	var out data.TextRevisionPreview
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func textApply(f textHTTPFixture, p data.TextRevisionPreview) domain.Command {
	return textHTTPCommand(f.assetSearchHTTPFixture, "content.revision.apply", domain.Row{"plan": p.Plan}, p.CommandScope.EntityIDs, p.ExpectedRevisions)
}
func textUndoPreview(t *testing.T, f textHTTPFixture, id string) data.TextRevisionUndoPreview {
	t.Helper()
	w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/undo-preview", domain.Row{"branchId": f.project.BranchID, "commandId": id}, f.cookie, f.csrf)
	asRow(t, w, 200)
	var out data.TextRevisionUndoPreview
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func textSnapshot(t *testing.T, f textHTTPFixture) domain.Snapshot {
	t.Helper()
	s, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func textEntity(s domain.Snapshot, id string) domain.Row {
	for _, e := range s.Entities {
		if e["id"] == id {
			return e
		}
	}
	return nil
}
func textPatch(t *testing.T, f textHTTPFixture, target domain.TextRevisionTarget, text string) {
	t.Helper()
	s := textSnapshot(t, f)
	switch target.Kind {
	case "entity-content":
		e := textEntity(s, target.ResourceID)
		textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "entity.update", domain.Row{"id": target.ResourceID, "content": text}, []string{target.ResourceID}, map[string]int64{target.ResourceID: int64(domain.Number(e, "revision"))}))
	case "design-layer":
		e := textEntity(s, target.ResourceID)
		p := domain.DecodeRow(e["properties"])
		elements := p["elements"].([]any)
		for i, raw := range elements {
			layer := domain.DecodeRow(raw)
			if layer["id"] == target.PartID {
				layer["text"] = text
				elements[i] = map[string]any(layer)
			}
		}
		textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "entity.update", domain.Row{"id": target.ResourceID, "properties": p}, []string{target.ResourceID}, map[string]int64{target.ResourceID: int64(domain.Number(e, "revision"))}))
	case "caption-text":
		for _, c := range s.Captions {
			if c["id"] == target.ResourceID {
				textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "caption.upsert", domain.Row{"id": target.ResourceID, "startTick": c["startTick"], "endTick": c["endTick"], "text": text}, []string{}, map[string]int64{target.ResourceID: int64(domain.Number(c, "revision"))}))
			}
		}
	}
}
func TestTextRevisionHTTPAtomicApplyGroupedUndoAndReceipt(t *testing.T) {
	f := newTextHTTPFixture(t)
	before := textSnapshot(t, f)
	p := textPreview(t, f)
	textRevisionSample(t, "preview-request", f.req)
	textRevisionSample(t, "preview-response", p)
	afterPreview := textSnapshot(t, f)
	if !reflect.DeepEqual(before, afterPreview) {
		t.Fatal("read preview changed business")
	}
	c := textApply(f, p)
	saved := textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	if len(saved["changes"].([]any)) != 5 {
		t.Fatal("expected four targets plus script projection in one command")
	}
	snap := textSnapshot(t, f)
	design := textEntity(snap, f.targets[1].ResourceID)
	props := domain.DecodeRow(design["properties"])
	props["width"] = 800.0
	textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "entity.update", domain.Row{"id": design["id"], "title": "人工保留标题", "properties": props}, []string{f.targets[1].ResourceID}, map[string]int64{f.targets[1].ResourceID: int64(domain.Number(design, "revision"))}))
	undo := textUndoPreview(t, f, c.CommandID)
	textRevisionSample(t, "undo-preview-response", undo)
	u := textHTTPCommand(f.assetSearchHTTPFixture, "content.revision.undo", domain.Row{"commandId": c.CommandID, "expectedUndoDigest": undo.Plan.Digest}, undo.CommandScope.EntityIDs, undo.ExpectedRevisions)
	textHTTPExecute(t, f.assetSearchHTTPFixture, u)
	end := textSnapshot(t, f)
	d := textEntity(end, f.targets[1].ResourceID)
	if d["title"] != "人工保留标题" || domain.Number(domain.DecodeRow(d["properties"]), "width") != 800 {
		t.Fatal("group undo overwrote unrelated user edits")
	}
	for _, e := range end.Entities {
		if e["id"] == f.targets[0].ResourceID || e["id"] == f.scriptEntity {
			if e["content"] != f.original {
				t.Fatal("text inverse missing")
			}
		}
	}
	// A reopened HTTP server reads the immutable stored receipt after subsequent undo.
	restarted := New(f.store, f.api.Assets)
	route := "/api/v1/projects/" + f.project.ID + "/text-revisions/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	receipt := asRow(t, request(restarted, "GET", route, nil, f.cookie, ""), 200)
	textRevisionSample(t, "accepted-receipt", receipt)
	semantic := c
	semantic.EditLeases = nil
	want, _ := json.Marshal(semantic)
	var wantRequest any
	json.Unmarshal(want, &wantRequest)
	if !reflect.DeepEqual(receipt["request"], wantRequest) {
		t.Fatal("accepted receipt omitted original semantic envelope")
	}
	if receipt["state"] != "accepted" || receipt["undoneBy"] != u.CommandID || domain.DecodeRow(receipt["result"])["commandId"] != c.CommandID {
		t.Fatal("receipt was reconstructed from current state")
	}
	replay := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 200)
	if replay["replayed"] != true {
		t.Fatal("same ID did not replay")
	}
}
func TestTextRevisionHTTPPermanentConflictZeroWriteAndLateOriginal(t *testing.T) {
	f := newTextHTTPFixture(t)
	p := textPreview(t, f)
	c := textApply(f, p)
	textPatch(t, f, f.targets[0], "人工修改")
	before := textSnapshot(t, f)
	r := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409)
	if r["code"] != "text_revision_rejected" {
		t.Fatal(r)
	}
	fact := domain.DecodeRow(domain.DecodeRow(r["details"])["textRevisionAdmission"])
	textRevisionSample(t, "rejected-error", r)
	if fact["state"] != "rejected" || fact["code"] != "text_revision_changed" {
		t.Fatal(fact)
	}
	if !reflect.DeepEqual(before, textSnapshot(t, f)) {
		t.Fatal("one conflict partially changed other targets")
	}
	route := "/api/v1/projects/" + f.project.ID + "/text-revisions/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	queried := asRow(t, request(New(f.store, f.api.Assets), "GET", route, nil, f.cookie, ""), 409)
	if !reflect.DeepEqual(queried["details"], r["details"]) {
		t.Fatal("durable rejection changed on reopen")
	}
	late := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409)
	if !reflect.DeepEqual(late["details"], r["details"]) {
		t.Fatal("late request escaped original rejection")
	}
	c.CorrelationID = domain.ID()
	wrong := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409)
	if wrong["code"] != "idempotency_conflict" {
		t.Fatal(wrong)
	}
	var accepts, rejects int
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands WHERE id=$1),(SELECT count(*) FROM text_revision_admissions WHERE id=$1)`, c.CommandID).Scan(&accepts, &rejects); e != nil || accepts != 0 || rejects != 1 {
		t.Fatal("accept/reject not exclusive", e, accepts, rejects)
	}
}
func TestTextRevisionHTTPABAThreeTargetsBlocked(t *testing.T) {
	for _, kind := range []string{"entity-content", "caption-text", "design-layer"} {
		t.Run(kind, func(t *testing.T) {
			f := newTextHTTPFixture(t)
			p := textPreview(t, f)
			c := textApply(f, p)
			textHTTPExecute(t, f.assetSearchHTTPFixture, c)
			var target domain.TextRevisionTarget
			for _, x := range f.targets {
				if x.Kind == kind {
					target = x
				}
			}
			u0 := textUndoPreview(t, f, c.CommandID)
			undoCommand := textHTTPCommand(f.assetSearchHTTPFixture, "content.revision.undo", domain.Row{"commandId": c.CommandID, "expectedUndoDigest": u0.Plan.Digest}, u0.CommandScope.EntityIDs, u0.ExpectedRevisions)
			textPatch(t, f, target, "后来人工内容")
			textPatch(t, f, target, "从 20 增至 35")
			before := textSnapshot(t, f)
			r := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/undo-preview", domain.Row{"branchId": f.project.BranchID, "commandId": c.CommandID}, f.cookie, f.csrf), 409)
			if r["code"] != "undo_conflict" {
				t.Fatal(r)
			}
			actual := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", undoCommand, f.cookie, f.csrf), 409)
			if actual["code"] != "text_revision_rejected" || domain.DecodeRow(domain.DecodeRow(actual["details"])["textRevisionAdmission"])["code"] != "undo_conflict" {
				t.Fatal("late original undo escaped ABA fence", actual)
			}
			if !reflect.DeepEqual(before, textSnapshot(t, f)) {
				t.Fatal("ABA preview mutated business")
			}
		})
	}
}
func TestTextRevisionHTTPScript100001AndBranchScope(t *testing.T) {
	f := newTextHTTPFixture(t)
	f.req.Changes = f.req.Changes[3:]
	f.req.Changes[0].After = strings.Repeat("a", 100001)
	before := textSnapshot(t, f)
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/preview", f.req, f.cookie, f.csrf), 400)
	if !reflect.DeepEqual(before, textSnapshot(t, f)) {
		t.Fatal("overlimit preview wrote")
	}
	f.req.BranchID = domain.ID()
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/preview", f.req, f.cookie, f.csrf), 404)
}
func TestTextRevisionHTTPConcurrentSameIDLostReplyAndLeaseTransient(t *testing.T) {
	f := newTextHTTPFixture(t)
	p := textPreview(t, f)
	c := textApply(f, p)
	beforeMissingLease := textSnapshot(t, f)
	missing := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409)
	if !reflect.DeepEqual(beforeMissingLease, textSnapshot(t, f)) {
		t.Fatal("lease rejection left attempted text writes behind")
	}
	if missing["code"] != "lease_required" {
		t.Fatal(missing)
	}
	var count int
	f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, c.CommandID).Scan(&count)
	if count != 0 {
		t.Fatal("temporary lease error became permanent")
	}
	prepared := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	results := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", prepared, f.cookie, f.csrf)
		}()
	}
	wg.Wait()
	close(results)
	replayed := 0
	for w := range results {
		r := asRow(t, w, 200)
		if r["replayed"] == true {
			replayed++
		}
	}
	if replayed != 1 {
		t.Fatal("same ID committed twice", replayed)
	}
	// Both browser replies may be lost; original identity still resolves via GET.
	receipt := asRow(t, request(New(f.store, f.api.Assets), "GET", "/api/v1/projects/"+f.project.ID+"/text-revisions/commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, f.cookie, ""), 200)
	if receipt["state"] != "accepted" {
		t.Fatal(receipt)
	}
}
func TestTextRevisionHTTPTimeoutRemainsUnknownThenDurableReject(t *testing.T) {
	f := newTextHTTPFixture(t)
	p := textPreview(t, f)
	c := textApply(f, p)
	prepared := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	tx, e := f.store.Pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(context.Background(), `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(prepared)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest("POST", "/api/v1/projects/"+f.project.ID+"/commands", bytes.NewReader(raw)).WithContext(ctx)
	req.AddCookie(f.cookie)
	req.Header.Set("X-CSRF-Token", f.csrf)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, req)
	tx.Rollback(context.Background())
	var count int
	if e = f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, c.CommandID).Scan(&count); e != nil || count != 0 {
		t.Fatal("timeout recorded false refusal", e)
	}
	textPatch(t, f, f.targets[0], "已改原文")
	r := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", prepared, f.cookie, f.csrf), 409)
	if r["code"] != "text_revision_rejected" {
		t.Fatal(r)
	}
}
func TestTextRevisionHTTPFreshPermissionsAndNoReceiptLeak(t *testing.T) {
	f := newTextHTTPFixture(t)
	p := textPreview(t, f)
	c := textApply(f, p)
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	route := "/api/v1/projects/" + f.project.ID + "/text-revisions/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 200)
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/preview", f.req, f.cookie, f.csrf), 403)
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	response := request(f.api, "GET", route, nil, f.cookie, "")
	if response.Code == http.StatusOK || strings.Contains(response.Body.String(), c.CommandID) {
		t.Fatal("revoked identity read original command")
	}
}

func TestTextRevisionHTTPRequiredTextAndStrictFields(t *testing.T) {
	f := newTextHTTPFixture(t)
	before := textSnapshot(t, f)
	raw, _ := json.Marshal(f.req)
	var body domain.Row
	json.Unmarshal(raw, &body)
	first := domain.DecodeRow(body["changes"].([]any)[0])
	for _, kind := range []string{"missing", "null", "wrong-case", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			change := domain.DecodeRow(first)
			delete(change, "after")
			switch kind {
			case "null":
				change["after"] = nil
			case "wrong-case":
				change["After"] = "bad"
			case "unknown":
				change["after"] = "valid"
				change["extra"] = true
			}
			body["changes"] = []any{change}
			asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/preview", body, f.cookie, f.csrf), 400)
		})
	}
	if !reflect.DeepEqual(before, textSnapshot(t, f)) {
		t.Fatal("malformed preview wrote business")
	}
}
func TestTextRevisionHTTPMissingSemanticReceiptStaysUnknown(t *testing.T) {
	f := newTextHTTPFixture(t)
	c := textApply(f, textPreview(t, f))
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	// An old/incomplete CommandLog must not be disguised as a complete original envelope.
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE commands SET semantic_request=NULL WHERE id=$1`, c.CommandID); e != nil {
		t.Fatal(e)
	}
	r := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/text-revisions/commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, f.cookie, "")
	if r.Code == 200 || !strings.Contains(r.Body.String(), "text_revision_receipt_unavailable") {
		t.Fatal("missing original envelope was invented", r.Code)
	}
}

func textRevisionSample(t *testing.T, name string, value any) {
	t.Helper()
	dir := os.Getenv("ORAFO_TEXT_REVISION_EVIDENCE_DIR")
	if dir == "" {
		return
	}
	raw, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestTextRevisionHTTPStyledCaptionPreview(t *testing.T) {
	f := newTextHTTPFixture(t)
	id := f.targets[2].ResourceID
	textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "caption.upsert", domain.Row{"id": id, "startTick": 0, "endTick": 2000, "text": f.original, "style": domain.DefaultCaptionStyle()}, []string{}, map[string]int64{id: 1}))
	f.req.Changes = f.req.Changes[2:3]
	f.req.Changes[0].ExpectedRevision = 2
	for _, value := range []string{"", strings.Repeat("中", 2001)} {
		f.req.Changes[0].After = value
		r := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/preview", f.req, f.cookie, f.csrf), 400)
		if r["code"] != "invalid_caption_text" {
			t.Fatal(r)
		}
	}
}

func textRawRequest(f textHTTPFixture, route string, raw []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", route, bytes.NewReader(raw))
	r.AddCookie(f.cookie)
	r.Header.Set("X-CSRF-Token", f.csrf)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	return w
}
func TestTextRevisionHTTPUnicodeScalarAndDuplicateBoundary(t *testing.T) {
	f := newTextHTTPFixture(t)
	f.req.Changes = f.req.Changes[:1]
	raw, _ := json.Marshal(f.req)
	token, _ := json.Marshal(f.req.Changes[0].After)
	route := "/api/v1/projects/" + f.project.ID + "/text-revisions/preview"
	before := textSnapshot(t, f)
	for _, tc := range []struct {
		value  string
		status int
	}{{`"\ud800"`, 400}, {`"\udc00"`, 400}, {`"\ud83d\ude00"`, 200}, {`"\ufffd"`, 200}, {`"�"`, 200}} {
		t.Run(tc.value, func(t *testing.T) {
			asRow(t, textRawRequest(f, route, bytes.Replace(raw, token, []byte(tc.value), 1)), tc.status)
		})
	}
	duplicate := bytes.Replace(raw, []byte(`"after":`), []byte(`"after":"wrong","after":`), 1)
	asRow(t, textRawRequest(f, route, duplicate), 400)
	badUTF := bytes.Replace(raw, token, []byte{'"', 0xff, '"'}, 1)
	asRow(t, textRawRequest(f, route, badUTF), 400)
	if !reflect.DeepEqual(before, textSnapshot(t, f)) {
		t.Fatal("raw scalar preview wrote")
	}
	// The command boundary validates original raw JSON before an accepted receipt can match.
	c := textApply(f, textPreview(t, f))
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	b, _ := json.Marshal(c)
	repeated := bytes.Replace(b, []byte(`"after":`), []byte(`"after":"wrong","after":`), 1)
	asRow(t, textRawRequest(f, "/api/v1/projects/"+f.project.ID+"/commands", repeated), 400)
}
func TestTextRevisionHTTPReceiptScopeAndMeaningfulReplayChanges(t *testing.T) {
	f := newTextHTTPFixture(t)
	if err := f.store.GrantTier(context.Background(), f.actor.WorkspaceID, "yufeng"); err != nil {
		t.Fatal(err)
	}
	c := textApply(f, textPreview(t, f))
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	route := "/api/v1/projects/" + f.project.ID + "/text-revisions/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	invite := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "editor", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "other-text-editor", "password": "test-text-editor-password"}, nil, "")
	ss := asRow(t, joined, 201)
	cookie := joined.Result().Cookies()[0]
	no := asRow(t, request(f.api, "GET", route, nil, cookie, ""), 404)
	if strings.Contains(mustJSONText(no), "beforeSHA256") {
		t.Fatal("other actor received original content")
	}
	other := c
	other.Actor.ID = domain.String(domain.DecodeRow(ss["user"]), "id")
	r := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", other, cookie, domain.String(ss, "csrfToken")), 409)
	if r["code"] != "idempotency_conflict" {
		t.Fatal(r)
	}
	second := request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "另一个项目", "kind": "blank"}, f.cookie, f.csrf)
	asRow(t, second, 201)
	var project domain.Project
	json.Unmarshal(second.Body.Bytes(), &project)
	asRow(t, request(f.api, "GET", "/api/v1/projects/"+project.ID+"/text-revisions/commands/"+c.CommandID+"?branchId="+project.BranchID, nil, f.cookie, ""), 404)

	branchID := domain.ID()
	current := textSnapshot(t, f)
	owners := []string{}
	for _, entity := range current.Entities {
		owners = append(owners, domain.String(entity, "id"))
	}
	textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "branch.create", domain.Row{"id": branchID, "name": "独立文字分支"}, owners, map[string]int64{f.project.BranchID: current.Project.BranchHeadRevision}))
	asRow(t, request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/text-revisions/commands/"+c.CommandID+"?branchId="+branchID, nil, f.cookie, ""), 404)
	foreignPreview := f.req
	foreignPreview.BranchID = branchID
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/text-revisions/preview", foreignPreview, f.cookie, f.csrf), 403)
	for _, change := range []string{"correlation", "revision", "scope"} {
		t.Run(change, func(t *testing.T) {
			raw, _ := json.Marshal(c)
			var changed domain.Command
			json.Unmarshal(raw, &changed)
			switch change {
			case "correlation":
				changed.CorrelationID = domain.ID()
			case "revision":
				for key := range changed.ExpectedRevisions {
					changed.ExpectedRevisions[key]++
					break
				}
			case "scope":
				changed.Scope.EntityIDs = append(changed.Scope.EntityIDs, domain.ID())
			}
			reply := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", changed, f.cookie, f.csrf), 409)
			if reply["code"] != "idempotency_conflict" {
				t.Fatal(reply)
			}
		})
	}
}
func mustJSONText(v any) string { b, _ := json.Marshal(v); return string(b) }
