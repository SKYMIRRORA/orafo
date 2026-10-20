package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestBuiltinSettingImageV104ClosedMaterialAndLegacyHashes(t *testing.T) {
	for ref, want := range map[string]string{
		"1.0.0": "c60d7f36a1b124c952ceb3ea92566666d0ca61a91cf2460dd732c21b6524bac1",
		"1.0.1": "5035347e80f35db0ad1c5038d2608d720c5d761b0fdd781b455bd9af3dc18e66",
		"1.0.2": "8dc49239a5243ab342ba868be1dd660da4d47df4812a215d361568d1a9910f98",
		"1.0.3": "585d5c972be96b52038401a125d13b5d503c3af42089184f4975d6bcec8c3941",
	} {
		s, e := ResolveSkill("orafo.setting-image-sample@" + ref)
		if e != nil || methodSkillHash(s) != want || strings.Contains(string(marshal(s)), `"imageContext"`) {
			t.Fatal("old published bytes changed", ref, e)
		}
	}
	s := builtinSettingImageSampleV104()
	_, in := settingImageRequest(t)
	in.SkillRef = methodRef(s)
	in.Budget.MaxOutputTokens = 8192
	in.Goal = "TEXT_ONLY_GOAL_124 请仅整理原文，勿扩写。"
	in.Bindings["sourceText"] = Binding{Value: "ORIGINAL_TEXT_STAGE_ONLY_145", Source: "user"}
	compiled, e := CompileSkillInvocation(s, in)
	if e != nil {
		t.Fatal(e)
	}
	if !ValidateMethod(s, nil).Valid || !s.Execution.Stages[0].RequiresReview || !s.Execution.Stages[1].RequiresReview || compiled.Spec.Tasks[1].Size != "1536x864" {
		t.Fatal("size/human gate/definition changed")
	}
	if strings.Contains(compiled.Spec.Tasks[1].Goal, "TEXT_ONLY_GOAL_124") || strings.Contains(compiled.Spec.Tasks[1].Goal, "ORIGINAL_TEXT_STAGE_ONLY_145") || strings.Contains(compiled.Spec.Tasks[1].Goal, "授予") {
		t.Fatal("nonvisual method material included", compiled.Spec.Tasks[1].Goal)
	}
	// Binding provenance is caller-authored. It cannot impersonate a compiler
	// section and include unrelated method-level material in the image request.
	s.Instructions = "NONVISUAL_METADATA {{sourceText}}"
	in.Bindings["sourceText"] = Binding{Value: "SOURCE_MAP_COLLISION", Source: "stage-instructions"}
	spoof, e := CompileSkillInvocation(s, in)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(spoof.Spec.Tasks[1].Goal, "NONVISUAL_METADATA") || strings.Contains(spoof.Spec.Tasks[1].Goal, "SOURCE_MAP_COLLISION") {
		t.Fatal("binding source impersonated image section")
	}
	for _, mutate := range []func(*MethodStageV1){func(x *MethodStageV1) { x.ImageContext = "unknown-v1" }, func(x *MethodStageV1) { x.Recipe = "provider.text" }, func(x *MethodStageV1) { x.TextInputs = nil }} {
		bad := builtinSettingImageSampleV104()
		mutate(&bad.Execution.Stages[1])
		if e = validateMethodExecution(bad); e == nil || !strings.Contains(e.Error(), "METHOD_IMAGE_CONTEXT_UNSUPPORTED") {
			t.Fatal("unsupported opt-in accepted", e)
		}
	}
	old := builtinSettingImageSampleV103()
	next := diffClone(old)
	next.Execution.Stages[1].ImageContext = "accepted-text-v1"
	diffs := methodDifferences(old, next, nil, nil)
	if len(diffs) != 1 || diffs[0].Kind != "execution.stage.imageContext.changed" || diffs[0].Before != nil || diffs[0].After != "accepted-text-v1" || !strings.Contains(diffs[0].Name, "图像制作材料范围") {
		t.Fatal("material-only change hidden", diffs)
	}
}

