package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestAssetReuseHTTPBytesReceiptAndAuth(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "原件复用验收", "password": "test-reuse-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	source := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "原工程", "kind": "blank"}, cookie, csrf), 201)
	target := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "复用工程", "kind": "blank"}, cookie, csrf), 201)
	var original bytes.Buffer
	if e := png.Encode(&original, image.NewNRGBA(image.Rect(0, 0, 4, 3))); e != nil {
		t.Fatal(e)
	}
	asset, _, e := api.Assets.Register(ctx, p, domain.String(source, "id"), "", "实际原件.png", "image/png", bytes.NewReader(original.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	in := data.AssetReuseInput{RequestID: domain.ID(), TargetProjectID: domain.String(target, "id"), TargetBranchID: domain.String(target, "branchId")}
	base := "/api/v1/assets/" + asset.ID + "/reuse"
	asRow(t, request(api, "POST", base, in, nil, ""), 401)
	asRow(t, request(api, "POST", base, in, cookie, ""), 403)
	asRow(t, request(api, "POST", base, domain.Row{"requestId": in.RequestID, "targetProjectId": in.TargetProjectID, "targetBranchId": in.TargetBranchID, "storageKey": "caller-key"}, cookie, csrf), 400)
	first := asRow(t, request(api, "POST", base, in, cookie, csrf), 200)
	if first["state"] != "applied" || first["sourceAssetId"] != asset.ID || int(domain.Number(first, "registeredBytes")) != original.Len() {
		t.Fatal("reuse receipt", first)
	}
	again := asRow(t, request(api, "POST", base, in, cookie, csrf), 200)
	if again["assetId"] != first["assetId"] {
		t.Fatal("replay copied twice")
	}
	receipt := asRow(t, request(api, "GET", "/api/v1/asset-reuses/"+in.RequestID, nil, cookie, ""), 200)
	if receipt["assetId"] != first["assetId"] {
		t.Fatal(receipt)
	}
	asRow(t, request(api, "GET", "/api/v1/asset-reuses/"+in.RequestID, nil, nil, ""), 401)
	snapshot, e := store.Snapshot(ctx, p, in.TargetProjectID)
	if e != nil || len(snapshot.Assets) != 1 || len(snapshot.Takes) != 1 || snapshot.Takes[0]["selected"] == true {
		t.Fatal("target auto-adopted or duplicate", snapshot, e)
	}
	file := request(api, "GET", "/api/v1/assets/"+domain.String(first, "assetId")+"/file", nil, cookie, "")
	if file.Code != 200 || !bytes.Equal(file.Body.Bytes(), original.Bytes()) {
		t.Fatal("actual source bytes changed", file.Code)
	}
	// A new request must verify actual bytes; a missing/corrupt source cannot become a usable-looking copy.
	path, e := api.Assets.Resolve(ctx, p, asset.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("corrupt fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	in.RequestID = domain.ID()
	asRow(t, request(api, "POST", base, in, cookie, csrf), 409)
	snapshot, e = store.Snapshot(ctx, p, in.TargetProjectID)
	if e != nil || len(snapshot.Assets) != 1 {
		t.Fatal("corrupt original still copied", e)
	}
	// Existing receipts recover even when the original file becomes unavailable later.
	asRow(t, request(api, "GET", "/api/v1/asset-reuses/"+domain.String(first, "requestId"), nil, cookie, ""), 200)
	if _, ok := OpenAPI()["paths"].(domain.Row)["/assets/{assetID}/reuse"]; !ok {
		t.Fatal("reuse OpenAPI missing")
	}
}
