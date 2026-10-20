package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
)

func TestAuxiliaryMasksAreImmutableScopedAndNeverTakeCandidates(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "像素蒙版", "password": "mask-local-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(ss, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(ss["workspace"]), "id"), Role: "owner"}
	project, e := store.CreateProject(ctx, p, "原图编辑", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	original := image.NewRGBA(image.Rect(0, 0, 12, 10))
	original.Set(4, 4, color.RGBA{R: 200, A: 255})
	var bytesOriginal bytes.Buffer
	png.Encode(&bytesOriginal, original)
	source, take, e := api.Assets.RegisterOperation(ctx, p, project.ID, "", "source", "原图.png", "", bytes.NewReader(bytesOriginal.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	mask := image.NewRGBA(image.Rect(0, 0, 12, 10))
	mask.Set(4, 4, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	var maskBytes bytes.Buffer
	png.Encode(&maskBytes, mask)
	upload := func(content []byte, sourceID, op string) *httptest.ResponseRecorder {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		f, _ := m.CreateFormFile("file", "mask.png")
		f.Write(content)
		m.WriteField("purpose", "mask")
		m.WriteField("sourceAssetId", sourceID)
		m.Close()
		r := httptest.NewRequest("POST", "/api/v1/projects/"+project.ID+"/assets", &b)
		r.AddCookie(cookie)
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("Idempotency-Key", op)
		r.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	result := asRow(t, upload(maskBytes.Bytes(), source.ID, "stable-mask"), 201)
	asset := domain.DecodeRow(result["asset"])
	meta := domain.DecodeRow(asset["metadata"])
	if result["take"] != nil || result["entityId"] != nil || meta["purpose"] != "mask" || meta["sourceAssetId"] != source.ID {
		t.Fatal("mask was exposed as ordinary candidate", result)
	}
	retry := asRow(t, upload(maskBytes.Bytes(), source.ID, "stable-mask"), 201)
	if domain.DecodeRow(retry["asset"])["id"] != asset["id"] {
		t.Fatal("mask retry duplicated asset")
	}
	snap, e := store.Snapshot(ctx, p, project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(snap.Assets) != 2 || len(snap.Entities) != 1 || len(snap.BoardItems) != 1 || len(snap.Takes) != 1 {
		t.Fatal("mask created a take or creative object")
	}
	var registrations int
	store.Pool.QueryRow(ctx, "SELECT count(*) FROM commands WHERE type='asset.auxiliary' AND project_id=$1", project.ID).Scan(&registrations)
	if registrations != 1 {
		t.Fatal("mask registration not idempotent command")
	}
	var wrongBytes bytes.Buffer
	png.Encode(&wrongBytes, image.NewRGBA(image.Rect(0, 0, 11, 10)))
	asRow(t, upload(wrongBytes.Bytes(), source.ID, "wrong-size"), 400)
	other, e := store.CreateProject(ctx, p, "其他项目", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	foreign, _, e := api.Assets.RegisterOperation(ctx, p, other.ID, "", "other", "原图.png", "", bytes.NewReader(bytesOriginal.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	asRow(t, upload(maskBytes.Bytes(), foreign.ID, "foreign-mask"), 403)
	provenance := domain.Row{"kind": "image_edit", "sourceAssetId": source.ID, "maskAssetId": asset["id"], "sourceSha256": source.SHA256, "maskSha256": asset["sha256"], "strictPixelProtection": domain.Row{"verified": true, "protectedPixels": 119}, "source": "cannot overwrite system source"}
	generated, candidate, e := api.Assets.RegisterOperationWithProvenance(ctx, p, project.ID, take.EntityID, "image-edit-result", "edited.png", "", bytes.NewReader(bytesOriginal.Bytes()), provenance)
	if e != nil {
		t.Fatal(e)
	}
	if candidate.Selected || candidate.Provenance["kind"] != "image_edit" || candidate.Provenance["source"] != "import_or_provider" || domain.DecodeRow(generated.Metadata["provenance"])["maskAssetId"] != asset["id"] {
		t.Fatal("output provenance or candidate semantics lost")
	}
	archive := request(api, "GET", "/api/v1/projects/"+project.ID+"/export?format=zip", nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Body.String())
	}
	restored := asRow(t, importRequest(api, archive.Body.Bytes(), "带蒙版项目", "mask-roundtrip", cookie, csrf), 201)
	ids := domain.DecodeRow(restored["idMap"])
	newProject := domain.String(domain.DecodeRow(restored["project"]), "id")
	copy, e := store.Snapshot(ctx, p, newProject)
	if e != nil {
		t.Fatal(e)
	}
	maskFound := false
	for _, a := range copy.Assets {
		m := domain.DecodeRow(a["metadata"])
		if m["purpose"] == "mask" {
			maskFound = true
			if m["sourceAssetId"] != ids[source.ID] {
				t.Fatal("mask source was not remapped")
			}
		}
	}
	if !maskFound || len(copy.Takes) != 2 {
		t.Fatal("project archive lost auxiliary purpose or created mask take")
	}
}
