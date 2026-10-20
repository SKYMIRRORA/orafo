package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
)

func comicHTTPWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_FILM_HTTP_WIRE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	if e := os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
}
func comicHTTPCommand(f assetSearchHTTPFixture, edits []domain.ComicEditV1) domain.Command {
	ids := []string{}
	revs := map[string]int64{}
	for _, e := range edits {
		ids = append(ids, e.EntityID)
		revs[e.EntityID] = 0
	}
	b, _ := json.Marshal(domain.ComicPayloadV1{Request: domain.ComicRequestV1{SchemaVersion: 1, Edits: edits, Reason: "一页六格明确创建 <>&\n人物锚与可编辑正文"}})
	return domain.Command{CommandID: domain.ID(), Type: domain.ComicCommand, SchemaVersion: 1, ProjectID: f.project.ID, WorkspaceID: f.actor.WorkspaceID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: ids}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
}
func comicHTTPPlan(t *testing.T, f assetSearchHTTPFixture, c domain.Command) domain.ComicPlanV1 {
	t.Helper()
	w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/comic/command-preview", c, f.cookie, f.csrf)
	asRow(t, w, 200)
	var out domain.ComicPlanV1
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func TestComicHTTPRealPNGSixPanelZIPImportAndEdit(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	character := domain.ID()
	c := comicHTTPCommand(f, nil)
	c.Type = "entity.create"
	c.Payload, _ = json.Marshal(domain.Row{"id": character, "type": "character", "title": "真实绑定人物"})
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 200)
	// Real local PNG pixels, not an image URL or metadata-only fixture.
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 7), uint8(y * 9), 90, 255})
		}
	}
	var original bytes.Buffer
	if e := png.Encode(&original, img); e != nil {
		t.Fatal(e)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, _ := form.CreateFormFile("file", "comic-source.png")
	file.Write(original.Bytes())
	form.WriteField("branchId", f.project.BranchID)
	form.WriteField("entityId", character)
	form.Close()
	q := httptest.NewRequest("POST", "/api/v1/projects/"+f.project.ID+"/assets", &body)
	q.AddCookie(f.cookie)
	q.Header.Set("X-CSRF-Token", f.csrf)
	q.Header.Set("Idempotency-Key", domain.ID())
	q.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, q)
	row := asRow(t, w, 201)
	asset := domain.DecodeRow(row["asset"])
	take := domain.DecodeRow(row["take"])
	pin := domain.ComicImagePinV1{AssetID: domain.String(asset, "id"), TakeID: domain.String(take, "id"), SHA256: domain.String(asset, "sha256"), Width: 32, Height: 24}
	book, page := domain.ID(), domain.ID()
	edits := []domain.ComicEditV1{}
	placements := []domain.ComicLayerV1{}
	order := []string{}
	panels := []string{}
	textID := ""
	for i := 0; i < 6; i++ {
		id, il, tl, anchor := domain.ID(), domain.ID(), domain.ID(), domain.ID()
		if i == 0 {
			textID = tl
		}
		panels = append(panels, id)
		props := domain.ComicPropertiesV1{Width: 400, Height: 300, Background: "#ffffff", Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "panel", Panel: &domain.ComicPanelV1{VisualAction: "人物沿河行走", Anchors: []domain.ComicAnchorV1{{ID: anchor, SpeakerEntityID: character, SpeakerRevision: 1, ImageLayerID: il, Source: pin, SourcePixel: domain.ComicPointV1{X: 16, Y: 12}}}}, PartRevisions: map[string]int64{}}, Elements: []domain.ComicLayerV1{{ID: il, Type: "image", Width: 400, Height: 300, Opacity: 1, AssetID: pin.AssetID, ImageSource: &pin}, {ID: tl, Type: "text", X: 20, Y: 20, Width: 200, Height: 60, Opacity: 1, Text: "可编辑对白", FontFamily: "sans-serif", FontSize: 20, FontWeight: 400, LineHeight: 1.2, Color: "#000000", ComicRole: "dialogue"}, {ID: domain.ID(), Type: "balloon", X: 10, Y: 10, Width: 230, Height: 90, Opacity: 1, Balloon: &domain.ComicBalloonV1{Shape: "ellipse", Fill: "#ffffff", Stroke: "#000000", StrokeWidth: 2, TextLayerIDs: []string{tl}, Tail: &domain.ComicTailV1{Kind: "line", Points: []domain.ComicPointV1{{X: 110, Y: 80}, {X: 200, Y: 150}}, AnchorID: anchor}}}}}
		edits = append(edits, domain.ComicEditV1{EntityID: id, Create: &domain.ComicCreateV1{Type: "panel", Title: "叙事格", BoardItemID: domain.ID()}, Properties: props})
		placement := domain.ID()
		order = append(order, placement)
		placements = append(placements, domain.ComicLayerV1{ID: placement, Type: "panel", X: float64(i % 2 * 400), Y: float64(i / 2 * 300), Width: 400, Height: 300, Opacity: 1, Placement: &domain.ComicPlacementV1{SourceEntityID: id, Fit: "contain", ClipToFrame: true, BorderColor: "#000000", BorderWidth: 1}})
	}
	edits = append(edits, domain.ComicEditV1{EntityID: page, Create: &domain.ComicCreateV1{Type: "design", Title: "第一页", BoardItemID: domain.ID()}, Properties: domain.ComicPropertiesV1{Width: 800, Height: 900, Background: "#ffffff", Elements: placements, Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "page", Page: &domain.ComicPageV1{BookEntityID: book, ReadingOrder: order}, PartRevisions: map[string]int64{}}}}, domain.ComicEditV1{EntityID: book, Create: &domain.ComicCreateV1{Type: "sequence", Title: "漫画作品", BoardItemID: domain.ID()}, Properties: domain.ComicPropertiesV1{Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "book", Book: &domain.ComicBookV1{Format: "page", PageOrder: []string{page}, ReadingDirection: "ltr", MinimumFontPx: 15}, PartRevisions: map[string]int64{}}}})
	plan := comicHTTPPlan(t, f, comicHTTPCommand(f, edits))
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", plan.Command, f.cookie, f.csrf), 200)
	comicHTTPWire(t, "comic-six-panel-plan", plan)
	archive := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/export?format=zip&branchId="+f.project.BranchID, nil, f.cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Code, archive.Body.String())
	}
	zr, e := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	foundPNG := false
	for _, entry := range zr.File {
		r, _ := entry.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		if bytes.Equal(b, original.Bytes()) {
			foundPNG = true
		}
	}
	if !foundPNG {
		t.Fatal("ZIP lacks exact original PNG")
	}
	body.Reset()
	form = multipart.NewWriter(&body)
	file, _ = form.CreateFormFile("file", "comic.orafo.zip")
	file.Write(archive.Body.Bytes())
	form.WriteField("name", "重开真实六格图文")
	form.Close()
	q = httptest.NewRequest("POST", "/api/v1/projects/import", &body)
	q.AddCookie(f.cookie)
	q.Header.Set("X-CSRF-Token", f.csrf)
	q.Header.Set("Idempotency-Key", domain.ID())
	q.Header.Set("Content-Type", form.FormDataContentType())
	w = httptest.NewRecorder()
	f.api.ServeHTTP(w, q)
	asRow(t, w, 201)
	var imported data.ImportResult
	if e = json.Unmarshal(w.Body.Bytes(), &imported); e != nil {
		t.Fatal(e)
	}
	snap, e := f.store.SnapshotBranch(ctx, f.actor, imported.Project.ID, imported.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if e = domain.ValidateComicGraph(snap.Entities, snap.Assets, snap.Takes); e != nil {
		t.Fatal(e)
	}
	var before domain.Row
	var props domain.ComicPropertiesV1
	for _, ent := range snap.Entities {
		if domain.String(ent, "id") == imported.IDMap[panels[0]] {
			before = ent
			props, _, _ = domain.ComicPropertiesFrom(ent["properties"])
		}
	}
	if props.Comic.Panel.Anchors[0].SpeakerEntityID != imported.IDMap[character] || props.Comic.Panel.Anchors[0].Source.AssetID != imported.IDMap[pin.AssetID] || props.Elements[1].ID != textID || props.Elements[2].Balloon.Tail.AnchorID != props.Comic.Panel.Anchors[0].ID {
		t.Fatal("source/local remap lost")
	}
	props.Elements[1].Text = "重新打开后的一句"
	fresh := f
	fresh.project = imported.Project
	edit := comicHTTPCommand(fresh, []domain.ComicEditV1{{EntityID: domain.String(before, "id"), Properties: props}})
	edit.ExpectedRevisions[domain.String(before, "id")] = 1
	ep := comicHTTPPlan(t, fresh, edit)
	client, token, secret := domain.ID(), data.Hash(domain.ID()), data.Hash(domain.ID())
	_, e = f.store.HeartbeatPresence(ctx, f.actor, imported.Project.ID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: imported.Project.BranchID, Sequence: 1, State: domain.PresenceState{Surface: "design", Activity: "editing", Selection: []string{domain.String(before, "id")}}})
	if e != nil {
		t.Fatal(e)
	}
	lr, e := f.store.ApplyLeaseAction(ctx, f.actor, imported.Project.ID, "document", domain.String(before, "id"), domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: token})
	if e != nil || lr.Proof == nil {
		t.Fatal(e)
	}
	ep.Command.EditLeases = []domain.EditLeaseProof{*lr.Proof}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+imported.Project.ID+"/commands", ep.Command, f.cookie, f.csrf), 200)
	refreshed, e := f.store.SnapshotBranch(ctx, f.actor, imported.Project.ID, imported.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, ent := range snap.Entities {
		if ent["id"] == before["id"] {
			continue
		}
		for _, next := range refreshed.Entities {
			if ent["id"] == next["id"] && !reflect.DeepEqual(ent, next) {
				t.Fatal("unrelated source changed")
			}
		}
	}
	assetBytes := request(f.api, "GET", "/api/v1/assets/"+imported.IDMap[pin.AssetID]+"/file", nil, f.cookie, "")
	if assetBytes.Code != 200 || !bytes.Equal(assetBytes.Body.Bytes(), original.Bytes()) {
		t.Fatal("original PNG changed")
	}
	sum := sha256.Sum256(assetBytes.Body.Bytes())
	if hex.EncodeToString(sum[:]) != pin.SHA256 {
		t.Fatal("SHA")
	}
	again := request(f.api, "GET", "/api/v1/projects/"+imported.Project.ID+"/export?format=zip&branchId="+imported.Project.BranchID, nil, f.cookie, "")
	if again.Code != 200 {
		t.Fatal(again.Code, again.Body.String())
	}
	comicHTTPWire(t, "comic-imported-edited", refreshed)
	if dir := os.Getenv("ORAFO_FILM_HTTP_WIRE_DIR"); dir != "" {
		os.WriteFile(filepath.Join(dir, "original-comic.orafo.zip"), archive.Body.Bytes(), 0644)
		os.WriteFile(filepath.Join(dir, "edited-comic.orafo.zip"), again.Body.Bytes(), 0644)
	}
}
func TestComicHTTPAcceptedReplyLostOnlyOriginalGET(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	id := domain.ID()
	props := domain.ComicPropertiesV1{Width: 400, Height: 300, Background: "#ffffff", Elements: []domain.ComicLayerV1{}, Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "panel", Panel: &domain.ComicPanelV1{VisualAction: "原句 <>&\n保留", Anchors: []domain.ComicAnchorV1{}}, PartRevisions: map[string]int64{}}}
	plan := comicHTTPPlan(t, f, comicHTTPCommand(f, []domain.ComicEditV1{{EntityID: id, Create: &domain.ComicCreateV1{Type: "panel", Title: "丢答保留", BoardItemID: domain.ID()}, Properties: props}}))
	prefix := "/api/v1/projects/" + f.project.ID
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == prefix+"/commands" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("inner %d %s", rr.Code, rr.Body.String())
			}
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
	raw, _ := json.Marshal(plan.Command)
	q, _ := http.NewRequest("POST", server.URL+prefix+"/commands", bytes.NewReader(raw))
	q.AddCookie(f.cookie)
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-CSRF-Token", f.csrf)
	if r, e := server.Client().Do(q); e == nil {
		r.Body.Close()
		t.Fatal("did not lose reply")
	}
	q, _ = http.NewRequest("GET", server.URL+prefix+"/commands/"+plan.Command.CommandID+"/receipt?branchId="+f.project.BranchID, nil)
	q.AddCookie(f.cookie)
	resp, e := server.Client().Do(q)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	var receipt domain.CommandReceiptV1
	if e = json.NewDecoder(resp.Body).Decode(&receipt); e != nil || resp.StatusCode != 200 || receipt.State != "accepted" || receipt.Request == nil || receipt.Request.CommandID != plan.Command.CommandID || posts.Load() != 1 {
		t.Fatal(resp.StatusCode, receipt, e, posts.Load())
	}
	if data.Hash(receipt.CanonicalRequest) != receipt.RequestHash {
		t.Fatal("canonical hash")
	}
	comicHTTPWire(t, "comic-lost-response-receipt", receipt)
	comicHTTPWire(t, "comic-lost-response-matching-plan", plan)
}
