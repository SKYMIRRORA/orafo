package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

func agentMediaTestDefinition(persona, modality string) creativeteam.Definition {
	d := creativeTeamTestDefinition(persona, "依据本次已保存的对象制作单个待审媒体候选，不能自行采用。")
	op, _ := creativeteam.MediaOperationFor(persona, modality)
	d.OperationIDs = append(d.OperationIDs, op)
	d.MediaLimits = &creativeteam.MediaLimits{MaxDurationSeconds: 60}
	switch modality {
	case "image":
		d.MediaLimits.MaxImages = 1
	case "speech":
		d.MediaLimits.MaxSpeechCharacters = 120
	case "video":
		d.MediaLimits.MaxVideoSeconds = 6
	}
	return d
}

func agentMediaTestIntent(scope Scope, target, persona, modality string) AgentMediaPrepareRequestV1 {
	in := AgentMediaPrepareRequestV1{SchemaVersion: 1, Kind: AgentMediaKindV1, CommandID: uuid.NewString(), RunID: uuid.NewString(), PersonaID: persona, ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, ExpectedRevision: 1, Modality: modality, Goal: "依据该对象制作一个候选，保持原件不变。"}
	switch modality {
	case "image":
		in.Size = "1024x1024"
	case "speech":
		in.Speech = &gateway.SpeechInput{Text: "这是明确批准朗读的原文。", Voice: "Cherry", Language: "Chinese"}
	case "video":
		in.Video = &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "16:9"}
	}
	return in
}

func agentMediaTestSave(t *testing.T, a *Activities, scope Scope, in AgentMediaPrepareRequestV1) AgentMediaPreparedV1 {
	t.Helper()
	binding, err := a.Repo.ResolveAgentMediaPreparation(context.Background(), scope, in)
	if err != nil {
		t.Fatal(err)
	}
	base, err := buildAgentMediaRequest(in, binding)
	if err != nil {
		t.Fatal(err)
	}
	capability, configuration, err := a.Gateway.AgentMediaConfiguration(in.Modality)
	if err != nil {
		t.Fatal(err)
	}
	binding.Model, binding.ModelConfigurationID = capability.Model, configuration
	binding.Quote, err = QuoteProvider(a.Gateway, agentMediaQuoteRequest(base))
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Repo.SaveAgentMediaPrepare(context.Background(), scope, in, base, binding)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func agentMediaTestRun(p AgentMediaPreparedV1, scope Scope) Run {
	b := p.CreateRunRequest
	scope.ObjectIDs, scope.AllowedTools, scope.AllowGeneration = []string{b.TargetObjectID}, nil, true
	return Run{ID: b.ID, SessionID: b.SessionID, Scope: scope, Goal: b.Goal, Modality: b.Modality, Mode: b.Mode, Budget: b.Budget, State: Queued, Revision: 1, PlanRevision: 1, Size: b.Size, Speech: b.Speech, Video: b.Video, ImageProvider: b.ImageProvider, ImageCapabilityID: string(b.ImageCapabilityID), ReferenceInputs: p.Binding.References, ReferenceModel: p.Binding.ReferenceModel, ReferenceConfigurationID: p.Binding.ReferenceConfigurationID, ReferenceAssetIDs: b.ReferenceAssetIDs, ExpectedBriefDigest: b.ExpectedBriefDigest, AgentMedia: &p.Binding}
}

func TestAgentMediaContractIntegrityAndPublicIntent(t *testing.T) {
	scope := Scope{WorkspaceID: uuid.NewString(), ActorID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString()}
	in := agentMediaTestIntent(scope, uuid.NewString(), "art", "image")
	d := agentMediaTestDefinition("art", "image")
	source := marshal(map[string]any{"registeredPropertiesJson": `{"ratio":0.125,"id":9007199254740993}`, "text": "实际原件"})
	binding := AgentMediaBindingV1{SchemaVersion: 1, Kind: AgentMediaKindV1, PrepareCommandID: in.CommandID, PersonaID: in.PersonaID, OperationID: "drama.media.image.create", Definition: d, DefinitionRef: creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: "art", Revision: 1, Digest: creativeteam.Digest(marshal(d))}, Source: AgentMediaSourceV1{TargetObjectID: in.TargetObjectID, Revision: 1, Data: source, Digest: dramaHash(json.RawMessage(source))}, Model: "image-01", ModelConfigurationID: strings.Repeat("a", 64), Quote: pricelist.Quote{Version: pricelist.Version, SKU: "image.01", Model: "image-01", Credits: 25}}
	binding.SourceDigest = binding.Source.Digest
	base, err := buildAgentMediaRequest(in, binding)
	if err != nil {
		t.Fatal(err)
	}
	binding.QuoteDigest = AgentMediaQuoteDigest(base, binding)
	binding.InputDigest = agentMediaInputDigest(scope, in, base, binding)
	p := AgentMediaPreparedV1{SchemaVersion: 1, Kind: AgentMediaKindV1, CommandID: in.CommandID, RunID: in.RunID, Request: in, CreateRunRequest: base, Binding: binding, InputDigest: binding.InputDigest, QuoteDigest: binding.QuoteDigest}
	if err = validateAgentMediaPrepared(scope, p); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*AgentMediaPreparedV1){
		"source": func(p *AgentMediaPreparedV1) { p.Binding.Source.Data = marshal(map[string]any{"text": "替换"}) },
		"quote":  func(p *AgentMediaPreparedV1) { p.Binding.Quote.Credits++ },
		"config": func(p *AgentMediaPreparedV1) { p.Binding.ModelConfigurationID = strings.Repeat("b", 64) },
		"reference": func(p *AgentMediaPreparedV1) {
			p.Binding.References = []FrozenReferenceInput{{AssetID: uuid.NewString()}}
		},
		"reference-model":  func(p *AgentMediaPreparedV1) { p.Binding.ReferenceModel = "other" },
		"reference-config": func(p *AgentMediaPreparedV1) { p.Binding.ReferenceConfigurationID = strings.Repeat("b", 64) },
		"brief":            func(p *AgentMediaPreparedV1) { p.Binding.ExpectedBriefDigest = strings.Repeat("b", 64) },
		"kind":             func(p *AgentMediaPreparedV1) { p.Kind = "drama-agents/v1" },
		"tool":             func(p *AgentMediaPreparedV1) { p.CreateRunRequest.SkillRef = "unapproved" },
		"steps":            func(p *AgentMediaPreparedV1) { p.CreateRunRequest.Budget.MaxSteps = 2 },
		"modality":         func(p *AgentMediaPreparedV1) { p.Request.Modality = "music" },
	} {
		t.Run(name, func(t *testing.T) {
			var changed AgentMediaPreparedV1
			if err := json.Unmarshal(marshal(p), &changed); err != nil {
				t.Fatal(err)
			}
			mutate(&changed)
			if validateAgentMediaPrepared(scope, changed) == nil {
				t.Fatal("tampered immutable contract accepted")
			}
		})
	}
	withObject := scope
	withObject.ObjectIDs = []string{in.TargetObjectID}
	if agentMediaInputDigest(withObject, in, base, binding) != binding.InputDigest {
		t.Fatal("query-only recovery lost original scope digest")
	}
	// Even an explicit forged field in the ordinary public create body cannot
	// populate the private binding. The strict decoder rejects it separately.
	var ordinary CreateRunRequest
	if err = json.Unmarshal([]byte(`{"agentMedia":{"kind":"agent_media/v1"}}`), &ordinary); err == nil || ordinary.AgentMedia != nil {
		t.Fatal("public Run body did not reject private authority", err)
	}
}