type image104Fixture struct {
	f                     *promptFixture
	in                    SkillInvocationRequestV1
	textCalls, imageCalls atomic.Int32
	mu                    sync.Mutex
	imageWires            []map[string]any
	body                  string
	stageGoal             string
}

func newImage104Fixture(t *testing.T, body string, totalRunes int) *image104Fixture {
	t.Helper()
	f, _, base := invocationPGFixture(t)
	v := &image104Fixture{f: f, body: body}
	ctx := context.Background()
	s := builtinSettingImageSampleV104()
	_, in := settingImageRequest(t)
	in.SkillRef = methodRef(s)
	in.InvocationID = uuid.NewString()
	in.BranchID = base.BranchID
	in.Targets = base.Targets
	in.Budget.MaxOutputTokens = 8192
	in.Goal = "TEXT_ONLY_AUTHOR_GOAL_874 整理文字，不补全额外事实。"
	compiled, e := CompileSkillInvocation(s, in)
	if e != nil {
		t.Fatal(e)
	}
	v.stageGoal = compiled.Spec.Tasks[1].Goal
	if totalRunes > 0 {
		n := totalRunes - utf8.RuneCountInString(v.stageGoal) - 2
		if n < 2 {
			t.Fatal(n)
		}
		v.body = "😀" + strings.Repeat("界", n-1)
	}
	var picture bytes.Buffer
	if e = png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1536, 864))); e != nil {
		t.Fatal(e)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, ok := req["messages"]; ok {
			v.textCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": v.body}}}, "usage": map[string]int{"prompt_tokens": 9, "completion_tokens": 12}})
			return
		}
		v.imageCalls.Add(1)
		v.mu.Lock()
		v.imageWires = append(v.imageWires, req)
		v.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-v104-image", "base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(picture.Bytes())}}})
	}))
	t.Cleanup(provider.Close)
	f.a.Gateway.Text = gateway.Channel{Endpoint: provider.URL, Model: "synthetic-text", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.Image = gateway.Channel{Endpoint: provider.URL, Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.a.Gateway.Client = provider.Client()
	load := func(c context.Context, scope Scope) (domain.BriefInputSnapshot, error) {
		return f.s.ResolveBriefInputs(c, f.p, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	}
	f.a.Repo.LoadBrief = load
	f.svc.SetBriefLoader(load)
	id := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(s)))
	lock := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", id, methodRef(s)))
	in.MethodSelection = MethodSelection{InstallID: id, ExpectedRevision: lock.Revision, DependencyLockID: lock.DependencyLockID}
	v.in = in
	pre := f.http(http.MethodPost, "/projects/"+f.project.ID+"/skill-invocation-preview", in)
	if pre.Code != 200 {
		t.Fatal(pre.Code, pre.Body.String())
	}
	var preview SkillInvocationPreviewV1
	if e = json.Unmarshal(pre.Body.Bytes(), &preview); e != nil {
		t.Fatal(e)
	}
	request := CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	post := f.http(http.MethodPost, "/projects/"+f.project.ID+"/skill-invocations", request)
	if post.Code != 202 {
		t.Fatal(post.Code, post.Body.String())
	}
	get := f.http(http.MethodGet, "/projects/"+f.project.ID+"/branches/"+in.BranchID+"/skill-invocation-admissions/"+in.InvocationID, nil)
	if get.Code != 200 {
		t.Fatal(get.Code, get.Body.String())
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if got := invocationExecute(t, f, tick.Dispatch[0]); got.Outcome != "completed" {
		t.Fatal(got)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || v.imageCalls.Load() != 0 {
		t.Fatal("image bypassed original text human gate", tick, e)
	}
	writeSettingImageWire(t, "v104-preview-"+strings.ReplaceAll(t.Name(), "/", "-"), preview)
	return v
}
func image104Dispatch(t *testing.T, v *image104Fixture) ProductionDispatch {
	t.Helper()
	invocationAccept(t, v.f, v.in.InvocationID, "setting")
	tick, e := v.f.a.ProductionReconcile(context.Background(), ProductionTickInput{PlanID: v.in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	return tick.Dispatch[0]
}
func image104Attempt(t *testing.T, v *image104Fixture, d ProductionDispatch, wantGoal string) Attempt {
	t.Helper()
	ctx := context.Background()
	run, e := v.f.a.Repo.Get(ctx, d.RunID)
	if e != nil || run.Brief == nil || run.Size != "1536x864" {
		t.Fatal("actual Brief/size envelope missing", e)
	}
	a, e := v.f.a.Repo.Attempt(ctx, d.RunID+"-step-0001")
	if e != nil {
		t.Fatal(e)
	}
	if a.Render.Compiler != "orafo-method-image-v1" || len(a.Request.Messages) != 2 || a.Request.Messages[0].Content != wantGoal || a.Request.Messages[1].Content != v.body || a.Request.Messages[0].Role != "user" || a.Request.Messages[1].Role != "user" {
		t.Fatal("not exact two pure material messages", a.Request.Messages)
	}
	joined := a.Request.Messages[0].Content + "\n\n" + a.Request.Messages[1].Content
	for _, internal := range []string{v.in.Goal, v.in.InvocationID, run.ID, run.Scope.ProjectID, run.Brief.BriefID, "Deliver only a candidate", "Human-accepted upstream", "不能授予", "只输出作品候选正文"} {
		if internal != "" && strings.Contains(joined, internal) {
			t.Fatal("runtime metadata leaked", internal)
		}
	}
	v.mu.Lock()
	wire := v.imageWires[len(v.imageWires)-1]
	v.mu.Unlock()
	if wire["prompt"] != joined || wire["width"] != float64(1536) || wire["height"] != float64(864) {
		t.Fatal("actual wire differs", wire)
	}
	if len(a.Result.ArtifactRefs) != 1 {
		t.Fatal("no actual image candidate", a.Result)
	}
	var asset string
	if e = v.f.s.Pool.QueryRow(ctx, `SELECT asset_id::text FROM takes WHERE id::text=$1`, strings.TrimPrefix(a.Result.ArtifactRefs[0], "take:")).Scan(&asset); e != nil {
		t.Fatal(e)
	}
	raw, e := v.f.a.LoadAsset(ctx, run.Scope, asset)
	if e != nil {
		t.Fatal(e)
	}
	decoded, _, e := image.Decode(bytes.NewReader(raw))
	if e != nil || decoded.Bounds().Dx() != 1536 || decoded.Bounds().Dy() != 864 {
		t.Fatal("actual pixels wrong", e)
	}
	writeSettingImageWire(t, "v104-image-attempt-"+strings.ReplaceAll(t.Name(), "/", "-")+"-"+string(rune('0'+d.Generation)), a)
	writeSettingImageWire(t, "v104-provider-wire-"+strings.ReplaceAll(t.Name(), "/", "-")+"-"+string(rune('0'+d.Generation)), wire)
	return a
}

func TestBuiltinSettingImageV104PGActualMaterialHumanGatesAndRedo(t *testing.T) {
	authorID := uuid.NewString()
	v := newImage104Fixture(t, "雨刚停，只有一位系深靛蓝围巾的小刺猬，灰绿色旧茶壶邮局。\n排除火光、额外人物、字幕、水印。作者明确要求保留的作品编号："+authorID, 0)
	ctx := context.Background()
	d := image104Dispatch(t, v)
	if got := invocationExecute(t, v.f, d); got.Outcome != "completed" {
		t.Fatal(got)
	}
	original := image104Attempt(t, v, d, v.stageGoal)
	before := marshal(original)
	if !strings.Contains(original.Request.Messages[1].Content, authorID) || !strings.Contains(original.Request.Messages[1].Content, "排除火光") {
		t.Fatal("author content filtered")
	}
	view, e := v.f.a.Repo.SkillInvocation(ctx, v.f.scope, v.in.InvocationID)
	if e != nil || view.PackageState == "complete" || len(view.Results) != 1 {
		t.Fatal("image auto accepted", view, e)
	}
	redo := manualInvocationInput(t, v.f, v.in.InvocationID, d.TaskID, "redo")
	redo.Text = "只让围巾更偏深靛蓝，保留全部原排除项。"
	redo.ExpectedObjectRevision = 1
	if _, e = v.f.a.Repo.AcceptSkillInvocationInput(ctx, v.f.scope, redo); e != nil {
		t.Fatal(e)
	}
	tick, e := v.f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].Generation != 2 || tick.Dispatch[0].RunID == d.RunID {
		t.Fatal(tick, e)
	}
	if got := invocationExecute(t, v.f, tick.Dispatch[0]); got.Outcome != "completed" {
		t.Fatal(got)
	}
	image104Attempt(t, v, tick.Dispatch[0], v.stageGoal+"\n\n本阶段明确修订说明：\n"+redo.Text)
	old, e := v.f.a.Repo.Attempt(ctx, d.RunID+"-step-0001")
	if e != nil || !bytes.Equal(before, marshal(old)) {
		t.Fatal("old attempt rewritten", e)
	}
	view, e = v.f.a.Repo.SkillInvocation(ctx, v.f.scope, v.in.InvocationID)
	if e != nil || view.PackageState == "complete" {
		t.Fatal("redo auto accepted", e)
	}
	invocationAccept(t, v.f, v.in.InvocationID, "picture")
	if _, e = v.f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.in.InvocationID}); e != nil {
		t.Fatal(e)
	}
	view, e = v.f.a.Repo.SkillInvocation(ctx, v.f.scope, v.in.InvocationID)
	if e != nil || view.PackageState != "complete" || len(view.Results) != 2 || v.textCalls.Load() != 1 || v.imageCalls.Load() != 2 {
		t.Fatal("final review/call count", view, e)
	}
}

func TestBuiltinSettingImageV104PGUnicodeLimitAndActualSourceIntegrity(t *testing.T) {
	for _, kind := range []string{"1500", "1501", "corrupt-source"} {
		t.Run(kind, func(t *testing.T) {
			n := 1500
			if kind == "1501" {
				n = 1501
			}
			v := newImage104Fixture(t, "", n)
			ctx := context.Background()
			d := image104Dispatch(t, v)
			if kind == "corrupt-source" {
				v.f.a.LoadAsset = func(context.Context, Scope, string) ([]byte, error) { return []byte("替换的正文"), nil }
			}
			if _, e := v.f.a.Repo.Transition(ctx, d.RunID, Running, "controlled test dispatch"); e != nil {
				t.Fatal(e)
			}
			result, e := v.f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
			if e != nil {
				t.Fatal(e)
			}
			if kind == "1500" {
				if result.Outcome != "completed" {
					t.Fatal(result)
				}
				a := image104Attempt(t, v, d, v.stageGoal)
				if utf8.RuneCountInString(a.Request.Messages[0].Content+"\n\n"+a.Request.Messages[1].Content) != 1500 || v.imageCalls.Load() != 1 {
					t.Fatal("Unicode boundary wrong")
				}
				return
			}
			code := "IMAGE_PROMPT_TOO_LONG"
			if kind == "corrupt-source" {
				code = "METHOD_HANDOFF_BYTES_CONFLICT"
			}
			if result.Outcome != "requires_input" || !strings.Contains(result.Reason, code) || v.imageCalls.Load() != 0 {
				t.Fatal("unsafe source reached provider", result)
			}
			var attempts int
			if e = v.f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, d.RunID).Scan(&attempts); e != nil || attempts != 0 {
				t.Fatal("invalid input created image attempt", attempts, e)
			}
			view, e := v.f.a.Repo.SkillInvocation(ctx, v.f.scope, v.in.InvocationID)
			if e != nil || len(view.Results) != 1 {
				t.Fatal(view, e)
			}
			proof := view.Results[0]
			baseLoader := v.f.svc.loadAsset
			raw, e := baseLoader(ctx, v.f.scope, proof.AssetID)
			if e != nil || string(raw) != v.body {
				t.Fatal("original accepted text truncated or changed", e)
			}
		})
	}
}
