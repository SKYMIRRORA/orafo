package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestLayerAnimationBusyRefusalIsExplicitHTTPConflict(t *testing.T) {
	w := httptest.NewRecorder()
	fail(w, httptest.NewRequest(http.MethodPost, "/api/v1/projects/original/layer-animations/original/execute", nil), domain.E("animation_busy", "本次尚未开始"))
	if response := asRow(t, w, http.StatusConflict); domain.String(response, "code") != "animation_busy" {
		t.Fatal("busy not-started proof was lost at the HTTP boundary", response)
	}
}

func TestLayerAnimationHTTPActualPrepareExecuteReadAndFreshBoundary(t *testing.T) {
	runtime := os.Getenv("ORAFO_LAYER_ANIMATION_TEST_RENDERER")
	if runtime == "" {
		t.Skip("requires original verified Canvas runtime and owned PostgreSQL")
	}
	t.Setenv("ORAFO_LAYER_ANIMATION_RENDERER_DIR", runtime)
	api, store := testAPI(t)
	session, err := store.Setup(context.Background(), "animation-http-owner", "animation-http-owner-password")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: session.Token}
	project, err := store.CreateProject(context.Background(), session.Principal, "animation actual HTTP", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	color := "#ff0000"
	doc := domain.DesignDocumentV1{Width: 128, Height: 96, Background: "#000000", Elements: []domain.DesignLayerV1{{ID: "square", Type: "rect", X: 8, Y: 20, Width: 16, Height: 16, Opacity: 1, Color: &color}}}
	raw, _ := json.Marshal(doc)
	entity := domain.ID()
	_, err = store.Pool.Exec(context.Background(), `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties)VALUES($1,$2,$3,$4,'design','HTTP original',$5::jsonb)`, entity, session.Principal.WorkspaceID, project.ID, project.BranchID, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	input := domain.LayerAnimationRequestV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: project.BranchID, DesignEntityID: entity, DesignRevision: 1, DesignDigest: domain.RenderDigest(doc), DurationTick: 1000, FPS: 12, Tracks: []domain.LayerAnimationTrackV1{{LayerID: "square", Keyframes: []domain.LayerAnimationKeyframeV1{{Tick: 0, X: 8, Y: 20, Opacity: 1}, {Tick: 1000, X: 80, Y: 20, Opacity: 1}}}}}
	base := "/api/v1/projects/" + project.ID + "/layer-animations"
	asRow(t, request(api, "POST", base, input, nil, ""), 401)
	asRow(t, request(api, "POST", base, input, cookie, ""), 403)
	designs := asRow(t, request(api, "GET", "/api/v1/projects/"+project.ID+"/layer-animation-designs?branchId="+project.BranchID, nil, cookie, ""), 200)
	encoded, _ := json.Marshal(designs)
	var source struct {
		Designs []domain.LayerAnimationDesignV1 `json:"designs"`
	}
	if json.Unmarshal(encoded, &source) != nil || len(source.Designs) != 1 || source.Designs[0].Digest != input.DesignDigest {
		t.Fatal("actual source route did not return complete server digest", designs)
	}
	preparedRow := asRow(t, request(api, "POST", base, input, cookie, session.CSRFToken), 200)
	preparedRaw, _ := json.Marshal(preparedRow)
	var prepared domain.LayerAnimationRunV1
	if json.Unmarshal(preparedRaw, &prepared) != nil || prepared.State != "prepared" {
		t.Fatal(preparedRow)
	}
	opPath := base + "/" + input.OperationID
	result := asRow(t, request(api, "POST", opPath+"/execute", domain.Row{"branchId": project.BranchID, "expectedDigest": prepared.Digest}, cookie, session.CSRFToken), 200)
	if result["state"] != "succeeded" || domain.String(domain.DecodeRow(result["output"]), "takeId") == "" {
		t.Fatal("actual HTTP renderer did not publish candidate", result)
	}
	recovered := asRow(t, request(api, "GET", opPath+"?branchId="+project.BranchID, nil, cookie, ""), 200)
	if domain.RenderDigest(recovered["output"]) != domain.RenderDigest(result["output"]) {
		t.Fatal("HTTP original receipt changed after reload")
	}
	before := domain.RenderDigest(result["output"])
	repeat := asRow(t, request(api, "POST", opPath+"/execute", domain.Row{"branchId": project.BranchID, "expectedDigest": prepared.Digest}, cookie, session.CSRFToken), 200)
	if before != domain.RenderDigest(repeat["output"]) {
		t.Fatal("original execution dispatched another result")
	}
}