func TestAgentMediaPGPrepareIdentityScopeAndExactSource(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("真正来源，不以制作要求替代。")
	scope := Scope{WorkspaceID: principal.WorkspaceID, ActorID: principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}}
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "image-01", APIKey: "isolated-no-dispatch", AllowHTTP: true}, ImageProtocol: "minimax"}
	creativeTeamTestPublish(t, store, principal, agentMediaTestDefinition("art", "image"), 0, 0)
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties='{"ratio":0.125,"preciseId":9007199254740993}'::jsonb WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	var registered []byte
	if err := store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, target).Scan(&registered); err != nil {
		t.Fatal(err)
	}
	in := agentMediaTestIntent(scope, target, "art", "image")
	p := agentMediaTestSave(t, a, scope, in)
	var frozen struct {
		Properties string `json:"registeredPropertiesJson"`
	}
	if err := json.Unmarshal(p.Binding.Source.Data, &frozen); err != nil || frozen.Properties != string(registered) || !strings.Contains(frozen.Properties, "9007199254740993") {
		t.Fatal("source numeric bytes lost", err)
	}
	queryScope := scope
	queryScope.ObjectIDs = nil
	fresh := NewRepository(store.Pool)
	recovered, err := fresh.AgentMediaPrepared(ctx, queryScope, in.CommandID)
	if err != nil || recovered.RunID != in.RunID || recovered.InputDigest != p.InputDigest || recovered.CreateRunRequest.AgentMedia == nil {
		t.Fatal("original prepare did not survive repository rebuild/query scope", recovered.RunID, err)
	}
	wrong := queryScope
	wrong.ActorID = uuid.NewString()
	if _, err := fresh.AgentMediaPrepared(ctx, wrong, in.CommandID); err == nil {
		t.Fatal("cross-author read allowed")
	}
	changedIntent := in
	changedIntent.Goal += "不同意图"
	if _, err := fresh.SaveAgentMediaPrepare(ctx, scope, changedIntent, p.CreateRunRequest, p.Binding); err == nil {
		t.Fatal("same prepare ID replaced intent")
	}
	changedBinding := p.Binding
	changedBinding.ModelConfigurationID = strings.Repeat("b", 64)
	same, err := fresh.SaveAgentMediaPrepare(ctx, scope, in, p.CreateRunRequest, changedBinding)
	if err != nil || same.InputDigest != p.InputDigest || same.Binding.ModelConfigurationID != p.Binding.ModelConfigurationID {
		t.Fatal("same intent did not recover original model snapshot", err)
	}
	legacy := in
	legacy.CommandID, legacy.RunID = uuid.NewString(), uuid.NewString()
	if _, err := store.Pool.Exec(ctx, `INSERT INTO drama_agent_prepares(command_id,actor_id,workspace_id,project_id,branch_id,request_hash,request,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, legacy.CommandID, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, strings.Repeat("a", 64), []byte(`{"schemaVersion":1,"taskType":"episode.draft"}`), []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.SaveAgentMediaPrepare(ctx, scope, legacy, p.CreateRunRequest, p.Binding); err == nil || !strings.Contains(err.Error(), "AGENT_MEDIA_IDEMPOTENCY_CONFLICT") {
		t.Fatal("old text prepare identity was reinterpreted as media", err)
	}
	run := agentMediaTestRun(p, queryScope)
	for name, mutate := range map[string]func(*Run){
		"reference":        func(r *Run) { r.ReferenceInputs = []FrozenReferenceInput{{AssetID: uuid.NewString()}} },
		"reference-model":  func(r *Run) { r.ReferenceModel = "changed" },
		"reference-config": func(r *Run) { r.ReferenceConfigurationID = strings.Repeat("b", 64) },
		"brief":            func(r *Run) { r.ExpectedBriefDigest = strings.Repeat("b", 64) },
		"tool":             func(r *Run) { r.Scope.AllowedTools = []string{"skill.load"} },
		"goal":             func(r *Run) { r.Goal += "changed" },
	} {
		t.Run(name, func(t *testing.T) {
			var changed Run
			if err := json.Unmarshal(marshal(run), &changed); err != nil {
				t.Fatal(err)
			}
			mutate(&changed)
			if err := fresh.CheckAgentMediaRun(ctx, changed); err == nil {
				t.Fatal("mutated Run accepted")
			}
		})
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=jsonb_set(properties,'{ratio}','0.126'::jsonb) WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Create(ctx, run); err == nil {
		t.Fatal("source metadata change admitted original prepare")
	}
	var runs, attempts int
	if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&runs, &attempts); err != nil || runs != 0 || attempts != 0 {
		t.Fatal("rejected source created work", runs, attempts, err)
	}
}

func agentMediaTestFiles(t *testing.T) ([]byte, []byte, []byte) {
	t.Helper()
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 32, 24))); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(t.TempDir(), "local-original.mp4")
	cmd := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-v", "error", "-f", "lavfi", "-i", "color=c=0x287c6d:s=320x180:r=10:d=4", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-t", "4", "-movflags", "+faststart", video)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("required local MP4 fixture: %v %s", err, out)
	}
	mp4, err := os.ReadFile(video)
	if err != nil {
		t.Fatal(err)
	}
	return pngBytes.Bytes(), mediaTestWAV(), mp4
}

// These are synthetic provider files, not a claim of artistic/model quality.
// All three run through a real HTTP provider attempt, durable Runtime and the
// original file Sink/Take registration; AV is fully decoded after reload.
func TestAgentMediaPGThreeModalitiesArchiveAndOriginalReplay(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	pngData, wavData, mp4Data := agentMediaTestFiles(t)
	var posts, downloads atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			switch r.URL.Path {
			case "/image":
				json.NewEncoder(w).Encode(map[string]any{"id": "original-agent-image", "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(pngData)}}, "base_resp": map[string]any{"status_code": 0}})
			case "/speech/api/v1/services/aigc/multimodal-generation/generation":
				if input, _ := body["input"].(map[string]any); input["text"] != "这是明确批准朗读的原文。" {
					t.Error("speech text was rewritten by role instructions", body)
				}
				json.NewEncoder(w).Encode(map[string]any{"request_id": "original-agent-tts", "output": map[string]any{"audio": map[string]any{"url": server.URL + "/original.wav"}}})
			case "/v2/video_generation":
				json.NewEncoder(w).Encode(map[string]any{"task_id": "original-agent-video"})
			default:
				t.Error("unexpected creation path", r.URL.Path)
				http.NotFound(w, r)
			}
			return
		}
		switch r.URL.Path {
		case "/v2/query/video_generation", "/v2/query/video_generation/original-agent-video":
			json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "original-agent-video", "status": "succeeded", "content": map[string]any{"url": server.URL + "/original.mp4"}, "usage": map[string]any{"output_seconds": 4}}})
		case "/original.wav":
			downloads.Add(1)
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(wavData)
		case "/original.mp4":
			downloads.Add(1)
			w.Header().Set("Content-Type", "video/mp4")
			w.Write(mp4Data)
		default:
			t.Error("unexpected recovery path", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL + "/image", Model: "image-01", APIKey: "loopback-only", AllowHTTP: true}, ImageProtocol: "minimax", Speech: gateway.Channel{Endpoint: server.URL + "/speech", Model: "qwen3-tts-flash", APIKey: "loopback-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Video: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-H3", APIKey: "loopback-only", AllowHTTP: true}, VideoProtocol: "minimax", Client: server.Client(), DownloadClient: server.Client(), PollInterval: time.Millisecond}
	for _, c := range []struct {
		persona, modality string
		raw               []byte
	}{{"art", "image", pngData}, {"sound", "speech", wavData}, {"shot_execution", "video", mp4Data}} {
		t.Run(c.modality, func(t *testing.T) {
			target := create("真实对象资料：海边的灯塔。")
			scope := Scope{WorkspaceID: principal.WorkspaceID, ActorID: principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}}
			ref := creativeTeamTestPublish(t, store, principal, agentMediaTestDefinition(c.persona, c.modality), 0, 0)
			in := agentMediaTestIntent(scope, target, c.persona, c.modality)
			p := agentMediaTestSave(t, a, scope, in)
			run := agentMediaTestRun(p, scope)
			if err := a.Repo.Create(ctx, run); err != nil {
				t.Fatal(err)
			}
			persisted, err := a.Repo.Get(ctx, run.ID)
			if err != nil || persisted.AgentMedia == nil || persisted.AgentMedia.InputDigest != p.InputDigest || !dramaJSONEqual(marshal(persisted.AgentMedia), marshal(run.AgentMedia)) {
				t.Fatal("private media binding was lost on durable Run reload", err)
			}
			var outboxes int
			if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE run_id=$1 AND kind='start'`, run.ID).Scan(&outboxes); err != nil || outboxes != 1 {
				t.Fatal("media bypassed original transactional outbox", outboxes, err)
			}
			if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			before := posts.Load()
			result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || result.Outcome != "completed" || len(result.Result.ArtifactRefs) != 1 || posts.Load() != before+1 {
				t.Fatal("real media chain did not archive", result, err, posts.Load()-before)
			}
			var asset, hash string
			var selected bool
			if err := store.Pool.QueryRow(ctx, `SELECT asset_id::text,selected FROM takes WHERE id::text=$1`, strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")).Scan(&asset, &selected); err != nil || selected {
				t.Fatal("missing candidate or automatic adoption", selected, err)
			}
			if err := store.Pool.QueryRow(ctx, `SELECT sha256 FROM assets WHERE id=$1`, asset).Scan(&hash); err != nil || hash != fmt.Sprintf("%x", sha256.Sum256(c.raw)) {
				t.Fatal("original file hash changed", hash, err)
			}
			reloaded, err := a.LoadAsset(ctx, scope, asset)
			if err != nil || !bytes.Equal(reloaded, c.raw) {
				t.Fatal("durable original bytes missing", err)
			}
			file := filepath.Join(t.TempDir(), "reloaded."+map[string]string{"image": "png", "speech": "wav", "video": "mp4"}[c.modality])
			if err := os.WriteFile(file, reloaded, 0600); err != nil {
				t.Fatal(err)
			}
			if c.modality == "image" {
				if _, err := png.Decode(bytes.NewReader(reloaded)); err != nil {
					t.Fatal(err)
				}
			} else {
				kind := "audio"
				if c.modality == "video" {
					kind = "video"
				}
				if len(longVideoDecode(t, file, kind)) == 0 {
					t.Fatal("empty full decoded original")
				}
			}
			attempt, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil || attempt.Status != "succeeded" {
				t.Fatal("original attempt not settled", attempt.Status, err)
			}
			if c.modality != "image" && attempt.Result.ProviderRequestID == "" {
				t.Fatal("provider original ticket missing")
			}
			service := personalTestService(t, a, principal)
			service.SetDramaDeveloperAuthorize(func(*http.Request) error { return nil })
			response := personalHTTP(t, service, "GET", "/developer-agent-media/v1/runs/"+run.ID+"?projectId="+project.ID+"&branchId="+project.BranchID, nil, "")
			var view struct {
				Files []AgentMediaFileV1 `json:"files"`
				Run   struct {
					AgentMedia struct {
						InputDigest string `json:"inputDigest"`
					} `json:"agentMedia"`
				} `json:"run"`
			}
			if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &view) != nil || len(view.Files) != 1 || view.Files[0].AssetID != asset || view.Files[0].SHA256 != hash || view.Files[0].Size != int64(len(c.raw)) || view.Files[0].URL != "/api/v1/assets/"+asset+"/file" || view.Run.AgentMedia.InputDigest != p.InputDigest {
				t.Fatal("original candidate metadata/file GET missing", response.Code, response.Body.String())
			}
			if c.modality != "image" && view.Files[0].DurationMS < 1 {
				t.Fatal("actual decoded media duration missing")
			}
			if _, err = store.ActCreativeTeamDocument(ctx, principal, ref.Kind, ref.ID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
				t.Fatal(err)
			}
			fresh := *a
			fresh.Repo = NewRepository(store.Pool)
			replay, err := fresh.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || replay.Outcome != "completed" || posts.Load() != before+1 || !reflect.DeepEqual(replay.Result.ArtifactRefs, result.Result.ArtifactRefs) {
				t.Fatal("disabled settled replay changed original or dispatched again", replay, err, posts.Load()-before)
			}
			var attempts, takes int
			if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM takes WHERE entity_id=$2)`, run.ID, target).Scan(&attempts, &takes); err != nil || attempts != 1 || takes != 1 {
				t.Fatal("recovery allocated replacement identity", attempts, takes, err)
			}
		})
	}
	if posts.Load() != 3 || downloads.Load() != 2 {
		t.Fatal("unexpected provider operations", posts.Load(), downloads.Load())
	}
}

type agentMediaTestMeter struct {
	revoke                              func()
	admitted, reserved, released, ended int
	actual                              int64
}

func (m *agentMediaTestMeter) AdmitProvider(context.Context, string, string, string) error {
	m.admitted++
	return nil
}
func (m *agentMediaTestMeter) ReserveProvider(_ context.Context, _, _ string, quote pricelist.Quote) error {
	if quote.Version != pricelist.Version || quote.Model != "image-01" || quote.Credits != 25 {
		return fmt.Errorf("unexpected actual quote: %+v", quote)
	}
	m.reserved++
	if m.revoke != nil {
		m.revoke()
	}
	return nil
}
func (m *agentMediaTestMeter) FinishProvider(_ context.Context, _, _, outcome string, actual int64) error {
	m.actual = actual
	if outcome == "released" {
		m.released++
	}
	return nil
}
func (m *agentMediaTestMeter) EndProvider(context.Context, string, string, string) error {
	m.ended++
	return nil
}

func TestAgentMediaSettlementRetainsOriginalFrozenQuote(t *testing.T) {
	meter := &agentMediaTestMeter{}
	a := Activities{Gateway: &gateway.Gateway{Image: gateway.Channel{Model: "new-unpriced-model"}}, Meter: meter}
	run := Run{Scope: Scope{WorkspaceID: uuid.NewString()}, AgentMedia: &AgentMediaBindingV1{Quote: pricelist.Quote{Version: pricelist.Version, SKU: "image.01", Model: "image-01", Credits: 25}}}
	// Original ticket recovery settles the price already confirmed/reserved,
	// independently of a later model/catalog that cannot produce a new quote.
	a.finishMeter(context.Background(), run, gateway.Request{OperationID: "original-held-media", Modality: "image", Count: 1}, gateway.Result{Outcome: "confirmed_succeeded"}, nil)
	if meter.actual != 25 || meter.ended != 1 {
		t.Fatal("original media hold was repriced during recovery", meter.actual, meter.ended)
	}
}

func TestAgentMediaPGFrozenInputsNeverRewriteOriginal(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("固定原文不允许被普通排队输入替换")
	scope := Scope{WorkspaceID: principal.WorkspaceID, ActorID: principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}}
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "image-01", APIKey: "isolated-no-dispatch", AllowHTTP: true}, ImageProtocol: "minimax"}
	creativeTeamTestPublish(t, store, principal, agentMediaTestDefinition("art", "image"), 0, 0)
	p := agentMediaTestSave(t, a, scope, agentMediaTestIntent(scope, target, "art", "image"))
	run := agentMediaTestRun(p, scope)
	if err := a.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"steer", "material"} {
		if _, err := a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: kind, Text: "未批准替换内容", ExpectedPlanRevision: 1}); err == nil || !strings.Contains(err.Error(), "MEDIA_INPUT_IMMUTABLE") {
			t.Fatal("ordinary input modified frozen media", kind, err)
		}
		id := uuid.NewString()
		// Simulate an already queued legacy/stale receipt. Application must
		// reject it too, rather than relying only on the current HTTP guard.
		if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,$3,$4,1)`, id, run.ID, kind, "已经排队的未批准输入"); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Repo.ApplyInputs(ctx, run.ID); err != nil {
			t.Fatal(err)
		}
		receipt, err := a.Repo.Input(ctx, id)
		if err != nil || receipt.Receipt != "rejected" || receipt.AppliedAt == nil {
			t.Fatal("queued mutation not explicitly rejected", receipt, err)
		}
	}
	current, err := a.Repo.Get(ctx, run.ID)
	if err != nil || current.AgentMedia == nil || current.AgentMedia.InputDigest != p.InputDigest || current.Goal != p.CreateRunRequest.Goal || current.PlanRevision != 1 || !dramaJSONEqual(marshal(current.AgentMedia), marshal(p.Binding)) {
		t.Fatal("frozen original changed after rejected inputs", err)
	}
	var attempts int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatal("mutation check created provider work", attempts, err)
	}
}

