package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func canvasMediaAdmission(t *testing.T, fx assetReferenceFixture, server *httptest.Server) Run {
	t.Helper()
	id := uuid.NewString()
	status, raw := canvasHTTPCall(t, server, "POST", "/canvas-agent/runs", map[string]any{"id": id, "projectId": fx.project.ID, "branchId": fx.project.BranchID, "targetObjectId": fx.target, "instruction": "检查当前项目图片的真实像素和保存的技术元数据，只讨论，不生成、不改稿。", "mode": "director"}, "")
	var run Run
	if status != 202 || json.Unmarshal(raw, &run) != nil || run.CanvasAgent == nil || run.CanvasAgent.SchemaVersion != 2 {
		t.Fatalf("version-two server admission failed: %d %s", status, raw)
	}
	if run.Scope.AllowGeneration || run.Budget.MaxImages != 0 || run.Budget.MaxVideos != 0 || run.Budget.MaxAudio != 0 || !run.Scope.AllowsTool("canvas.image.inspect") || !run.Scope.AllowsTool("canvas.media.probe") {
		t.Fatalf("media observation unexpectedly grants generation or lacks bounded tools: %+v", run)
	}
	if _, err := fx.a.Repo.Transition(context.Background(), id, Running, ""); err != nil {
		t.Fatal(err)
	}
	return run
}

