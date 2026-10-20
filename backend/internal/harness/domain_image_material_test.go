package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/skills"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

const domainImageAuthorText = "左眉疤痕；保留深蓝雨伞，不出现文字。作者明确编号 41c88c07-8f57-4aa6-a27f-8fca3d09efa9，英文 distinctIVE UUID test；😀"
const domainImageHistorySentinel = "INTERNAL_SETTLED_HISTORY_NOT_IMAGE_MATERIAL"

func domainImageWireSave(t *testing.T, name string, v any) {
	t.Helper()
	root := os.Getenv("ORAFO_DOMAIN_IMAGE_WIRE")
	if root == "" {
		return
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(root, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func domainImageAdmitStory(t *testing.T, f *promptFixture, r StoryMethodMediaRequestV1) StoryMethodMediaPreviewV1 {
	t.Helper()
	ctx := context.Background()
	p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	if p.Selection.Source.ImageContext != domain.FrozenVisualImageContextV1 {
		t.Fatal("story policy not from actual installed method")
	}
	got, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest})
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	return p
}
func domainImageAcceptStory(t *testing.T, f *promptFixture, parent string, index int, runID string, result StepResult) StoryMethodCandidateReceiptV1 {
	t.Helper()
	ctx := context.Background()
	r := StoryMethodCandidateRequestV1{Action: storyItemAction(t, f, parent, index), RunID: runID, TakeID: strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")}
	check, e := f.svc.CheckStoryMethodCandidate(ctx, f.scope, r)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	accepted, e := f.svc.AcceptStoryMethodCandidate(ctx, f.scope, AcceptStoryMethodCandidateV1{Request: r, ExpectedCheckerDigest: check.Digest, Reason: "explicit synthetic human check, not image quality evidence"})
	if e != nil || accepted.State != "applied" {
		t.Fatal(accepted, e)
	}
	return accepted
}
func TestDomainImageMaterialStoryPGActualDirectionReferenceAndOriginalBlocks(t *testing.T) {
	ctx := context.Background()
	wire := domainImageHTTP(t)
	f, in, request := domainImageStoryReadyFixture(t, "voice", func(f *promptFixture) { wire.configure(t, f) })
	p := domainImageAdmitStory(t, f, request)
	result, attempt := domainImageExecute(t, f, in.InvocationID, p.RunID)
	domainImageCheckWire(t, wire, 0, attempt, []string{in.InvocationID, p.RunID, request.Target.EntityID, f.project.ID}, false)
	if len(attempt.Request.Messages) != 2 {
		t.Fatal("story image has extra messages")
	}
	for _, b := range p.Selection.Source.Blocks {
		if !strings.Contains(attempt.Request.Messages[1].Content, b.Text) {
			t.Fatal("actual source block omitted")
		}
	}
	if !strings.Contains(attempt.Request.Messages[1].Content, p.Selection.Source.Target.Content) {
		t.Fatal("actual target content omitted")
	}
	accepted := domainImageAcceptStory(t, f, in.InvocationID, 1, p.RunID, result)
	storyAdoptActualResult(t, f, in.InvocationID, 1, accepted.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	verifyStorySampleChoice(t, f, in.InvocationID)
	view, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot := view.Source.OrderedShots[0].Entity
	binding := domain.ID()
	r := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-direction", Direction: &domain.StoryMethodFirstFrameV1{BindingID: binding, ResultID: accepted.ResultID, Name: "explicit actual source image"}}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	if got, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	first := StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: domainImageAuthorText, Size: "1024x1024", ImageBinding: &domain.FilmRevisionRefV1{ID: binding, Revision: 1}}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
	fp := domainImageAdmitStory(t, f, first)
	_, firstAttempt := domainImageExecute(t, f, in.InvocationID, fp.RunID)
	domainImageCheckWire(t, wire, 1, firstAttempt, []string{in.InvocationID, fp.RunID, binding, fp.Selection.Source.Image.AssetID}, true)
	for _, b := range fp.Selection.Source.Blocks {
		if !strings.Contains(firstAttempt.Request.Messages[1].Content, b.Text) {
			t.Fatal("selected first-frame source block omitted")
		}
	}
	domainImageWireSave(t, "story-direction-preview", p)
	domainImageWireSave(t, "story-first-frame-preview", fp)
	domainImageWireSave(t, "story-direction-attempt", attempt)
	domainImageWireSave(t, "story-first-frame-attempt", firstAttempt)
	domainImageWireSave(t, "story-provider-wires", wire.bodies)
}
func TestDomainImageMaterialStoryPGUnicodeLengthAndDefinitionFence(t *testing.T) {
	for _, test := range []string{"1500", "1501", "definition-conflict", "definition-removed", "definition-after-admission"} {
		t.Run(test, func(t *testing.T) {
			ctx := context.Background()
			wire := domainImageHTTP(t)
			f, in, request := domainImageStoryReadyFixture(t, "voice", func(f *promptFixture) { wire.configure(t, f) })
			preview, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
			if e != nil {
				t.Fatal(e)
			}
			s := preview.Selection.Source
			parts := []string{s.Target.Title, s.Target.Content}
			for _, b := range s.Blocks {
				parts = append(parts, b.Text)
			}
			required := utf8.RuneCountInString(request.Generation.Prompt + "\n\n" + strings.Join(parts, "\n"))
			wanted := 1500
			if test == "1501" {
				wanted = 1501
			}
			if required > wanted {
				t.Fatal("fixture is too long")
			}
			request.Generation.Prompt += strings.Repeat("界", wanted-required)
			preview, e = f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
			if test == "1501" {
				if e == nil || !strings.Contains(e.Error(), "IMAGE_PROMPT_TOO_LONG") {
					t.Fatal("1510 should be stopped before admission", e)
				}
				if len(wire.bodies) != 0 {
					t.Fatal("too long called provider")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if test == "definition-conflict" || test == "definition-removed" {
				// Controlled test-only persisted-definition corruption. Dependency lock is
				// deliberately retained to prove a source declaration cannot self-authorize.
				value := `"unsupported-material"`
				if test == "definition-removed" {
					value = `""`
				}
				if _, e = f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET definition=jsonb_set(definition,'{imageContext}',$2::jsonb) WHERE invocation_id=$1`, in.InvocationID, value); e != nil {
					t.Fatal(e)
				}
				got, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: request, ExpectedPreviewDigest: preview.Digest})
				var typed *domain.Error
				if !errors.As(e, &typed) || typed.Code != "method_image_context_invalid" || got.State == "applied" {
					t.Fatal("changed method policy did not fail closed", got, e)
				}
				var n int
				if err := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, preview.RunID).Scan(&n); err != nil || n != 0 {
					t.Fatal("invalid fixed definition created a child Run", n, err)
				}
				if len(wire.bodies) != 0 {
					t.Fatal("changed policy dispatched")
				}
				return
			}
			got, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: request, ExpectedPreviewDigest: preview.Digest})
			if e != nil || got.State != "applied" {
				t.Fatal(got, e)
			}
			if test == "definition-after-admission" {
				if _, e = f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET definition=definition-'imageContext' WHERE invocation_id=$1`, in.InvocationID); e != nil {
					t.Fatal(e)
				}
				tick, err := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
				if err != nil || len(tick.Dispatch) != 0 {
					t.Fatal("changed policy dispatched child", tick, err)
				}
				var n int
				if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, preview.RunID).Scan(&n); err != nil || n != 0 || len(wire.bodies) != 0 {
					t.Fatal("changed policy called provider", n, err)
				}
				return
			}
			_, attempt := domainImageExecute(t, f, in.InvocationID, preview.RunID)
			domainImageCheckWire(t, wire, 0, attempt, nil, false)
			if utf8.RuneCountInString(wire.bodies[0]["prompt"].(string)) != 1500 || attempt.Request.Messages[0].Content != request.Generation.Prompt {
				t.Fatal("Unicode boundary or original prompt changed")
			}
			domainImageWireSave(t, "story-unicode1500-attempt", attempt)
		})
	}
}
func TestDomainImageMaterialVersionsStrictAndLegacyCanonical(t *testing.T) {
	oldC, newC := builtinCharacterPackageV1(), builtinCharacterPackageV101()
	oldS, newS := builtinStoryShortV020(), builtinStoryShortV021()
	if oldC.DomainExecution.Character.ImageContext != "" || oldS.DomainExecution.Story.ImageContext != "" {
		t.Fatal("old factory changed")
	}
	if bytes.Contains(marshal(oldC), []byte(`"imageContext"`)) || bytes.Contains(marshal(oldS), []byte(`"imageContext"`)) {
		t.Fatal("old canonical gains new field")
	}
	if methodSkillHash(oldC) != "8936fd51b6cf27eabc81eeac8d974604be03412276398758b2e6317da2d84b51" || methodSkillHash(oldS) != "6d5f7815b77ab8c4d6de4c16028c179680ef997178b854c93510ad6fe277f37b" {
		t.Fatal("published legacy method canonical changed")
	}
	for _, s := range []Skill{newC, newS} {
		if s.DomainExecution.Validate() != nil {
			t.Fatal("new contract invalid")
		}
		var round Skill
		if e := json.Unmarshal(marshal(s), &round); e != nil || !bytes.Equal(marshal(s), marshal(round)) {
			t.Fatal("new roundtrip", e)
		}
	}
	for _, v := range []string{`null`, `"invented"`} {
		for _, s := range []Skill{newC, newS} {
			raw := bytes.Replace(marshal(s), []byte(`"imageContext":"frozen-visual-v1"`), []byte(`"imageContext":`+v), 1)
			var got Skill
			if e := json.Unmarshal(raw, &got); e == nil {
				t.Fatal("invalid image context accepted", v)
			}
		}
	}
	a, e := skills.StoryShortV020()
	if e != nil {
		t.Fatal(e)
	}
	b, e := skills.StoryShortV021()
	if e != nil || a.ManifestSHA256 == b.ManifestSHA256 || b.Metadata.DomainExecution.ImageContext != domain.FrozenVisualImageContextV1 {
		t.Fatal("new package not fixed", e)
	}
	p, e := Compile(PromptDefinition{}, "作者原文 UUID", nil, 24000)
	if e != nil || len(p.Messages) != 1 || p.Messages[0].Role != "user" {
		t.Fatal("empty prompt injected default system", p, e)
	}
	domainImageWireSave(t, "builtin-version-hashes", map[string]string{"character100": methodSkillHash(oldC), "character101": methodSkillHash(newC), "story020": methodSkillHash(oldS), "story021": methodSkillHash(newS)})
}

type domainImageHTTPFixture struct {
	mu     sync.Mutex
	bodies []map[string]any
	raw    []byte
	server *httptest.Server
}

func domainImageHTTP(t *testing.T) *domainImageHTTPFixture {
	t.Helper()
	v := &domainImageHTTPFixture{}
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1024, 1024))); e != nil {
		t.Fatal(e)
	}
	v.raw = b.Bytes()
	v.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
			http.Error(w, "bad fixture", 400)
			return
		}
		v.mu.Lock()
		v.bodies = append(v.bodies, body)
		v.mu.Unlock()
		if r.URL.Path != "/v1/image_generation" || body["width"] != float64(1024) || body["height"] != float64(1024) {
			t.Error("actual image path/dimensions", r.URL.Path, body["width"], body["height"])
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(v.raw)}}})
	}))
	t.Cleanup(v.server.Close)
	return v
}
func (v *domainImageHTTPFixture) configure(t *testing.T, f *promptFixture) *assets.Service {
	t.Helper()
	f.a.Gateway.Image.Endpoint = v.server.URL + "/v1/image_generation"
	f.a.Gateway.Client = v.server.Client()
	store := &assets.Service{Store: f.s, Root: t.TempDir()}
	f.a.Repo.CharacterImageVerifier = store.VerifyCharacterMethodImage
	f.svc.Repo.CharacterImageVerifier = store.VerifyCharacterMethodImage
	f.a.Sink = func(ctx context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := store.RegisterOperationInBranchWithProvenance(ctx, f.p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	f.a.LoadAsset = func(ctx context.Context, scope Scope, id string) ([]byte, error) {
		p, e := store.Resolve(ctx, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	}
	f.svc.SetAssetLoader(f.a.LoadAsset)
	return store
}
func domainImageExecute(t *testing.T, f *promptFixture, parent, runID string) (StepResult, Attempt) {
	t.Helper()
	ctx := context.Background()
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: parent})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != runID {
		t.Fatal("dispatch", tick, e)
	}
	if _, e = f.a.Repo.Transition(ctx, runID, Running, ""); e != nil {
		t.Fatal(e)
	}
	// Deliberate historical-row fixture proves the real HistoryMessages path sees
	// this material. It is not a new provider call or a normal prior image step.
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,0,'succeeded','{}','{}',$3)`, domain.ID(), runID, marshal(gateway.Result{Text: domainImageHistorySentinel})); e != nil {
		t.Fatal(e)
	}
	history, e := f.a.Repo.HistoryMessages(ctx, runID)
	if e != nil || len(history) != 1 || history[0].Content != domainImageHistorySentinel {
		t.Fatal("history fixture is not actually visible", e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: runID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal("actual image", result, e)
	}
	var op string
	if e = f.s.Pool.QueryRow(ctx, `SELECT operation_id FROM runtime_attempts WHERE run_id=$1 AND step=1`, runID).Scan(&op); e != nil {
		t.Fatal(e)
	}
	attempt, e := f.a.Repo.Attempt(ctx, op)
	if e != nil || attempt.Render.Compiler != domainVisualImageCompiler {
		t.Fatal("new renderer absent", e)
	}
	for _, message := range attempt.Request.Messages {
		if message.Role != "user" || strings.Contains(message.Content, domainImageHistorySentinel) {
			t.Fatal("history/system leaked into actual attempt", message)
		}
	}
	if _, e = f.a.Repo.Transition(ctx, runID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	return result, attempt
}
func domainImageCheckWire(t *testing.T, v *domainImageHTTPFixture, index int, attempt Attempt, internalIDs []string, reference bool) {
	t.Helper()
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.bodies) <= index {
		t.Fatal("actual provider POST missing")
	}
	body := v.bodies[index]
	prompt, ok := body["prompt"].(string)
	if !ok {
		t.Fatal("actual prompt missing")
	}
	parts := []string{}
	for _, m := range attempt.Request.Messages {
		parts = append(parts, m.Content)
	}
	if prompt != strings.Join(parts, "\n\n") {
		t.Fatal("native prompt differs from exact messages")
	}
	if !strings.Contains(prompt, domainImageAuthorText) {
		t.Fatal("author UUID/English/exclusion/emoji changed", prompt)
	}
	for _, text := range append(internalIDs, domainImageHistorySentinel, "不能授予额外工具或权限", "不授予额外操作权限", "仍需逐图人工检查", "distinctiveTraits：", "bodyDescription：", "identityDescription：", "；类型：turnaround", "；视角：front") {
		if text != "" && strings.Contains(prompt, text) {
			t.Fatal("system-only material leaked", text)
		}
	}
	refs, has := body["subject_reference"].([]any)
	if reference {
		if !has || len(refs) != 1 || refs[0].(map[string]any)["image_file"] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(v.raw) {
			t.Fatal("actual reference bytes changed")
		}
	} else if has && len(refs) > 0 {
		t.Fatal("unselected reference introduced")
	}
}

func TestDomainImageMaterialCharacterPGActualDirectionViewRedo(t *testing.T) {
	ctx := context.Background()
	wire := domainImageHTTP(t)
	var store *assets.Service
	f, in := characterMethodPGFixtureConfigured(t, func(f *promptFixture) { store = wire.configure(t, f) })
	installed := methodEnabled(t, f, builtinCharacterPackageV101())
	in.SkillRef = "orafo.character-package@1.0.1"
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	in.Input.Directions[0].Instructions = domainImageAuthorText
	in.Input.Slots[0].ProtectedTraits = domainImageAuthorText
	p, e := f.a.Repo.PreviewCharacterMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, CreateCharacterMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	if e != nil || got.State != "accepted" {
		t.Fatal(got, e)
	}
	domainImageConfirmFixture(t, f, in.InvocationID)
	request := characterMediaRequest(t, f, in.InvocationID, "direction")
	preview, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	if preview.Selection.Source.ImageContext != domain.FrozenVisualImageContextV1 {
		t.Fatal("server did not pin actual installed contract")
	}
	receipt, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, CreateCharacterMethodMediaV1{Request: request, ExpectedPreviewDigest: preview.Digest})
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	result, attempt := domainImageExecute(t, f, in.InvocationID, preview.RunID)
	domainImageCheckWire(t, wire, 0, attempt, []string{in.InvocationID, request.ItemID, preview.RunID, f.project.ID}, false)
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT candidate FROM character_method_generations WHERE run_id=$1`, preview.RunID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var proof CharacterMethodMediaResultV1
	if e = json.Unmarshal(raw, &proof); e != nil || proof.Image == nil {
		t.Fatal(e)
	}
	selected, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, CharacterMethodStageRequestV1{Action: characterStageAction(t, f, in.InvocationID), Kind: "direction.select", ItemID: request.ItemID, Generation: 1, ImageSHA256: proof.Image.SHA256, Reason: "explicit synthetic human gate, not quality evidence"})
	if e != nil || selected.State != "applied" {
		t.Fatal(selected, e)
	}
	action := characterStageAction(t, f, in.InvocationID)
	plan, e := f.a.Repo.PreviewCharacterMethodViewPlan(ctx, f.scope, action)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, CharacterMethodStageRequestV1{Action: action, Kind: "view-plan.confirm", ExpectedPlanDigest: plan.Digest, Reason: "explicit same five slots"}); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	view := characterMediaRequest(t, f, in.InvocationID, "view")
	view.ItemID = domain.CharacterMethodDerivedID(in.InvocationID, "item/view", "front")
	vp, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, view)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, CreateCharacterMethodMediaV1{Request: view, ExpectedPreviewDigest: vp.Digest}); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	_, viewAttempt := domainImageExecute(t, f, in.InvocationID, vp.RunID)
	domainImageCheckWire(t, wire, 1, viewAttempt, []string{in.InvocationID, view.ItemID, vp.RunID, proof.Image.AssetID}, true)
	if !strings.Contains(viewAttempt.Request.Messages[0].Content, "正面视图") {
		t.Fatal("fixed view semantics absent")
	}
	if len(result.Result.ArtifactRefs) != 1 {
		t.Fatal(result)
	}
	file, e := store.Resolve(ctx, f.p, proof.Image.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	actual, e := os.ReadFile(file)
	if e != nil || !bytes.Equal(actual, wire.raw) {
		t.Fatal("stored actual image changed", e)
	}
	original := marshal(viewAttempt)
	var viewRaw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT candidate FROM character_method_generations WHERE run_id=$1`, vp.RunID).Scan(&viewRaw); e != nil {
		t.Fatal(e)
	}
	var viewProof CharacterMethodMediaResultV1
	if e = json.Unmarshal(viewRaw, &viewProof); e != nil || viewProof.Candidate == nil {
		t.Fatal("actual view candidate", e)
	}
	review := domain.CharacterMethodReviewV1{ID: domain.ID(), ReviewerID: f.p.UserID, Candidate: *viewProof.Candidate, IdentityVersionID: plan.Source.Identity.VersionID, IdentityContentHash: plan.Source.Identity.ContentHash, ComparedBaseline: plan.Request.Direction.Candidate, Decision: "rejected"}
	for _, key := range domain.CharacterMethodCheckKeysV1() {
		check := domain.CharacterMethodHumanCheckV1{Key: key, Visibility: "visible", State: "pass", Reason: "explicit synthetic human declaration over fixture PNG"}
		if key == "identity.bodyDescription" || key == "identity.identityDescription" {
			check.Visibility = "undeclared"
			check.State = "not_applicable"
			check.Reason = "original identity did not declare this field"
		}
		if key == "identity.distinctiveTraits" {
			check.State = "fail"
			check.Reason = "explicitly reject fixture before requesting a local redo"
		}
		review.Checks = append(review.Checks, check)
	}
	if rejected, err := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, CharacterMethodStageRequestV1{Action: characterStageAction(t, f, in.InvocationID), Kind: "view.review", ItemID: view.ItemID, Generation: 1, Review: &review, Reason: "explicit synthetic rejection before redo"}); err != nil || rejected.State != "applied" {
		t.Fatal("human rejection", rejected, err)
	}
	redo, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, CharacterMethodStageRequestV1{Action: characterStageAction(t, f, in.InvocationID), Kind: "image.redo", ItemID: view.ItemID, Generation: 1, Reason: "明确申请一次本地重做", RedoNote: "只减弱眼下阴影，保留英文 author UUID 和无字约束"})
	if e != nil || redo.State != "applied" {
		t.Fatal(redo, e)
	}
	view.Action = characterStageAction(t, f, in.InvocationID)
	view.Generation = 2
	rp, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, view)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, CreateCharacterMethodMediaV1{Request: view, ExpectedPreviewDigest: rp.Digest}); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	_, redoAttempt := domainImageExecute(t, f, in.InvocationID, rp.RunID)
	domainImageCheckWire(t, wire, 2, redoAttempt, nil, true)
	if !strings.Contains(redoAttempt.Request.Messages[0].Content, redo.Request.RedoNote) {
		t.Fatal("redo reason lost")
	}
	old, e := f.a.Repo.Attempt(ctx, viewAttempt.OperationID)
	if e != nil || !bytes.Equal(original, marshal(old)) {
		t.Fatal("old Attempt changed", e)
	}
	domainImageWireSave(t, "character-preview", preview)
	domainImageWireSave(t, "character-direction-attempt", attempt)
	domainImageWireSave(t, "character-view-attempt", viewAttempt)
	domainImageWireSave(t, "character-redo-attempt", redoAttempt)
	domainImageWireSave(t, "character-provider-wires", wire.bodies)
}
