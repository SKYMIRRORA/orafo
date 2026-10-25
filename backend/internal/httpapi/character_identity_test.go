package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func TestCharacterIdentityHTTPReviewedVersionsTwoProjectsAndOriginalRecovery(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var raw bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 32, 40))
	img.Set(0, 0, color.RGBA{R: 150, A: 255})
	if e := png.Encode(&raw, img); e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "canonical-person.png", raw.String())
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	var entity, take string
	for _, v := range snap.Takes {
		if domain.String(v, "assetId") == a.ID {
			entity, take = domain.String(v, "entityId"), domain.String(v, "id")
		}
	}
	in := domain.CharacterIdentitySave{RequestID: domain.ID(), IdentityID: domain.ID(), Name: "长期人物", SourceProjectID: f.project.ID, SourceBranchID: f.project.BranchID, SourceEntityID: entity, SourceTakeID: take, ReviewConfirmed: true, ReviewNote: "人工核对脸和发型，服装随作品变化", Invariants: domain.CharacterIdentityInvariants{Face: "方圆脸", Hair: "齐肩黑发", Body: "中等身高", Marks: "无"}}
	save := request(f.api, "POST", "/api/v1/character-identities", in, f.cookie, f.csrf)
	asRow(t, save, 200)
	if save.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private response cached")
	}
	var persona domain.CharacterIdentity
	if e = json.Unmarshal(save.Body.Bytes(), &persona); e != nil {
		t.Fatal(e)
	}
	if persona.Revision != 1 || len(persona.Versions) != 1 {
		t.Fatal(persona)
	}
	originalVersion := persona.LatestVersionID
	originalRequest := in.RequestID
	t.Run("no-unreviewed-or-csrf-write", func(t *testing.T) {
		bad := in
		bad.RequestID, bad.IdentityID, bad.ReviewConfirmed = domain.ID(), domain.ID(), false
		if got := request(f.api, "POST", "/api/v1/character-identities", bad, f.cookie, f.csrf); got.Code < 400 {
			t.Fatal("unreviewed baseline accepted", got.Body.String())
		}
		bad.ReviewConfirmed = true
		if got := request(f.api, "POST", "/api/v1/character-identities", bad, f.cookie, ""); got.Code != 403 {
			t.Fatal("write without CSRF", got.Code, got.Body.String())
		}
		var count int
		if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM character_identities WHERE id=$1`, bad.IdentityID).Scan(&count); e != nil || count != 0 {
			t.Fatal("rejected write created identity", count, e)
		}
	})
	for _, method := range []string{"POST", "GET"} {
		path := "/api/v1/character-identities"
		var body any = in
		if method == "GET" {
			path += "/saves/" + in.RequestID
			body = nil
		}
		got := asRow(t, request(f.api, method, path, body, f.cookie, f.csrf), 200)
		if got["latestVersionId"] != originalVersion {
			t.Fatal("lost original save", got)
		}
	}
	var bindings []domain.CharacterIdentityBinding
	for _, profile := range []string{"ugc-video", "ai-influencer"} {
		var usedBefore, usedAfter int64
		if e := f.store.Pool.QueryRow(ctx, `SELECT COALESCE(sum(size),0) FROM assets WHERE workspace_id=$1`, f.actor.WorkspaceID).Scan(&usedBefore); e != nil {
			t.Fatal(e)
		}
		target, e := f.store.PrepareCreativeTool(ctx, f.actor, domain.CreativeToolRequest{OperationID: domain.ID(), Profile: profile, Prompt: "在花店介绍花束", Subject: "长期人物", Product: "花束", SellingPoints: "新鲜", CallToAction: "查看花束", Ratio: "9:16"})
		if e != nil {
			t.Fatal(e)
		}
		req := domain.CharacterIdentityBind{RequestID: domain.ID(), VersionID: originalVersion, ProjectID: target.ProjectID, BranchID: target.BranchID, TargetEntityID: domain.CreativeToolDerivedID(target.OperationID, "character")}
		response := request(f.api, "POST", "/api/v1/character-identities/"+persona.ID+"/bindings", req, f.cookie, f.csrf)
		asRow(t, response, 200)
		var b domain.CharacterIdentityBinding
		if e = json.Unmarshal(response.Body.Bytes(), &b); e != nil {
			t.Fatal(e)
		}
		if b.VersionID != originalVersion || b.ReferenceAssetID == a.ID || b.Version.Source.AssetID != a.ID || b.RegisteredBytes != a.Size || b.ReuseRequestID == "" {
			t.Fatal("not actual quota-accounted original reuse", b)
		}
		if e := f.store.Pool.QueryRow(ctx, `SELECT COALESCE(sum(size),0) FROM assets WHERE workspace_id=$1`, f.actor.WorkspaceID).Scan(&usedAfter); e != nil || usedAfter-usedBefore != a.Size {
			t.Fatal("reuse did not register complete bytes for workspace quota", usedBefore, usedAfter, a.Size, e)
		}
		local, e := f.store.Asset(ctx, f.actor, b.ReferenceAssetID)
		if e != nil || domain.String(local, "sha256") != b.Version.Source.SHA256 {
			t.Fatal(local, e)
		}
		for _, path := range []string{"/api/v1/character-identities/bindings/" + req.RequestID, "/api/v1/projects/" + req.ProjectID + "/character-identities/" + req.TargetEntityID + "?branchId=" + req.BranchID} {
			read := asRow(t, request(f.api, "GET", path, nil, f.cookie, ""), 200)
			if read["id"] != req.RequestID || read["versionId"] != originalVersion {
				t.Fatal(read)
			}
		}
		replay := asRow(t, request(f.api, "POST", "/api/v1/character-identities/"+persona.ID+"/bindings", req, f.cookie, f.csrf), 200)
		if replay["referenceAssetId"] != b.ReferenceAssetID {
			t.Fatal("reimported original", replay)
		}
		var replayUsed int64
		if e := f.store.Pool.QueryRow(ctx, `SELECT COALESCE(sum(size),0) FROM assets WHERE workspace_id=$1`, f.actor.WorkspaceID).Scan(&replayUsed); e != nil || replayUsed != usedAfter {
			t.Fatal("same bind repeated quota accounting", replayUsed, usedAfter, e)
		}
		project, e := f.store.SnapshotBranch(ctx, f.actor, req.ProjectID, req.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		for _, v := range project.Takes {
			if domain.String(v, "id") == b.ReferenceTakeID && v["selected"] == true {
				t.Fatal("binding auto adopted reference")
			}
		}
		bindings = append(bindings, b)
	}
	t.Run("stale-bind-fails-before-original-reuse", func(t *testing.T) {
		b := bindings[0]
		var before, after int
		if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM asset_reuse_receipts`).Scan(&before); e != nil {
			t.Fatal(e)
		}
		bad := domain.CharacterIdentityBind{RequestID: domain.ID(), VersionID: originalVersion, ProjectID: b.ProjectID, BranchID: b.BranchID, TargetEntityID: b.TargetEntityID}
		response := request(f.api, "POST", "/api/v1/character-identities/"+persona.ID+"/bindings", bad, f.cookie, f.csrf)
		row := asRow(t, response, 409)
		proof := domain.DecodeRow(domain.DecodeRow(row["details"])["characterIdentity"])
		if proof["state"] != "not_submitted" || proof["requestId"] != bad.RequestID {
			t.Fatal("no definitive pre-reuse rejection proof", row)
		}
		if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM asset_reuse_receipts`).Scan(&after); e != nil || after != before {
			t.Fatal("rejected bind imported a duplicate", before, after, e)
		}
	})
	in.RequestID, in.ExpectedRevision = domain.ID(), 1
	in.Invariants.Hair = "同一人物的明确新版短发"
	in.ReviewNote = "人工确认新造型为第二版基准"
	updated := request(f.api, "POST", "/api/v1/character-identities", in, f.cookie, f.csrf)
	asRow(t, updated, 200)
	var next domain.CharacterIdentity
	if e = json.Unmarshal(updated.Body.Bytes(), &next); e != nil {
		t.Fatal(e)
	}
	if next.Revision != 2 || next.LatestVersionID == originalVersion || len(next.Versions) != 2 {
		t.Fatal(next)
	}
	for _, b := range bindings {
		got, e := f.store.CharacterIdentityBinding(ctx, f.actor, b.ProjectID, b.BranchID, b.TargetEntityID)
		if e != nil || got.VersionID != originalVersion || !reflect.DeepEqual(got.Version, b.Version) {
			t.Fatal("new baseline drifted old work", got, e)
		}
	}
	// Old immutable receipt is a snapshot of the original save, not today's latest.
	oldSave := asRow(t, request(f.api, "GET", "/api/v1/character-identities/saves/"+originalRequest, nil, f.cookie, ""), 200)
	if oldSave["latestVersionId"] != originalVersion || oldSave["revision"] != float64(1) {
		t.Fatal("old save receipt followed latest", oldSave)
	}
	t.Run("stale-version-and-id-reuse-cannot-overwrite", func(t *testing.T) {
		stale := in
		stale.RequestID, stale.ExpectedRevision = domain.ID(), 0
		if got := request(f.api, "POST", "/api/v1/character-identities", stale, f.cookie, f.csrf); got.Code != 409 {
			t.Fatal("stale revision accepted", got.Code, got.Body.String())
		}
		stale.RequestID, stale.ExpectedRevision, stale.Name = originalRequest, 0, "改变原保存内容"
		if got := request(f.api, "POST", "/api/v1/character-identities", stale, f.cookie, f.csrf); got.Code != 409 {
			t.Fatal("same request changed content", got.Code, got.Body.String())
		}
		var versionCount int
		if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM character_identity_versions WHERE identity_id=$1`, persona.ID).Scan(&versionCount); e != nil || versionCount != 2 {
			t.Fatal("conflict wrote a version", versionCount, e)
		}
	})
	t.Run("fresh-viewer-authority-rejects-save", func(t *testing.T) {
		if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
			t.Fatal(e)
		}
		defer f.store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID)
		viewer := in
		viewer.RequestID, viewer.ExpectedRevision = domain.ID(), 2
		if got := request(f.api, "POST", "/api/v1/character-identities", viewer, f.cookie, f.csrf); got.Code != 403 {
			t.Fatal("viewer saved baseline", got.Code, got.Body.String())
		}
	})
	var runs, usage int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM provider_usage)`).Scan(&runs, &usage); e != nil || runs != 0 || usage != 0 {
		t.Fatal("library called model", runs, usage, e)
	}
}

func TestCharacterIdentityOpenAPIImmutableVersionAndOriginalRecoveryContract(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	for path, methods := range map[string][]string{
		"/character-identities":                                 {"get", "post"},
		"/character-identities/{identityID}":                    {"get"},
		"/character-identities/saves/{requestID}":               {"get"},
		"/character-identities/{identityID}/bindings":           {"post"},
		"/character-identities/bindings/{requestID}":            {"get"},
		"/projects/{projectID}/character-identities/{entityID}": {"get"},
	} {
		entry, ok := paths[path].(domain.Row)
		if !ok {
			t.Fatal("missing person route", path)
		}
		for _, method := range methods {
			if entry[method] == nil {
				t.Fatal("missing person operation", path, method)
			}
		}
	}
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	for name, fields := range map[string][]string{
		"CharacterIdentitySave":    {"requestId", "expectedRevision", "sourceProjectId", "sourceBranchId", "sourceEntityId", "sourceTakeId", "reviewConfirmed", "reviewNote", "invariants"},
		"CharacterIdentityVersion": {"id", "identityId", "number", "source", "invariants"},
		"CharacterIdentityBinding": {"id", "versionId", "version", "referenceAssetId", "referenceTakeId", "registeredBytes", "generationPrefix"},
	} {
		schema, ok := schemas[name].(domain.Row)
		if !ok || schema["additionalProperties"] != false {
			t.Fatal("missing strict person schema", name)
		}
		props := schema["properties"].(domain.Row)
		for _, field := range fields {
			if props[field] == nil {
				t.Fatal("missing frozen person field", name, field)
			}
		}
	}
}