// The provider receives actual registered pixels after the durable tool batch.
// A repository rebuild proves bytes are safely reloaded rather than surviving
// accidentally in an in-memory tool response.
func TestCanvasAgentPGHTTPVerifiedImageRoundTripAndMetadataCoverage(t *testing.T) {
	ctx := context.Background()
	var calls, sinks atomic.Int32
	var assetID string
	pixels := coloredPNG(t, 47, 31, color.NRGBA{R: 32, G: 140, B: 207, A: 255})
	digest := fmt.Sprintf("%x", sha256.Sum256(pixels))
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		var request struct {
			Messages []json.RawMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		if n == 1 {
			canvasMockReply(w, n, []gateway.ToolCall{
				canvasToolReply("inspect-source", "canvas_image_inspect", map[string]any{"assetId": assetID}),
				canvasToolReply("probe-source", "canvas_media_probe", map[string]any{"assetId": assetID}),
			}, "")
			return
		}
		if n != 2 {
			t.Errorf("unexpected request %d", n)
			w.WriteHeader(500)
			return
		}
		var inspectAt, probeAt, imageAt int = -1, -1, -1
		for i, raw := range request.Messages {
			var message map[string]json.RawMessage
			if err := json.Unmarshal(raw, &message); err != nil {
				t.Error(err)
				continue
			}
			var role, callID string
			_ = json.Unmarshal(message["role"], &role)
			_ = json.Unmarshal(message["tool_call_id"], &callID)
			if role == "tool" {
				var text string
				if err := json.Unmarshal(message["content"], &text); err != nil {
					t.Errorf("tool content became parts: %s", raw)
				}
				if len(message["images"]) != 0 {
					t.Error("tool descriptor leaked as provider tool image field")
				}
				if callID == "inspect-source" {
					inspectAt = i
					if !strings.Contains(text, digest) || !strings.Contains(text, `"inputStatus":"prepared"`) || !strings.Contains(text, `"written":false`) || strings.Contains(text, "data:image") {
						t.Errorf("invalid real inspect receipt: %s", text)
					}
				}
				if callID == "probe-source" {
					probeAt = i
					if !strings.Contains(text, `"inputStatus":"metadata_only"`) || !strings.Contains(text, "未新解码") {
						t.Errorf("metadata overclaims observation: %s", text)
					}
				}
			}
			if role == "user" && len(message["content"]) > 0 && message["content"][0] == '[' {
				imageAt = i
				var parts []struct {
					Type     string `json:"type"`
					Text     string `json:"text"`
					ImageURL struct {
						URL    string `json:"url"`
						Detail string `json:"detail"`
					} `json:"image_url"`
				}
				if err := json.Unmarshal(message["content"], &parts); err != nil || len(parts) != 2 {
					t.Errorf("image material invalid: %s", raw)
					continue
				}
				data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(parts[1].ImageURL.URL, "data:image/png;base64,"))
				if err != nil || !bytes.Equal(data, pixels) || parts[1].ImageURL.Detail != "low" || !strings.Contains(parts[0].Text, "低可信") {
					t.Error("actual source pixels or trust boundary lost on second request")
				}
			}
		}
		if inspectAt < 0 || probeAt < 0 || imageAt <= inspectAt || imageAt <= probeAt {
			t.Errorf("image must follow complete original tool batch: inspect=%d probe=%d image=%d", inspectAt, probeAt, imageAt)
		}
		canvasMockReply(w, n, nil, `{"reply":"本次收到一张低细节真实图片。技术记录仍仅代表已保存元数据，未检查声音或视频时段。","proposal":null,"issues":[]}`)
	}))
	defer provider.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	fx := newReferenceFixture(t, g)
	assetID = fx.upload(t, fx.project, fx.target, "actual-pixels.png", pixels)
	fx.a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		sinks.Add(1)
		return "", fmt.Errorf("observation must not create media")
	}
	server := httptest.NewServer(fx.svc.Handler())
	defer server.Close()
	var baseline string
	if err := fx.a.Repo.Pool.QueryRow(ctx, `SELECT jsonb_build_object('entities',(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM creative_entities e),'assets',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM assets a),'takes',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM takes t))::text`).Scan(&baseline); err != nil {
		t.Fatal(err)
	}
	run := canvasMediaAdmission(t, fx, server)
	step, err := fx.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "continue" {
		t.Fatalf("inspect step: %+v %v", step, err)
	}
	var durable []byte
	if err = fx.a.Repo.Pool.QueryRow(ctx, `SELECT result FROM runtime_attempts WHERE run_id=$1 AND step=1`, run.ID).Scan(&durable); err != nil {
		t.Fatal(err)
	}
	var receipt gateway.Result
	if err = json.Unmarshal(durable, &receipt); err != nil || len(receipt.ToolMessages) != 2 || len(receipt.ToolMessages[0].Images) != 1 {
		t.Fatalf("prepared image descriptor missing: %s / %v", durable, err)
	}
	im := receipt.ToolMessages[0].Images[0]
	if im.AssetID != assetID || im.SHA256 != digest || im.UseRevision < 1 || im.Generation < 1 || len(im.Data) != 0 || bytes.Contains(durable, []byte(base64.StdEncoding.EncodeToString(pixels))) {
		t.Fatal("durable observation lacks immutable source fences or contains pixel bytes")
	}
	observed, err := fx.a.Repo.CanvasMediaObservations(ctx, run)
	if err != nil || len(observed) != 2 || observed[0].InputStatus != "prepared" || observed[1].InputStatus != "metadata_only" {
		t.Fatalf("prepared is not yet sent: %+v %v", observed, err)
	}
	fx.a.Repo = NewRepository(fx.a.Repo.Pool)
	step, err = fx.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 2})
	if err != nil || step.Outcome != "completed" {
		t.Fatalf("image model step: %+v %v", step, err)
	}
	if _, err = fx.a.Repo.Transition(ctx, run.ID, Succeeded, "loopback image observation complete"); err != nil {
		t.Fatal(err)
	}
	observed, err = fx.a.Repo.CanvasMediaObservations(ctx, run)
	if err != nil || len(observed) != 2 || observed[0].InputStatus != "sent_to_model" || observed[1].InputStatus != "metadata_only" {
		t.Fatalf("successful original request did not advance receipt coverage: %+v %v", observed, err)
	}
	status, raw := canvasHTTPCall(t, server, "GET", "/runs/"+run.ID, nil, "")
	if status != 200 || !bytes.Contains(raw, []byte("sent_to_model")) || bytes.Contains(raw, []byte(base64.StdEncoding.EncodeToString(pixels))) {
		t.Fatalf("HTTP durable media reload: %d %s", status, raw)
	}
	var after string
	if err = fx.a.Repo.Pool.QueryRow(ctx, `SELECT jsonb_build_object('entities',(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM creative_entities e),'assets',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM assets a),'takes',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM takes t))::text`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if baseline != after || calls.Load() != 2 || sinks.Load() != 0 {
		t.Fatalf("read-only observation mutated creative state or dispatched extra work: calls=%d sinks=%d", calls.Load(), sinks.Load())
	}
}