func TestLayerAnimationHTTPRunningCancelBeforeExecuteReplyPublishesNothing(t *testing.T) {
	runtime := os.Getenv("ORAFO_LAYER_ANIMATION_TEST_RENDERER")
	if runtime == "" {
		t.Skip("requires actual Canvas runtime and owned PostgreSQL")
	}
	t.Setenv("ORAFO_LAYER_ANIMATION_RENDERER_DIR", runtime)
	api, store := testAPI(t)
	ss, err := store.Setup(t.Context(), "animation-http-cancel", "animation-http-cancel-password")
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.CreateProject(t.Context(), ss.Principal, "animation HTTP running cancel", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	color := "#ff0000"
	doc := domain.DesignDocumentV1{Width: 128, Height: 96, Background: "#000000", Elements: []domain.DesignLayerV1{{ID: "square", Type: "rect", X: 8, Y: 20, Width: 16, Height: 16, Opacity: 1, Color: &color}}}
	raw, _ := json.Marshal(doc)
	entity := domain.ID()
	if _, err = store.Pool.Exec(t.Context(), `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties)VALUES($1,$2,$3,$4,'design','HTTP cancel original',$5::jsonb)`, entity, ss.Principal.WorkspaceID, p.ID, p.BranchID, string(raw)); err != nil {
		t.Fatal(err)
	}
	in := domain.LayerAnimationRequestV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: p.BranchID, DesignEntityID: entity, DesignRevision: 1, DesignDigest: domain.RenderDigest(doc), DurationTick: 5000, FPS: 24, Tracks: []domain.LayerAnimationTrackV1{{LayerID: "square", Keyframes: []domain.LayerAnimationKeyframeV1{{Tick: 0, X: 8, Y: 20, Opacity: 1}, {Tick: 5000, X: 80, Y: 20, Opacity: 1}}}}}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/projects/" + p.ID + "/layer-animations"
	prepared := asRow(t, request(api, "POST", base, in, cookie, ss.CSRFToken), 200)
	opPath := base + "/" + in.OperationID
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- request(api, "POST", opPath+"/execute", domain.Row{"branchId": p.BranchID, "expectedDigest": domain.String(prepared, "digest")}, cookie, ss.CSRFToken)
	}()
	deadline := time.Now().Add(30 * time.Second)
	for {
		paths, err := filepath.Glob(filepath.Join(api.Assets.Root, ".layer-animation-*", "layer-animation-frames.mjs"))
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) > 0 {
			break
		}
		select {
		case response := <-done:
			t.Fatal("execute returned before the actual renderer cancellation boundary", response.Code, response.Body.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("actual frame renderer was not entered")
		}
		time.Sleep(10 * time.Millisecond)
	}
	state := asRow(t, request(api, "GET", opPath+"?branchId="+p.BranchID, nil, cookie, ""), 200)
	if state["state"] != "running" {
		t.Fatal("original HTTP operation was not running", state)
	}
	cancelled := asRow(t, request(api, "POST", opPath+"/cancel", domain.Row{"branchId": p.BranchID}, cookie, ss.CSRFToken), 200)
	if cancelled["state"] != "cancelled" {
		t.Fatal(cancelled)
	}
	select {
	case response := <-done:
		result := asRow(t, response, 200)
		if result["state"] != "cancelled" || result["output"] != nil {
			t.Fatal("late execute reply replaced cancellation", result)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("HTTP execute did not release after cancellation")
	}
	var assets, takes int
	if err = store.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM assets WHERE project_id=$1),(SELECT count(*) FROM takes WHERE entity_id=$2)`, p.ID, entity).Scan(&assets, &takes); err != nil || assets != 0 || takes != 0 {
		t.Fatal("cancel published candidate", assets, takes, err)
	}
	if err = filepath.WalkDir(api.Assets.Root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			t.Errorf("cancel published file %s", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
