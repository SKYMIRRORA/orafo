package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestCharacterMethodSourceHTTPOriginalDetailsBytesAndReadOnlyGuards(t *testing.T) {
	s, store := testAPI(t)
	ctx := context.Background()
	setup := request(s, "POST", "/api/v1/auth/setup", domain.Row{"name": "角色包来源验收", "password": "local-character-test-only"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	project := asRow(t, request(s, "POST", "/api/v1/projects", domain.Row{"name": "实际角色来源", "kind": "blank"}, cookie, csrf), 201)
	projectID, branch := domain.String(project, "id"), domain.String(project, "branchId")
	entity := domain.ID()
	base := "/api/v1/projects/" + projectID
	endpoint := base + "/character-methods/source-preview"
	cmd := func(kind string, payload domain.Row, revs map[string]int64) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: revs, Payload: b}
	}
	asRow(t, request(s, "POST", base+"/commands", cmd("entity.create", domain.Row{"id": entity, "type": "character", "title": "明确虚构角色", "content": "原始描述保持"}, nil), cookie, csrf), 200)
	in := domain.CharacterMethodSourceRequestV1{SchemaVersion: 1, BranchID: branch, EntityID: entity, ExpectedRevision: 1, Description: "短黑发，左眉一处浅色疤。职业未知。", SourceNature: "creative"}
	preview := func(input domain.CharacterMethodSourceRequestV1) domain.CharacterMethodSourcePreviewV1 {
		t.Helper()
		response := request(s, "POST", endpoint, input, cookie, csrf)
		asRow(t, response, 200)
		if response.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("source cached")
		}
		var v domain.CharacterMethodSourcePreviewV1
		if e := json.Unmarshal(response.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	var commandsBefore, commandsAfter int
	if e := store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, projectID).Scan(&commandsBefore); e != nil {
		t.Fatal(e)
	}
	first := preview(in)
	if first.IdentityConfirmed || first.Source.Identity != nil || first.Source.Reference != nil || len(first.ByteChecks) != 0 {
		t.Fatal("optional image or absent identity fabricated")
	}
	if e := store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, projectID).Scan(&commandsAfter); e != nil || commandsBefore != commandsAfter {
		t.Fatal("preview wrote domain state", e)
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 48))
	img.Set(3, 5, color.RGBA{255, 100, 20, 255})
	var raw bytes.Buffer
	if e := png.Encode(&raw, img); e != nil {
		t.Fatal(e)
	}
	asset, take, e := s.Assets.RegisterOperationInBranch(ctx, p, projectID, branch, entity, domain.ID(), "synthetic-character.png", "image/png", bytes.NewReader(raw.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&in.ExpectedRevision); e != nil {
		t.Fatal(e)
	}
	body := domain.DetailBody{SchemaVersion: 1, Name: "身份一版", SourceNature: "creative", SourceNote: "人工虚构设定及明确合成PNG原件", SourceTakeID: take.ID, Fields: map[string]domain.DetailValue{"distinctiveTraits": {Value: "短黑发", Knowledge: "known"}, "bodyDescription": {Knowledge: "unknown"}, "identityDescription": {Knowledge: "unknown"}}}
	docID := domain.ID()
	asRow(t, request(s, "POST", base+"/commands", cmd("entityDetails.save", domain.Row{"id": docID, "entityId": entity, "kind": "identity", "body": body}, nil), cookie, csrf), 200)
	readHead := func() domain.Row {
		t.Helper()
		v := asRow(t, request(s, "GET", base+"/entity-details/"+entity+"?branchId="+branch, nil, cookie, ""), 200)
		for _, v := range v["documents"].([]any) {
			r := domain.DecodeRow(v)
			if domain.String(r, "id") == docID {
				return r
			}
		}
		t.Fatal("missing actual detail doc")
		return nil
	}
	head := readHead()
	in.IdentityVersionID = domain.String(head, "draftVersionId")
	unconfirmed := request(s, "POST", endpoint, in, cookie, csrf)
	if unconfirmed.Code == 200 {
		t.Fatal("saved draft counted as confirmed")
	}
	asRow(t, request(s, "POST", base+"/commands", cmd("entityDetails.confirm", domain.Row{"id": docID, "versionId": in.IdentityVersionID}, map[string]int64{docID: int64(domain.Number(head, "revision"))}), cookie, csrf), 200)
	bindingID := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: entity, TargetEntityID: entity, Name: "固定身份原图", Role: "identity", VersionPolicy: "fixed", TakeID: take.ID, SourceRevision: in.ExpectedRevision, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}, DetailPin: &domain.DetailPin{IdentityVersionID: in.IdentityVersionID, StateVersionIDs: []string{}}}
	asRow(t, request(s, "POST", base+"/commands", cmd("reference.bind", domain.Row{"id": bindingID, "spec": spec}, map[string]int64{entity: in.ExpectedRevision}), cookie, csrf), 200)
	in.Reference = &domain.CharacterMethodReferenceSelectionV1{BindingID: bindingID, ExpectedRevision: 1}
	actual := preview(in)
	if !actual.IdentityConfirmed || actual.Source.Identity.VersionID != in.IdentityVersionID || actual.Source.Reference.Image.TakeID != take.ID || len(actual.ByteChecks) != 1 || actual.ByteChecks[0].SHA256 != asset.SHA256 || actual.ByteChecks[0].Evidence != "original-byte-hash-and-full-image-decode" {
		t.Fatal("actual saved source not preserved", actual)
	}
	if dir := os.Getenv("ORAFO_CHARACTER_WIRE_DIR"); dir != "" {
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		b, _ := json.MarshalIndent(actual, "", "  ")
		if e = os.WriteFile(filepath.Join(dir, "actual-source-preview.json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	changed := in
	changed.ExpectedRevision++
	if request(s, "POST", endpoint, changed, cookie, csrf).Code == 200 {
		t.Fatal("changed character version accepted")
	}
	changed = in
	copied := *in.Reference
	copied.ExpectedRevision++
	changed.Reference = &copied
	if request(s, "POST", endpoint, changed, cookie, csrf).Code == 200 {
		t.Fatal("changed binding accepted")
	}
	file, e := s.Assets.Resolve(ctx, p, asset.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("corrupt synthetic file"), 0600); e != nil {
		t.Fatal(e)
	}
	if request(s, "POST", endpoint, in, cookie, csrf).Code == 200 {
		t.Fatal("missing or altered bytes treated as verified")
	}
	if e = os.WriteFile(file, raw.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	preview(in)
	other := asRow(t, request(s, "POST", "/api/v1/projects", domain.Row{"name": "另一实际隔离项目", "kind": "blank"}, cookie, csrf), 201)
	if request(s, "POST", "/api/v1/projects/"+domain.String(other, "id")+"/character-methods/source-preview", in, cookie, csrf).Code == 200 {
		t.Fatal("foreign project source crossed scope")
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, p.UserID); e != nil {
		t.Fatal(e)
	}
	preview(in)
	if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE user_id=$1`, p.UserID); e != nil {
		t.Fatal(e)
	}
	head = readHead()
	asRow(t, request(s, "POST", base+"/commands", cmd("entityDetails.withdraw", domain.Row{"id": docID, "versionId": in.IdentityVersionID, "reason": "实际测试人工撤回此身份"}, map[string]int64{docID: int64(domain.Number(head, "revision"))}), cookie, csrf), 200)
	if request(s, "POST", endpoint, in, cookie, csrf).Code == 200 {
		t.Fatal("withdrawn identity retained confirmed authority")
	}
	// A reference without a DetailPin does not restore or guess a withdrawn
	// identity. It lets us test revocation while original pixel reads run.
	newBinding := domain.ID()
	spec.DetailPin = nil
	asRow(t, request(s, "POST", base+"/commands", cmd("reference.bind", domain.Row{"id": newBinding, "spec": spec}, map[string]int64{entity: in.ExpectedRevision}), cookie, csrf), 200)
	unconfirmedSource := in
	unconfirmedSource.IdentityVersionID = ""
	unconfirmedSource.Reference = &domain.CharacterMethodReferenceSelectionV1{BindingID: newBinding, ExpectedRevision: 1}
	preview(unconfirmedSource)
	revokedDuringRead := data.WithCharacterMethodImageVerifier(ctx, func(ctx context.Context, actor data.Principal, pin domain.CharacterMethodImagePinV1) error {
		if e := s.Assets.VerifyCharacterMethodImage(ctx, actor, pin); e != nil {
			return e
		}
		_, e := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, p.UserID)
		return e
	})
	if _, e = store.PreviewCharacterMethodSource(revokedDuringRead, p, projectID, unconfirmedSource); e == nil {
		t.Fatal("authority revoked during pixel read escaped final fresh guard")
	}
	response := request(s, "POST", endpoint, in, cookie, csrf)
	if response.Code != http.StatusForbidden && response.Code != http.StatusUnauthorized && response.Code != http.StatusNotFound {
		t.Fatal("revoked actor retained source access", response.Code)
	}
}