func TestCanvasAgentPGPreparedImageRevocationStopsSecondDispatch(t *testing.T) {
	for _, cause := range []string{"use-revision", "source-generation", "membership", "revision-during-load"} {
		t.Run(cause, func(t *testing.T) {
			ctx := context.Background()
			var calls atomic.Int32
			var assetID string
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if n != 1 {
					t.Error("revoked prepared image reached provider")
					w.WriteHeader(500)
					return
				}
				canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("image-before-revoke", "canvas_image_inspect", map[string]any{"assetId": assetID})}, "")
			}))
			defer provider.Close()
			g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
			fx := newReferenceFixture(t, g)
			assetID = fx.upload(t, fx.project, fx.target, "revocable.png", coloredPNG(t, 37, 23, color.NRGBA{R: 120, G: 50, B: 23, A: 255}))
			server := httptest.NewServer(fx.svc.Handler())
			defer server.Close()
			run := canvasMediaAdmission(t, fx, server)
			first, err := fx.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || first.Outcome != "continue" {
				t.Fatalf("prepare image: %+v %v", first, err)
			}
			switch cause {
			case "use-revision":
				_, err = fx.a.Repo.Pool.Exec(ctx, `UPDATE asset_use_records SET revision=revision+1 WHERE asset_id=$1`, assetID)
			case "source-generation":
				_, err = fx.a.Repo.Pool.Exec(ctx, `UPDATE assets SET name=name||'-changed' WHERE id=$1`, assetID)
			case "membership":
				_, err = fx.a.Repo.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, fx.p.WorkspaceID, fx.p.UserID)
			case "revision-during-load":
				load := fx.a.LoadAsset
				fx.a.LoadAsset = func(c context.Context, scope Scope, id string) ([]byte, error) {
					raw, loadErr := load(c, scope, id)
					if loadErr == nil {
						_, loadErr = fx.a.Repo.Pool.Exec(c, `UPDATE asset_use_records SET revision=revision+1 WHERE asset_id=$1`, id)
					}
					return raw, loadErr
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			fx.a.Repo = NewRepository(fx.a.Repo.Pool)
			second, err := fx.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 2})
			if err != nil || second.Outcome == "completed" || second.Outcome == "continue" || calls.Load() != 1 {
				t.Fatalf("revoked source did not stop original operation: %+v err=%v calls=%d", second, err, calls.Load())
			}
			observed, err := fx.a.Repo.CanvasMediaObservations(ctx, run)
			if err != nil || len(observed) != 1 || observed[0].InputStatus != "prepared" {
				t.Fatalf("blocked source was falsely recorded as sent: %+v %v", observed, err)
			}
			var attempts int
			if err = fx.a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); err != nil || attempts != 1 {
				t.Fatalf("revocation made a second billable attempt: attempts=%d %v", attempts, err)
			}
		})
	}
}

