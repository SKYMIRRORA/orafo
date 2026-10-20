package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectLifecycleSummaryHTTPBoundsAndPrivacy(t *testing.T) {
	s, store := testAPI(t)
	setup := request(s, "POST", "/api/v1/auth/setup", domain.Row{"name": "摘要接口", "password": "local-summary-test"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	pr := asRow(t, request(s, "POST", "/api/v1/projects", domain.Row{"name": "同源摘要", "kind": "blank"}, cookie, csrf), 201)
	id := domain.String(pr, "id")
	path := "/api/v1/project-lifecycle-summaries?ids=" + id
	v := asRow(t, request(s, "GET", path+","+domain.ID(), nil, cookie, ""), 200)
	if len(v["items"].([]any)) != 1 || len(v["issues"].([]any)) != 1 {
		t.Fatal(v)
	}
	first := domain.DecodeRow(v["items"].([]any)[0])
	if domain.String(domain.DecodeRow(first["phase"]), "stage") != "draft" || domain.String(first, "checkedAt") == "" {
		t.Fatal(first)
	}
	for _, query := range []string{"", id + "," + id, "bad-id", strings.TrimSuffix(strings.Repeat(id+",", 13), ",")} {
		asRow(t, request(s, "GET", "/api/v1/project-lifecycle-summaries?ids="+query, nil, cookie, ""), 400)
	}
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	ws := domain.String(domain.DecodeRow(session["workspace"]), "id")
	store.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, ws, user)
	asRow(t, request(s, "GET", path, nil, cookie, ""), 200)
	store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, ws, user)
	denied := request(s, "GET", path, nil, cookie, "")
	if denied.Code != 401 && denied.Code != 403 {
		t.Fatal(denied.Code)
	}
}

