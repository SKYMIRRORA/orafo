package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestChangeSetHTTPOriginalReceiptAfterDroppedResponse(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	prefix := "/api/v1/projects/" + f.project.ID
	entity := domain.ID()
	textHTTPExecute(t, f, textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "shot", "title": "只换这一处"}, nil, nil))
	takes := []string{}
	for n := 0; n < 2; n++ {
		original := image.NewNRGBA(image.Rect(0, 0, 3, 2))
		original.SetNRGBA(0, 0, color.NRGBA{R: uint8(100 + n*50), A: 255})
		var file bytes.Buffer
		if e := png.Encode(&file, original); e != nil {
			t.Fatal(e)
		}
		_, take, e := f.api.Assets.RegisterOperationInBranch(ctx, f.actor, f.project.ID, f.project.BranchID, entity, domain.ID(), "original.png", "image/png", bytes.NewReader(file.Bytes()))
		if e != nil {
			t.Fatal(e)
		}
		takes = append(takes, take.ID)
	}
	snap, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	track := ""
	for _, row := range snap.Tracks {
		if row["kind"] == "video" {
			track = domain.String(row, "id")
		}
	}
	usage := domain.ID()
	textHTTPExecute(t, f, textHTTPCommand(f, "clip.upsert", domain.Row{"id": usage, "entityId": entity, "takeId": takes[0], "kind": "media", "trackId": track, "startTick": 0, "sourceInTick": 0, "durationTick": 3000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}, []string{entity}, nil))
	input := domain.ChangeSetRequestV1{SchemaVersion: 1, Kind: domain.ChangeSetUsageReplaceV1, BranchID: f.project.BranchID, UsageID: usage, NewTakeID: takes[1], Evidence: "只换当前这一处，保留其他内容"}
	before, _ := f.store.Snapshot(ctx, f.actor, f.project.ID)
	var count int64
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&count); e != nil {
		t.Fatal(e)
	}
	response := request(f.api, "POST", prefix+"/change-sets/preview", input, f.cookie, f.csrf)
	asRow(t, response, 200)
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("preview cache boundary missing")
	}
	var plan domain.ChangeSetPlanV1
	if e = json.Unmarshal(response.Body.Bytes(), &plan); e != nil {
		t.Fatal(e)
	}
	after, _ := f.store.Snapshot(ctx, f.actor, f.project.ID)
	var afterCount int64
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&afterCount)
	if !reflect.DeepEqual(before, after) || count != afterCount {
		t.Fatal("preview wrote original project")
	}
	unknown := domain.DecodeRow(input)
	unknown["selector"] = "anything"
	if w := request(f.api, "POST", prefix+"/change-sets/preview", unknown, f.cookie, f.csrf); w.Code < 400 {
		t.Fatal("arbitrary selector accepted")
	}
	if w := request(f.api, "POST", prefix+"/change-sets/preview", input, nil, ""); w.Code < 400 {
		t.Fatal("anonymous preview exposed scope")
	}
	command := textHTTPCommand(f, "clip.replaceTake", domain.Row{"usageId": usage, "oldTakeId": takes[0], "newTakeId": takes[1], "sourceMap": plan.SourceMap, "changeSet": plan}, []string{entity}, plan.ExpectedRevisions)
	command.Scope.UsageIDs = []string{usage}
	wire := httpLeaseCommand(t, f.api, f.cookie, f.csrf, command)
	var posts atomic.Int32
	applied := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == prefix+"/commands" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("application failed: %d %s", rr.Code, rr.Body.String())
			}
			applied <- append([]byte(nil), rr.Body.Bytes()...)
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	raw, _ := json.Marshal(wire)
	q, _ := http.NewRequest("POST", server.URL+prefix+"/commands", bytes.NewReader(raw))
	q.AddCookie(f.cookie)
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-CSRF-Token", f.csrf)
	if result, err := server.Client().Do(q); err == nil {
		result.Body.Close()
		t.Fatal("response was not dropped")
	}
	q, _ = http.NewRequest("GET", server.URL+prefix+"/commands/"+command.CommandID+"/receipt?branchId="+f.project.BranchID, nil)
	q.AddCookie(f.cookie)
	result, err := server.Client().Do(q)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Body.Close()
	body, _ := io.ReadAll(result.Body)
	var receipt domain.CommandReceiptV1
	if json.Unmarshal(body, &receipt) != nil || result.StatusCode != 200 || receipt.State != "accepted" || receipt.Request == nil || receipt.Result == nil {
		t.Fatalf("lost original receipt %d %s", result.StatusCode, body)
	}
	var retained map[string]any
	json.Unmarshal(receipt.Request.Payload, &retained)
	if retained["changeSet"] == nil || receipt.Request.Type != "clip.replaceTake" || receipt.Result.CommandID != command.CommandID || len(<-applied) == 0 || posts.Load() != 1 {
		t.Fatal("recovery replaced original identity or lost proposal")
	}
	final, _ := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if len(final.Clips) != 1 || domain.String(final.Clips[0], "takeId") != takes[1] {
		t.Fatal("original usage was not applied")
	}
	if !reflect.DeepEqual(before.Takes, final.Takes) {
		t.Fatal("changed node adoption")
	}
}

func TestChangeSetOpenAPIClosedAdapter(t *testing.T) {
	spec := OpenAPI()
	paths := spec["paths"].(domain.Row)
	if paths["/projects/{projectID}/change-sets/preview"] == nil {
		t.Fatal("preview route not discoverable")
	}
	schemas := spec["components"].(domain.Row)["schemas"].(domain.Row)
	schema := schemas["ChangeSetRequestV1"].(domain.Row)
	properties := schema["properties"].(domain.Row)
	if properties["kind"].(domain.Row)["const"] != domain.ChangeSetUsageReplaceV1 || schema["additionalProperties"] != false {
		t.Fatal("adapter union is not closed")
	}
}