func TestAgentMediaPGMeterFinalGuardsNeverDispatch(t *testing.T) {
	for _, scenario := range []string{"definition-disabled", "source-changed", "developer-revoked", "membership-revoked", "provider-account-changed", "developer-callback-missing"} {
		t.Run(scenario, func(t *testing.T) {
			a, store, principal, project, create := productionFixture(t)
			ctx := context.Background()
			target := create("发往图片通道之前须再次核对的真实资料")
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); http.Error(w, "must not dispatch", 500) }))
			defer provider.Close()
			a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: provider.URL, Model: "image-01", APIKey: "loopback-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: provider.Client()}
			scope := Scope{WorkspaceID: principal.WorkspaceID, ActorID: principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}}
			ref := creativeTeamTestPublish(t, store, principal, agentMediaTestDefinition("art", "image"), 0, 0)
			p := agentMediaTestSave(t, a, scope, agentMediaTestIntent(scope, target, "art", "image"))
			run := agentMediaTestRun(p, scope)
			if err := a.Repo.Create(ctx, run); err != nil {
				t.Fatal(err)
			}
			if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			var developerAllowed atomic.Bool
			developerAllowed.Store(true)
			a.DramaDeveloperAuthorize = func(c context.Context, ws, actor, project string) error {
				if !developerAllowed.Load() {
					return &RuntimeError{"AUTH_REVOKED", "isolated current developer grant revoked"}
				}
				return professionalSyntheticDeveloper(principal)(c, ws, actor, project)
			}
			meter := &agentMediaTestMeter{revoke: func() {
				switch scenario {
				case "definition-disabled":
					if _, err := store.ActCreativeTeamDocument(ctx, principal, ref.Kind, ref.ID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
						t.Fatal(err)
					}
				case "source-changed":
					if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties='{"ratio":0.125,"preciseId":9007199254740993}'::jsonb WHERE id=$1`, target); err != nil {
						t.Fatal(err)
					}
				case "developer-revoked":
					developerAllowed.Store(false)
				case "membership-revoked":
					if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='reviewer' WHERE workspace_id=$1 AND user_id=$2`, principal.WorkspaceID, principal.UserID); err != nil {
						t.Fatal(err)
					}
				case "provider-account-changed":
					a.Gateway.Image.APIKey = "different-synthetic-account"
				}
			}}
			a.Meter = meter
			if scenario == "developer-callback-missing" {
				a.DramaDeveloperAuthorize = nil
			}
			result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || result.Outcome != "failed" || calls.Load() != 0 {
				t.Fatal("final local gate did not fail closed", result, err, calls.Load())
			}
			attempt, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
				t.Fatal("gate denial lost original not-dispatched receipt", attempt, err)
			}
			wantCode := map[string]string{"definition-disabled": "GENERATION_NOT_ADMITTED", "source-changed": "AGENT_MEDIA_SOURCE_CHANGED", "developer-revoked": "AUTH_REVOKED", "membership-revoked": "AUTH_REVOKED", "provider-account-changed": "AGENT_MEDIA_CONFIGURATION_CONFLICT", "developer-callback-missing": "AUTH_REVOKED"}[scenario]
			if attempt.Error.Code != wantCode {
				t.Fatalf("wrong gate reached: want %s got %+v", wantCode, attempt.Error)
			}
			if scenario == "developer-callback-missing" {
				if meter.admitted != 0 || meter.reserved != 0 {
					t.Fatal("missing developer callback reached billing", meter)
				}
			} else if meter.admitted != 1 || meter.reserved != 1 || meter.released != 1 || meter.ended != 1 {
				t.Fatal("post-Meter gate not actually exercised with an actual priced request", meter)
			}
			if scenario == "developer-revoked" && developerAllowed.Load() {
				t.Fatal("developer test did not revoke grant")
			}
			if scenario == "definition-disabled" {
				var enabled bool
				if err := store.Pool.QueryRow(ctx, `SELECT enabled FROM creative_team_documents WHERE workspace_id=$1 AND kind='definition' AND key='art'`, principal.WorkspaceID).Scan(&enabled); err != nil || enabled {
					t.Fatal("stop callback did not disable definition", enabled, err)
				}
			}
			var takes int
			if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1`, target).Scan(&takes); err != nil || takes != 0 {
				t.Fatal("not-dispatched request created a candidate", takes, err)
			}
		})
	}
}

func TestAgentMediaPGUnknownOriginalAndPendingTicketReadOnlyRecovery(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	var imagePosts, speechPosts, gets atomic.Int32
	var ready atomic.Bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/image" {
			imagePosts.Add(1)
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			c.Close()
			return
		}
		if r.Method == "POST" && r.URL.Path == "/speech/api/v1/services/aigc/multimodal-generation/generation" {
			speechPosts.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"request_id": "agent-original-pending", "output": map[string]any{"audio": map[string]any{"url": server.URL + "/original.wav?private=fixture"}}})
			return
		}
		if r.Method == "GET" && r.URL.Path == "/original.wav" {
			gets.Add(1)
			if !ready.Load() {
				w.WriteHeader(503)
				return
			}
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(mediaTestWAV())
			return
		}
		t.Error("unexpected original recovery request", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL + "/image", Model: "image-01", APIKey: "loopback-only", AllowHTTP: true}, ImageProtocol: "minimax", Speech: gateway.Channel{Endpoint: server.URL + "/speech", Model: "qwen3-tts-flash", APIKey: "loopback-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: server.Client(), DownloadClient: server.Client()}
	for _, c := range []struct{ persona, modality string }{{"art", "image"}, {"sound", "speech"}} {
		t.Run(c.modality, func(t *testing.T) {
			target := create("原身份恢复不授权再制作")
			ready.Store(false)
			scope := Scope{WorkspaceID: principal.WorkspaceID, ActorID: principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}}
			ref := creativeTeamTestPublish(t, store, principal, agentMediaTestDefinition(c.persona, c.modality), 0, 0)
			p := agentMediaTestSave(t, a, scope, agentMediaTestIntent(scope, target, c.persona, c.modality))
			run := agentMediaTestRun(p, scope)
			if err := a.Repo.Create(ctx, run); err != nil {
				t.Fatal(err)
			}
			if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			first, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			want := "unknown_outcome"
			if c.modality == "speech" {
				want = "requires_input"
			}
			if err != nil || first.Outcome != want {
				t.Fatal("expected original unknown/pending", first, err)
			}
			before, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil {
				t.Fatal(err)
			}
			if c.modality == "speech" && (before.Status != "accepted_pending" || before.Result.ProviderJob == nil) {
				t.Fatal("original provider ticket was not persisted")
			}
			if _, err = store.ActCreativeTeamDocument(ctx, principal, ref.Kind, ref.ID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
				t.Fatal(err)
			}
			fresh := *a
			fresh.Repo = NewRepository(store.Pool)
			ready.Store(true)
			replay, err := fresh.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if c.modality == "image" {
				if err != nil || replay.Outcome != "unknown_outcome" || imagePosts.Load() != 1 {
					t.Fatal("unknown original resent after role stop", replay, err, imagePosts.Load())
				}
				after, e := fresh.Repo.Attempt(ctx, before.OperationID)
				if e != nil || !reflect.DeepEqual(before, after) {
					t.Fatal("original unknown receipt changed", e)
				}
			} else {
				if err != nil || replay.Outcome != "completed" || speechPosts.Load() != 1 || gets.Load() != 2 || len(replay.Result.ArtifactRefs) != 1 {
					t.Fatal("pending ticket did not recover with GET only", replay, err, speechPosts.Load(), gets.Load())
				}
			}
			var attempts int
			if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); err != nil || attempts != 1 {
				t.Fatal("recovery allocated another operation", attempts, err)
			}
		})
	}
}

func TestAgentMediaPGReferenceChangesAfterMeterNeverDispatch(t *testing.T) {
	for _, scenario := range []string{"actual-reference", "reference-deleted", "current-take-changed", "brief-changed"} {
		t.Run(scenario, func(t *testing.T) {
			f := newRefRuntimeFixture(t, "current")
			ctx := context.Background()
			f.a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(f.p)
			f.svc.SetDramaDeveloperAuthorize(func(*http.Request) error { return nil })
			creativeTeamTestPublish(t, f.s, f.p, agentMediaTestDefinition("art", "image"), 0, 0)
			original := f.request(t)
			scope := Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{f.target}}
			in := agentMediaTestIntent(scope, f.target, "art", "image")
			if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.target).Scan(&in.ExpectedRevision); err != nil {
				t.Fatal(err)
			}
			in.ReferenceInputs, in.ExpectedReferenceModel, in.ExpectedBriefDigest = original.ReferenceInputs, original.ExpectedReferenceModel, original.ExpectedBriefDigest
			response := personalHTTP(t, f.svc, "POST", "/developer-agent-media/v1/prepare", in, "")
			if response.Code != 201 {
				t.Fatal("reference prepare failed", response.Code, response.Body.String())
			}
			p, err := f.a.Repo.AgentMediaPrepared(ctx, scope, in.CommandID)
			if err != nil || len(p.Binding.References) != 1 || p.Binding.References[0].TakeID != f.take || p.Binding.ReferenceModel != "image-01" || p.Binding.ExpectedBriefDigest != in.ExpectedBriefDigest {
				t.Fatal("actual reference preparation did not freeze original identity", err)
			}
			path := "/developer-agent-media/v1/admit?projectId=" + f.project.ID + "&branchId=" + f.project.BranchID
			response = personalHTTP(t, f.svc, "POST", path, AgentMediaAdmitRequestV1{PrepareCommandID: in.CommandID, InputDigest: p.InputDigest, QuoteDigest: p.QuoteDigest}, "")
			if response.Code != 202 {
				t.Fatal("reference admission failed", response.Code, response.Body.String())
			}
			run, err := f.a.Repo.Get(ctx, in.RunID)
			if err != nil || run.AgentMedia == nil || run.AgentMedia.InputDigest != p.InputDigest || !reflect.DeepEqual(run.ReferenceInputs, p.Binding.References) {
				t.Fatal("loaded original reference/media identity lost", err)
			}
			if _, err = f.a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			meter := &agentMediaTestMeter{revoke: func() {
				switch scenario {
				case "reference-deleted":
					f.command(t, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1})
				case "current-take-changed":
					f.selectTake(t, f.newTake(t))
				case "brief-changed":
					var id string
					var revision int64
					if err := f.s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM briefs WHERE project_id=$1 AND branch_id=$2`, f.project.ID, f.project.BranchID).Scan(&id, &revision); err != nil {
						t.Fatal(err)
					}
					document := run.Brief.Document
					document.Goal += "已明确更新的需求"
					f.command(t, "brief.updateDocument", domain.Row{"id": id, "document": document, "source": "isolated user update during Meter"}, map[string]int64{id: revision})
				}
			}}
			f.a.Meter = meter
			result, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if scenario == "actual-reference" {
				if err != nil || result.Outcome != "completed" || f.calls.Load() != 1 || meter.admitted != 1 || meter.reserved != 1 || meter.released != 0 || meter.ended != 1 || len(result.Result.ArtifactRefs) != 1 {
					t.Fatal("actual reference bytes did not traverse confirmed media Run", result, err, f.calls.Load(), meter)
				}
				var asset string
				if err := f.s.Pool.QueryRow(ctx, `SELECT asset_id::text FROM takes WHERE id::text=$1 AND NOT selected`, strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")).Scan(&asset); err != nil {
					t.Fatal(err)
				}
				actual, err := f.a.LoadAsset(ctx, scope, asset)
				if err != nil || !bytes.Equal(actual, f.raw) {
					t.Fatal("reference result file original was lost", err)
				}
				return
			}
			if err != nil || result.Outcome != "failed" || f.calls.Load() != 0 || meter.admitted != 1 || meter.reserved != 1 || meter.released != 1 || meter.ended != 1 {
				t.Fatal("changed current reference reached provider or missed actual Meter gate", result, err, f.calls.Load(), meter)
			}
			attempt, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Code != "BRIEF_REVISION_CONFLICT" || attempt.Error.Certainty != "not_dispatched" {
				t.Fatal("current reference did not retain exact original gate receipt", attempt, err)
			}
		})
	}
}