func TestProjectLifecycleHTTPPhysicalProvisionAndReadOnlyReceipt(t *testing.T) {
	server, store := testAPI(t)
	ctx := context.Background()
	setup := request(server, "POST", "/api/v1/auth/setup", domain.Row{"name": "阶段验收", "password": "local-lifecycle-test"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	workspace := domain.String(domain.DecodeRow(session["workspace"]), "id")
	pr := asRow(t, request(server, "POST", "/api/v1/projects", domain.Row{"name": "真实PNG提供记录", "kind": "blank"}, cookie, csrf), 201)
	id, branch := domain.String(pr, "id"), domain.String(pr, "branchId")
	base := "/api/v1/projects/" + id
	query := "?branchId=" + branch
	p := data.Principal{UserID: user, WorkspaceID: workspace, Role: "owner"}
	command := func(kind string, payload any, revs map[string]int64) domain.Command {
		raw, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: workspace, ProjectID: id, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: user}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revs, Payload: raw, CorrelationID: domain.ID()}
	}
	var raw bytes.Buffer
	if e := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 128, 72))); e != nil {
		t.Fatal(e)
	}
	file, e := server.Assets.PrepareArchive(ctx, p, "阶段封面.png", data.Hash(raw.String()), int64(raw.Len()), bytes.NewReader(raw.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	aid := domain.ID()
	_, e = store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, aid, workspace, id, file["name"], file["mime_type"], file["size"], file["sha256"], file["storage_key"], file["width"], file["height"])
	if e != nil {
		t.Fatal(e)
	}
	snap, e := store.Snapshot(ctx, p, id)
	if e != nil {
		t.Fatal(e)
	}
	briefID := domain.String(snap.Brief, "id")
	reqID, draftID, fixedID := domain.ID(), domain.ID(), domain.ID()
	doc := domain.BriefDocument{SchemaVersion: 1, Goal: "核对固定文件实际提供", Deliverables: []domain.DeliverableRequirement{{ID: reqID, Title: "封面", Format: "png", Required: true, Quantity: 1, ApproverID: user, AspectRatio: "16:9"}}}
	asRow(t, request(server, "POST", base+"/commands", command("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "实际HTTP隔离验收"}, map[string]int64{briefID: 1}), cookie, csrf), 200)
	asRow(t, request(server, "POST", base+"/commands", command("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "bindings": []domain.DeliveryBinding{{RequirementID: reqID, Kind: "cover", AssetID: aid, Language: "不适用"}}}, map[string]int64{draftID: 0, briefID: 2}), cookie, csrf), 200)
	v := asRow(t, request(server, "GET", base+"/overview", nil, cookie, ""), 200)
	asRow(t, request(server, "POST", base+"/delivery/freeze", command("delivery.freeze", domain.Row{"id": fixedID, "draftId": draftID}, map[string]int64{id: int64(domain.Number(v, "projectRevision")), briefID: 2, draftID: 1}), cookie, csrf), 200)
	fixed := asRow(t, request(server, "GET", base+"/delivery/"+fixedID+query, nil, cookie, ""), 200)
	round := domain.DecodeRow(fixed["round"])
	rid := domain.String(round, "id")
	asRow(t, request(server, "POST", base+"/commands", command("review.decide", domain.Row{"roundId": rid, "decision": "approved", "note": "实物SHA已验证"}, map[string]int64{rid: 1}), cookie, csrf), 200)
	asRow(t, request(server, "POST", base+"/delivery/seal", command("delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": fixedID}, map[string]int64{fixedID: 1, rid: 2}), cookie, csrf), 200)
	v = asRow(t, request(server, "GET", base+"/overview", nil, cookie, ""), 200)
	if domain.String(domain.DecodeRow(v["phase"]), "stage") == "delivered" {
		t.Fatal("sealed is not provided")
	}
	pkg := domain.DecodeRow(domain.DecodeRow(v["currentDelivery"])["package"])
	provide := command("project.lifecycle.provide", domain.Row{"baseDigest": v["basisDigest"], "deliveryRevisionId": fixedID, "manifestSha256": pkg["manifestSha256"], "information": domain.ProvisionInformation{Recipient: "隔离测试接收人", Method: "provided_elsewhere", ProvidedAt: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), Evidence: "测试人明确记录，不发送外部消息", Confirmed: true}}, map[string]int64{id: int64(domain.Number(v, "projectRevision"))})
	asRow(t, request(server, "POST", base+"/commands", provide, cookie, csrf), 422)
	disk := filepath.Join(server.Assets.Root, domain.String(file, "storage_key"))
	original, e := os.ReadFile(disk)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(disk, []byte("corrupted"), 0600); e != nil {
		t.Fatal(e)
	}
	r := request(server, "POST", base+"/lifecycle/provide", provide, cookie, csrf)
	if r.Code != 409 || !bytes.Contains(r.Body.Bytes(), []byte("checksum_mismatch")) {
		t.Fatal(r.Code, r.Body.String())
	}
	if e = os.WriteFile(disk, original, 0600); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(server, "POST", base+"/lifecycle/provide", provide, cookie, csrf), 200)
	v = asRow(t, request(server, "GET", base+"/overview", nil, cookie, ""), 200)
	if domain.String(domain.DecodeRow(v["phase"]), "stage") != "delivered" {
		t.Fatal(v["phase"])
	}
	before := domain.Number(v, "projectRevision")
	_, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, workspace, user)
	if e != nil {
		t.Fatal(e)
	}
	receipt := asRow(t, request(server, "GET", base+"/lifecycle/commands/"+provide.CommandID+query, nil, cookie, ""), 200)
	if receipt["actorId"] != user || receipt["commandId"] != provide.CommandID {
		t.Fatal(receipt)
	}
	asRow(t, request(server, "GET", base+"/lifecycle/commands/"+domain.ID()+query, nil, cookie, ""), 404)
	asRow(t, request(server, "GET", base+"/lifecycle/commands/"+provide.CommandID+"?branchId="+domain.ID(), nil, cookie, ""), 404)
	asRow(t, request(server, "POST", base+"/lifecycle/provide", provide, cookie, csrf), 403)
	v = asRow(t, request(server, "GET", base+"/overview", nil, cookie, ""), 200)
	if domain.Number(v, "projectRevision") != before {
		t.Fatal("GET changed project")
	}
	_, e = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, workspace, user)
	if e != nil {
		t.Fatal(e)
	}
	denied := request(server, "GET", base+"/lifecycle/commands/"+provide.CommandID+query, nil, cookie, "")
	if denied.Code != 401 && denied.Code != 403 {
		t.Fatal("disabled member receipt access", denied.Code)
	}
}
