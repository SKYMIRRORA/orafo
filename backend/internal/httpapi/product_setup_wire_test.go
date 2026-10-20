package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/uploads"
)

// Exercises original public commands and upload
// endpoints with per-test PostgreSQL schema and real synthetic PNG bytes.
func TestProductSetupActualOriginalCommandAndUploadWire(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	dir := os.Getenv("ORAFO_PRODUCT_SETUP_WIRE")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	save := func(name string, raw []byte) {
		t.Helper()
		if !json.Valid(raw) {
			t.Fatal("invalid actual JSON")
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	marshal := func(name string, v any) {
		t.Helper()
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		save(name, b)
	}
	prefix := "/api/v1/projects/" + f.project.ID
	before := request(f.api, "GET", prefix+"?branchId="+f.project.BranchID, nil, f.cookie, "")
	if before.Code != 200 {
		t.Fatal(before.Code, before.Body.String())
	}
	save("snapshot-before", before.Body.Bytes())
	entity := domain.ID()
	c := textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "product", "title": "合成杯子 😀", "content": "明确合成HTTP来源；原文字 <>& 保留", "properties": domain.Row{}, "x": 80, "y": 80}, []string{entity}, map[string]int64{})
	prepared := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	if _, ok := prepared["editLeases"]; ok {
		t.Fatal("new entity unexpectedly requires edit capability")
	}
	marshal("command", c)
	nf := request(f.api, "GET", prefix+"/products/"+entity+"/create-commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, f.cookie, "")
	if nf.Code != 200 {
		t.Fatal(nf.Code, nf.Body.String())
	}
	save("command-not-found", nf.Body.Bytes())
	created := request(f.api, "POST", prefix+"/commands", prepared, f.cookie, f.csrf)
	if created.Code != 200 {
		t.Fatal(created.Code, created.Body.String())
	}
	save("command-result", created.Body.Bytes())
	receipt := request(f.api, "GET", prefix+"/products/"+entity+"/create-commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, f.cookie, "")
	if receipt.Code != 200 {
		t.Fatal(receipt.Code, receipt.Body.String())
	}
	save("command-receipt", receipt.Body.Bytes())
	marshal("scope", domain.Row{"workspaceId": f.actor.WorkspaceID, "actorId": f.actor.UserID, "projectId": f.project.ID, "branchId": f.project.BranchID})
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{50, 110, 90, 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	u := uploads.Input{ID: domain.ID(), ProjectID: f.project.ID, BranchID: f.project.BranchID, EntityID: entity, Name: "合成原件.png", Kind: "image", MIME: "image/png", Size: int64(raw.Len()), SHA256: uploadSum(raw.Bytes())}
	marshal("upload-input", u)
	start := request(f.api, "POST", "/api/v1/uploads", u, f.cookie, f.csrf)
	uploadResponse(t, start)
	save("upload-start", start.Body.Bytes())
	part := putPart(f.api, u, 0, raw.Bytes(), f.cookie, f.csrf)
	uploadResponse(t, part)
	save("upload-part", part.Body.Bytes())
	complete := request(f.api, "POST", "/api/v1/uploads/"+u.ID+"/complete", domain.Row{}, f.cookie, f.csrf)
	v := uploadResponse(t, complete)
	if v.State != "completed" || v.Result == nil || v.Result.Asset.SHA256 != u.SHA256 || v.Result.Take.EntityID != entity || v.Result.Take.Selected {
		t.Fatalf("actual upload result invalid: %s", v.State)
	}
	save("upload-completed", complete.Body.Bytes())
	get := request(f.api, "GET", "/api/v1/uploads/"+u.ID, nil, f.cookie, "")
	uploadResponse(t, get)
	save("upload-get", get.Body.Bytes())
	if !bytes.Equal(complete.Body.Bytes(), get.Body.Bytes()) {
		t.Fatal("upload GET drift")
	}
	for name, url := range map[string]string{"snapshot-after": prefix + "?branchId=" + f.project.BranchID, "entity-details": prefix + "/entity-details/" + entity + "?branchId=" + f.project.BranchID} {
		w := request(f.api, "GET", url, nil, f.cookie, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		save(name, w.Body.Bytes())
	}
	if err := os.WriteFile(filepath.Join(dir, "original.png"), raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}