func TestAgentMediaPGFirstFrameOriginalBytesAndFileArchive(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	ctx := context.Background()
	f.a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(f.p)
	f.svc.SetDramaDeveloperAuthorize(func(*http.Request) error { return nil })
	var raw []byte
	if err := f.s.Pool.QueryRow(ctx, `SELECT spec FROM reference_bindings WHERE id=$1`, f.binding).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var spec domain.ReferenceSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	spec.Role = "firstFrame"
	var revision int64
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.source).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	f.command(t, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 1, f.source: revision})
	_, _, mp4 := agentMediaTestFiles(t)
	var posts, gets atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			content, ok := body["content"].([]any)
			if !ok || len(content) != 2 {
				t.Error("expected text and original first frame", body)
			} else {
				ref := content[1].(map[string]any)
				if ref["role"] != "first_frame" || ref["image_url"].(map[string]any)["url"] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(f.raw) {
					t.Error("original first-frame bytes or role changed")
				}
			}
			if body["ratio"] != "adaptive" || body["duration"] != float64(4) || body["resolution"] != "768P" || body["generate_audio"] != nil {
				t.Error("frozen first-frame parameters changed", body)
			}
			json.NewEncoder(w).Encode(map[string]any{"task_id": "agent-first-frame-original"})
			return
		}
		gets.Add(1)
		if strings.HasPrefix(r.URL.Path, "/v2/query/") {
			json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "agent-first-frame-original", "status": "succeeded", "content": map[string]any{"url": server.URL + "/original.mp4"}, "usage": map[string]any{"output_seconds": 4}}})
			return
		}
		if r.URL.Path == "/original.mp4" {
			w.Header().Set("Content-Type", "video/mp4")
			w.Write(mp4)
			return
		}
		t.Error("unexpected first frame read", r.URL.Path)
		http.NotFound(w, r)
	}))
	defer server.Close()
	f.a.Gateway.Video = gateway.Channel{Endpoint: server.URL, Model: "MiniMax-H3", APIKey: "isolated-loopback", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	f.a.Gateway.Client = server.Client()
	f.a.Gateway.DownloadClient = server.Client()
	f.a.Gateway.PollInterval = time.Millisecond
	creativeTeamTestPublish(t, f.s, f.p, agentMediaTestDefinition("shot_execution", "video"), 0, 0)
	scope := Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{f.target}}
	in := agentMediaTestIntent(scope, f.target, "shot_execution", "video")
	request := f.request(t)
	in.ReferenceInputs = request.ReferenceInputs
	in.ReferenceInputs[0].ExpectedRevision = 2
	in.ExpectedBriefDigest, in.ExpectedReferenceModel = request.ExpectedBriefDigest, "MiniMax-H3"
	in.Video.Ratio = "adaptive"
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.target).Scan(&in.ExpectedRevision); err != nil {
		t.Fatal(err)
	}
	response := personalHTTP(t, f.svc, "POST", "/developer-agent-media/v1/prepare", in, "")
	if response.Code != 201 {
		t.Fatal("first-frame prepare failed", response.Code, response.Body.String())
	}
	p, err := f.a.Repo.AgentMediaPrepared(ctx, scope, in.CommandID)
	if err != nil || len(p.Binding.References) != 1 || p.Binding.References[0].Role != "firstFrame" || p.Binding.References[0].SHA256 != imageHash(f.raw) || p.Binding.ReferenceModel != "MiniMax-H3" {
		t.Fatal("first-frame binding incomplete", err)
	}
	path := "/developer-agent-media/v1/admit?projectId=" + f.project.ID + "&branchId=" + f.project.BranchID
	response = personalHTTP(t, f.svc, "POST", path, AgentMediaAdmitRequestV1{PrepareCommandID: in.CommandID, InputDigest: p.InputDigest, QuoteDigest: p.QuoteDigest}, "")
	if response.Code != 202 {
		t.Fatal("first-frame admit failed", response.Code, response.Body.String())
	}
	run, err := f.a.Repo.Get(ctx, in.RunID)
	if err != nil || run.AgentMedia == nil || run.AgentMedia.InputDigest != p.InputDigest || !reflect.DeepEqual(run.ReferenceInputs, p.Binding.References) {
		t.Fatal("first-frame Run identity lost", err)
	}
	if _, err = f.a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || result.Outcome != "completed" || posts.Load() != 1 || gets.Load() != 2 || len(result.Result.ArtifactRefs) != 1 {
		t.Fatal("actual first-frame Run failed", result, err, posts.Load(), gets.Load())
	}
	var asset, hash string
	var selected bool
	if err := f.s.Pool.QueryRow(ctx, `SELECT a.id::text,a.sha256,t.selected FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1`, strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")).Scan(&asset, &hash, &selected); err != nil || selected || hash != imageHash(mp4) {
		t.Fatal("first-frame candidate bytes changed or auto-adopted", err)
	}
	actual, err := f.a.LoadAsset(ctx, scope, asset)
	if err != nil || !bytes.Equal(actual, mp4) {
		t.Fatal("first-frame original archive lost", err)
	}
	file := filepath.Join(t.TempDir(), "first-frame-reloaded.mp4")
	if err := os.WriteFile(file, actual, 0600); err != nil {
		t.Fatal(err)
	}
	if len(longVideoDecode(t, file, "video")) == 0 {
		t.Fatal("empty first-frame full decode")
	}
	fresh := *f.a
	fresh.Repo = NewRepository(f.s.Pool)
	if replay, err := fresh.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || replay.Outcome != "completed" || posts.Load() != 1 || gets.Load() != 2 {
		t.Fatal("first-frame replay sent or downloaded again", replay, err)
	}
}