func TestCanvasAgentPGHTTPConfirmationPreservesOneOriginalImageChild(t *testing.T) {
	ctx := context.Background()
	a, _, principal, project, create := productionFixture(t)
	target := create("当前画面原始描述")
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET type='design' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	var textCalls, imageCalls atomic.Int32
	imageBytes := coloredPNG(t, 1536, 864, color.NRGBA{R: 26, G: 94, B: 121, A: 255})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/image_generation" {
			imageCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "canvas-confirm-loopback-image", "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(imageBytes)}}, "base_resp": map[string]any{"status_code": 0, "status_msg": "success"}})
			return
		}
		n := textCalls.Add(1)
		if n == 1 {
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("review-single-image", "canvas_generation_propose", map[string]any{"prompt": "全新雨夜街道与一盏暖灯。", "model": "image-01", "size": "1536x864"})}, "")
		} else if n == 2 {
			canvasMockReply(w, n, nil, `{"reply":"已准备单张待确认提案，未派发图片。","proposal":null,"issues":[]}`)
		} else {
			t.Errorf("unexpected text request %d", n)
			w.WriteHeader(500)
		}
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Image: gateway.Channel{Endpoint: provider.URL + "/v1/image_generation", Model: "image-01", APIKey: "loopback-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: provider.Client()}
	server := httptest.NewServer(personalTestService(t, a, principal).Handler())
	defer server.Close()
	parentID := uuid.NewString()
	status, raw := canvasHTTPCall(t, server, "POST", "/canvas-agent/runs", map[string]any{"id": parentID, "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "instruction": "请为当前画面生成一张全新的普通图片，先准备提案。", "mode": "director"}, "")
	if status != 202 {
		t.Fatalf("parent admission %d %s", status, raw)
	}
	if _, err := a.Repo.Transition(ctx, parentID, Running, ""); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 2; step++ {
		result, err := a.ExecuteStep(ctx, StepInput{RunID: parentID, Step: step})
		if err != nil || step == 1 && result.Outcome != "continue" || step == 2 && result.Outcome != "completed" {
			t.Fatalf("parent step %d: %+v %v", step, result, err)
		}
	}
	parent, err := a.Repo.Transition(ctx, parentID, Succeeded, "reviewed parent complete")
	if err != nil {
		t.Fatal(err)
	}
	proposals, err := a.Repo.CanvasActions(ctx, parent)
	if err != nil || len(proposals) != 1 {
		t.Fatalf("original proposal missing: %+v %v", proposals, err)
	}
	proposal := proposals[0]
	if proposal.Quote == nil || proposal.Quote.Credits != 25 || proposal.GenerationStarted || imageCalls.Load() != 0 {
		t.Fatal("proposal unexpectedly dispatched or changed exact ordinary quote")
	}
	peer := uuid.NewString()
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'canvas-image-confirm-peer','unused-synthetic')`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), principal.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	confirmation := map[string]any{"id": proposal.ChildRunID, "projectId": project.ID, "proposalId": proposal.ID, "quoteToken": proposal.QuoteToken}
	path := "/canvas-agent/runs/" + parentID + "/confirm"
	for name, mutate := range map[string]func(map[string]any){
		"different-child": func(in map[string]any) { in["id"] = uuid.NewString() },
		"different-quote": func(in map[string]any) { in["quoteToken"] = strings.Repeat("0", 64) },
		"extra-prompt":    func(in map[string]any) { in["prompt"] = "替换原审阅正文" },
	} {
		t.Run(name, func(t *testing.T) {
			in := map[string]any{}
			for k, v := range confirmation {
				in[k] = v
			}
			mutate(in)
			status, raw := canvasHTTPCall(t, server, "POST", path, in, "")
			if status < 400 || status >= 500 {
				t.Fatalf("forged confirmation accepted: %d %s", status, raw)
			}
		})
	}
	status, raw = canvasHTTPCall(t, server, "POST", path, confirmation, peer)
	if status != 404 {
		t.Fatalf("another authorized editor confirmed private proposal: %d %s", status, raw)
	}
	var children int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE data->>'modality'='image'`).Scan(&children); err != nil || children != 0 || imageCalls.Load() != 0 {
		t.Fatalf("unconfirmed image started: runs=%d calls=%d %v", children, imageCalls.Load(), err)
	}
	status, raw = canvasHTTPCall(t, server, "POST", path, confirmation, "")
	var child Run
	if status != 202 || json.Unmarshal(raw, &child) != nil || child.ID != proposal.ChildRunID || child.CanvasGeneration == nil || child.CanvasGeneration.ParentRunID != parentID || child.CanvasAgent != nil || child.Budget.MaxImages != 1 {
		t.Fatalf("explicit confirm did not bind original ordinary child: %d %s", status, raw)
	}
	if imageCalls.Load() != 0 {
		t.Fatal("HTTP admission bypassed ordinary worker execution")
	}
	if _, err = a.Repo.Transition(ctx, child.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: child.ID, Step: 1})
	if err != nil || result.Outcome != "completed" || imageCalls.Load() != 1 {
		t.Fatalf("ordinary image child failed: %+v %v calls=%d", result, err, imageCalls.Load())
	}
	if _, err = a.Repo.Transition(ctx, child.ID, Succeeded, "real loopback child complete"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	a.Gateway.Image.Endpoint = provider.URL + "/changed-image-configuration"
	for i := 0; i < 2; i++ {
		status, raw = canvasHTTPCall(t, server, "POST", path, confirmation, "")
		var recovered Run
		if status != 202 || json.Unmarshal(raw, &recovered) != nil || recovered.ID != child.ID || recovered.CanvasGeneration == nil || recovered.State != Succeeded {
			t.Fatalf("accepted original child lost after later source/config change: %d %s", status, raw)
		}
	}
	var attempts, takes, selected int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM takes),(SELECT count(*) FROM takes WHERE selected)`, child.ID).Scan(&attempts, &takes, &selected); err != nil || attempts != 1 || takes != 1 || selected != 0 || imageCalls.Load() != 1 || textCalls.Load() != 2 {
		t.Fatalf("same confirmation duplicated or adopted candidate: attempts=%d takes=%d selected=%d text=%d images=%d %v", attempts, takes, selected, textCalls.Load(), imageCalls.Load(), err)
	}
}
