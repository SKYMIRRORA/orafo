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

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestCreativeToolsHTTPPrepareEightProfilesRecoveryAndSource(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var pngBytes bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 120, A: 255})
	if e := png.Encode(&pngBytes, img); e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "creative-source.png", pngBytes.String())
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	source := ""
	for _, take := range snap.Takes {
		if domain.String(take, "assetId") == a.ID {
			source = domain.String(take, "entityId")
		}
	}
	if source == "" {
		t.Fatal("upload didn't create a source Take", snap.Takes)
	}
	for _, profile := range []string{"ai-animation", "script-to-animation", "image-to-anime", "chibi-maker", "ugc-video", "ai-ads", "ai-film-maker", "ai-influencer"} {
		t.Run(profile, func(t *testing.T) {
			in := domain.CreativeToolRequest{OperationID: domain.ID(), Profile: profile, Prompt: "制作雨天邮局", Script: "  .INT. 邮局\r\n\r\n原稿逐字保留\r\n", Subject: "绿色围巾邮差", Product: "白色陶瓷杯", Audience: "日常喝茶的人", SellingPoints: "杯口圆润", CallToAction: "看看杯型", Ratio: "9:16"}
			if profile == "image-to-anime" {
				in.ReferenceAssetID, in.SourceProjectID, in.SourceBranchID, in.SourceEntityID = a.ID, f.project.ID, f.project.BranchID, source
			}
			w := request(f.api, "POST", "/api/v1/creative-tools/projects", in, f.cookie, f.csrf)
			out := asRow(t, w, 200)
			if out["state"] != "prepared" || out["profile"] != profile || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(out)
			}
			var receipt data.CreativeToolReceipt
			if e = json.Unmarshal(w.Body.Bytes(), &receipt); e != nil {
				t.Fatal(e)
			}
			p, e := f.store.SnapshotBranch(ctx, f.actor, receipt.ProjectID, receipt.BranchID)
			if e != nil {
				t.Fatal(e)
			}
			if domain.CreativeToolImage(profile) {
				if !domain.ValidID(receipt.TargetEntityID) || receipt.ScriptDocumentID != "" {
					t.Fatal(receipt)
				}
			} else {
				if p.Project.Kind != "narrative" || len(p.Scripts) != 1 || len(p.Clips) != 6 || len(p.Entities) < 10 {
					t.Fatal("missing original project objects", len(p.Scripts), len(p.Clips), len(p.Entities))
				}
				document := domain.DecodeRow(p.Scripts[0]["document"])
				raw, _ := json.Marshal(document)
				var doc domain.ScriptDocument
				if e = json.Unmarshal(raw, &doc); e != nil || len(doc.Blocks) != 1 || doc.Blocks[0].Text != in.Script {
					t.Fatal("source changed", string(raw), e)
				}
				for _, clip := range p.Clips {
					if clip["kind"] != "placeholder" || clip["takeId"] != nil {
						t.Fatal("claimed media", clip)
					}
				}
			}
			before := creativeHTTPCounts(t, f.store)
			read := asRow(t, request(f.api, "GET", "/api/v1/creative-tools/projects/"+in.OperationID, nil, f.cookie, ""), 200)
			if !reflect.DeepEqual(out, read) || creativeHTTPCounts(t, f.store) != before {
				t.Fatal("GET changed original receipt or data")
			}
			replay := asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", in, f.cookie, f.csrf), 200)
			if !reflect.DeepEqual(out, replay) || creativeHTTPCounts(t, f.store) != before {
				t.Fatal("replay changed original data")
			}
			in.Prompt += "篡改"
			conflict := asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", in, f.cookie, f.csrf), 409)
			if conflict["code"] != "idempotency_conflict" || creativeHTTPCounts(t, f.store) != before {
				t.Fatal("changed operation accepted", conflict)
			}
		})
	}
	bad := domain.CreativeToolRequest{OperationID: domain.ID(), Profile: "image-to-anime", ReferenceAssetID: a.ID, SourceProjectID: f.project.ID, SourceBranchID: f.project.BranchID, SourceEntityID: domain.ID()}
	before := creativeHTTPCounts(t, f.store)
	asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", bad, f.cookie, f.csrf), 403)
	if creativeHTTPCounts(t, f.store) != before {
		t.Fatal("bad source wrote data")
	}
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO asset_trash(asset_id,workspace_id,trashed,revision,updated_by) VALUES($1,$2,true,1,$3)`, a.ID, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	trashed := bad
	trashed.SourceEntityID = source
	trashed.OperationID = domain.ID()
	asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", trashed, f.cookie, f.csrf), 403)
	if creativeHTTPCounts(t, f.store) != before {
		t.Fatal("trashed source wrote data")
	}
	bad.Profile = "chibi-maker"
	bad.Subject = "邮差"
	asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", bad, f.cookie, f.csrf), 400)
	valid := domain.CreativeToolRequest{OperationID: domain.ID(), Profile: "chibi-maker", Subject: "邮差"}
	asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", valid, f.cookie, ""), 403)
	asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", valid, nil, ""), 401)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(f.api, "POST", "/api/v1/creative-tools/projects", valid, f.cookie, f.csrf), 403)
	if creativeHTTPCounts(t, f.store) != before {
		t.Fatal("permission rejection wrote data")
	}
	var runs, attempts int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&runs, &attempts); e != nil || runs != 0 || attempts != 0 {
		t.Fatal("preparation dispatched model", runs, attempts, e)
	}
}

func creativeHTTPCounts(t *testing.T, s *data.Store) string {
	t.Helper()
	var raw []byte
	if e := s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('projects',(SELECT count(*) FROM projects),'commands',(SELECT count(*) FROM commands),'entities',(SELECT count(*) FROM creative_entities),'takes',(SELECT count(*) FROM takes),'assets',(SELECT count(*) FROM assets),'events',(SELECT count(*) FROM domain_events),'runs',(SELECT count(*) FROM runtime_runs),'attempts',(SELECT count(*) FROM runtime_attempts))`).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	return string(raw)
}

func TestCreativeToolsOpenAPIAllPathsAndProfileInputContract(t *testing.T) {
	spec := OpenAPI()
	paths := spec["paths"].(domain.Row)
	schemas := spec["components"].(domain.Row)["schemas"].(domain.Row)
	for path, method := range map[string]string{"/creative-tools/projects": "post", "/creative-tools/projects/{operationID}": "get", "/creative-video/capabilities": "get", "/projects/{projectID}/video-enhancements/prepare": "post", "/projects/{projectID}/video-enhancements/{operationID}": "get", "/projects/{projectID}/video-enhancements/{operationID}/execute": "post", "/projects/{projectID}/video-enhancements/{operationID}/cancel": "post"} {
		item, ok := paths[path].(domain.Row)
		if !ok {
			t.Fatal("missing route contract", path)
		}
		op, ok := item[method].(domain.Row)
		if !ok || op["responses"] == nil {
			t.Fatal("missing method contract", path, method)
		}
	}
	request := schemas["CreativeToolRequest"].(domain.Row)
	props := request["properties"].(domain.Row)
	if request["additionalProperties"] != false || len(props["profile"].(domain.Row)["enum"].([]string)) != 8 || props["script"].(domain.Row)["maxLength"] != 20000 {
		t.Fatal("input scope or source limit missing", request)
	}
	payloads := CommandPayloadSchemas()
	if payloads[domain.CreativeToolPrepare] == nil {
		t.Fatal("generic command payload contract missing")
	}
}
