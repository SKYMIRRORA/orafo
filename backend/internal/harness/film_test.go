package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// A real project, outline command and source resolver. Only the precursor
// model suggestion is a typed test fixture; no paid provider is involved.
func filmFixture(t *testing.T) (*Service, *Activities, *data.Store, data.Principal, Scope, CreateFilmRunRequest) {
	t.Helper()
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	a.Repo.ConfigureStoryOutlineStore()
	a.Repo.ConfigureFilmStore()
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID}
	brief, err := a.Repo.StoryOutlineContext(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	input := domain.StoryOutlineInput{SchemaVersion: 1, RunID: domain.ID(), SessionID: domain.ID(), BranchID: project.BranchID, Idea: "一次钟表修复", BriefID: brief.Brief.BriefID, BriefRevision: brief.Brief.Revision, BriefDigest: brief.BriefDigest, ReadReferences: []string{}, Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 120}}
	digest, err := domain.StoryOutlineInputDigest(input)
	if err != nil {
		t.Fatal(err)
	}
	var suggestion domain.StoryOutlineSuggestion
	if err = json.Unmarshal([]byte(storyCall().Function.Arguments), &suggestion); err != nil {
		t.Fatal(err)
	}
	proposal := domain.StoryOutlineProposal{SchemaVersion: 1, ID: domain.ID(), RunID: input.RunID, InputDigest: digest, Suggestion: suggestion}
	ctx = data.WithStoryOutlineProposalResolver(ctx, func(context.Context, pgx.Tx, data.Principal, string, string, data.StoryOutlineProposalRef) (data.StoryOutlineResolvedProposal, error) {
		return data.StoryOutlineResolvedProposal{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, Input: input, Proposal: proposal}, nil
	})
	outline := domain.StoryOutlineRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: project.BranchID, Proposal: domain.StoryOutlineProposalRef{RunID: input.RunID, ProposalID: proposal.ID}, Draft: domain.StoryOutlineDraft{Revision: 1, Suggestion: suggestion, SelectedSceneKeys: []string{"scene-a"}, SelectedShotKeys: []string{"shot-a"}}}
	preview, err := s.PreviewStoryOutline(ctx, p, project.ID, outline)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Execute(ctx, p, domain.Command{CommandID: outline.CommandID, SchemaVersion: 1, Type: domain.StoryOutlineApply, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: preview.CommandScope, ExpectedRevisions: preview.ExpectedRevisions, Payload: marshal(domain.StoryOutlineApplyPayload{Request: outline, Plan: preview.Plan}), CorrelationID: domain.ID()})
	if err != nil {
		t.Fatal(err)
	}
	shot := ""
	for _, e := range preview.Plan.Entities {
		if e.Type == "shot" {
			shot = e.ID
		}
	}
	if shot == "" {
		t.Fatal("missing actual story shot")
	}
	in := CreateFilmRunRequest{SchemaVersion: 1, RunID: domain.ID(), SessionID: domain.ID(), BranchID: project.BranchID, Source: domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: preview.Plan.ScriptDocumentID, ScriptRevision: 1, OriginOutlineCommandID: outline.CommandID, Shot: &domain.FilmEntityRefV1{EntityID: shot, Revision: 1}}, Generation: FilmGenerationV1{Kind: "shot-image", Prompt: "手掌擦去钟面水汽。😀\n只制作这一个镜头", Size: "1024x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 120}}
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "synthetic-image", APIKey: "synthetic-not-a-real-key", AllowHTTP: true}}
	svc := NewService(s.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	svc.SetAssetLoader(a.LoadAsset)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, w, u, project string) error {
		return s.CheckProject(c, data.Principal{WorkspaceID: w, UserID: u}, project)
	})
	return svc, a, s, p, scope, in
}

func filmCurrentSource(t *testing.T, s *data.Store, source domain.FilmSourceSelectionV1) domain.FilmSourceSelectionV1 {
	t.Helper()
	if err := s.Pool.QueryRow(context.Background(), `SELECT revision FROM script_documents WHERE id=$1`, source.ScriptDocumentID).Scan(&source.ScriptRevision); err != nil {
		t.Fatal(err)
	}
	if source.Shot != nil {
		v := *source.Shot
		if err := s.Pool.QueryRow(context.Background(), `SELECT revision FROM creative_entities WHERE id=$1`, v.EntityID).Scan(&v.Revision); err != nil {
			t.Fatal(err)
		}
		source.Shot = &v
	}
	return source
}
func filmStepFixture(t *testing.T, s *data.Store, p data.Principal, scope Scope, source domain.FilmSourceSelectionV1, kind, target string, input any) {
	t.Helper()
	ctx := context.Background()
	revision := int64(0)
	if kind != "auxiliary-create" {
		if err := s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, target).Scan(&revision); err != nil {
			t.Fatal(err)
		}
	}
	request := domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: scope.BranchID, Source: filmCurrentSource(t, s, source), Operation: domain.FilmStepOperationV1{Kind: kind, Target: domain.FilmEntityRefV1{EntityID: target, Revision: revision}, Input: marshal(input)}}
	preview, err := s.PreviewFilmStep(ctx, p, scope.ProjectID, request)
	if err != nil {
		t.Fatalf("%s preview: %v", kind, err)
	}
	command := domain.Command{SchemaVersion: 1, CommandID: request.CommandID, Type: domain.FilmStepApply, WorkspaceID: p.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: preview.CommandScope, ExpectedRevisions: preview.ExpectedRevisions, Payload: marshal(domain.FilmStepApplyPayloadV1{Request: preview.Request, Plan: preview.Plan}), CorrelationID: request.CommandID}
	needs, err := s.RequiredEditLeases(ctx, p, command)
	if err != nil {
		t.Fatal(err)
	}
	if len(needs.Required) > 0 {
		seed := p.UserID + scope.ProjectID + scope.BranchID
		client := uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String()
		secret, token := data.Hash("film-client:"+seed), data.Hash("film-lease:"+seed)
		var seq int64
		if err = s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT sequence FROM collaboration_clients WHERE id=$1),0)`, client).Scan(&seq); err != nil {
			t.Fatal(err)
		}
		if _, err = s.HeartbeatPresence(ctx, p, scope.ProjectID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: scope.BranchID, Sequence: seq + 1, State: domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}}}); err != nil {
			t.Fatal(err)
		}
		for _, need := range needs.Required {
			lease, e := s.EditLease(ctx, p, scope.ProjectID, need.ResourceKind, need.ResourceID)
			if e != nil {
				t.Fatal(e)
			}
			receipt, e := s.ApplyLeaseAction(ctx, p, scope.ProjectID, need.ResourceKind, need.ResourceID, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: token, ExpectedGeneration: lease.Generation})
			if e != nil || receipt.Proof == nil {
				t.Fatal(e)
			}
			command.EditLeases = append(command.EditLeases, *receipt.Proof)
		}
	}
	if _, err = s.Execute(ctx, p, command); err != nil {
		t.Fatalf("%s apply: %v", kind, err)
	}
}

func TestHarnessFilmDirectionVideoSpeechAndAssemblyWire(t *testing.T) {
	svc, a, s, p, scope, in := filmFixture(t)
	ctx := context.Background()
	prefix := "/projects/" + scope.ProjectID
	character := domain.ID()
	filmStepFixture(t, s, p, scope, in.Source, "auxiliary-create", character, domain.FilmAuxiliaryCreateInputV1{Type: "character", Title: "主角", Content: "黄色雨衣", X: 20, Y: 20})
	direction := in
	direction.RunID = domain.ID()
	direction.Source = filmCurrentSource(t, s, in.Source)
	direction.Source.Shot = nil
	direction.Generation = FilmGenerationV1{Kind: "direction-image", Target: &domain.FilmEntityRefV1{EntityID: character, Revision: 1}, Prompt: "黄色雨衣女孩方向稿", Size: "1024x1024"}
	filmWire(t, "direction-image-request", marshal(direction))
	filmWire(t, "direction-image-post-202", filmCall(t, svc, "POST", prefix+"/film-runs", direction, 202))
	// A real decoded PNG registered as an explicit, confirmed first-frame binding.
	var raw bytes.Buffer
	_ = png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 256, 256)))
	ref, err := a.Sink(ctx, Run{Scope: Scope{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID, ObjectIDs: []string{in.Source.Shot.EntityID}}}, "film-first-frame-fixture", gateway.Artifact{Name: "reviewed-frame.png", MIME: "image/png", Data: raw.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	source := filmCurrentSource(t, s, in.Source)
	binding := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: source.Shot.EntityID, TargetEntityID: source.Shot.EntityID, Name: "已审首帧", Role: "firstFrame", VersionPolicy: "fixed", SourceRevision: source.Shot.Revision, TakeID: strings.TrimPrefix(ref, "take:"), Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
	filmStepFixture(t, s, p, scope, source, "reference-bind", source.Shot.EntityID, domain.FilmReferenceBindInputV1{ID: binding, Spec: spec})
	svc.Gateway.Video = gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "MiniMax-H3", APIKey: "synthetic", AllowHTTP: true}
	svc.Gateway.VideoProtocol = "minimax"
	video := in
	video.RunID = domain.ID()
	video.Source = filmCurrentSource(t, s, source)
	video.Generation = FilmGenerationV1{Kind: "shot-video", Prompt: "擦拭钟面，保留完整连续动作", ImageBinding: &domain.FilmRevisionRefV1{ID: binding, Revision: 1}, Video: &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "adaptive"}}
	video.Budget.MaxImages = 0
	video.Budget.MaxVideos = 1
	filmWire(t, "shot-video-request", marshal(video))
	filmWire(t, "shot-video-post-202", filmCall(t, svc, "POST", prefix+"/film-runs", video, 202))
	bad := video
	bad.RunID = domain.ID()
	bad.Generation.Video = &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "16:9"}
	filmCall(t, svc, "POST", prefix+"/film-runs", bad, 400)
	// Saved author text, one fixed voice and explicit actual audio candidate.
	entity, doc, line := domain.ID(), domain.ID(), domain.ID()
	filmStepFixture(t, s, p, scope, in.Source, "auxiliary-create", entity, domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "旁白", Content: "作者逐句确认", X: 30, Y: 30})
	filmStepFixture(t, s, p, scope, in.Source, "speech-initialize", entity, domain.FilmSpeechInitializeInputV1{DocumentID: doc})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese", Version: 1}
	filmStepFixture(t, s, p, scope, in.Source, "speech-voice-create", entity, domain.FilmSpeechVoiceCreateInputV1{DocumentID: doc, Voice: voice})
	filmStepFixture(t, s, p, scope, in.Source, "speech-save", entity, domain.FilmSpeechSaveInputV1{DocumentID: doc, Segments: []domain.FilmSpeechSegmentEditV1{{ID: line, Text: "钟声带她回家。", VoiceVersionID: voice.ID, PauseAfterMS: 150}}})
	var calls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			calls.Add(1)
			json.NewEncoder(w).Encode(domain.Row{"request_id": "film-synthetic-speech", "output": domain.Row{"audio": domain.Row{"url": server.URL + "/line.wav"}}})
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(mediaTestWAV())
	}))
	defer server.Close()
	svc.Gateway.Speech = gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "synthetic", AllowHTTP: true}
	svc.Gateway.SpeechProtocol = "dashscope"
	svc.Gateway.Client = server.Client()
	svc.Gateway.DownloadClient = server.Client()
	var revision, entityRev int64
	var documentRaw []byte
	if err = s.Pool.QueryRow(ctx, `SELECT revision,document FROM speech_documents WHERE id=$1`, doc).Scan(&revision, &documentRaw); err != nil {
		t.Fatal(err)
	}
	var document domain.SpeechDocument
	if err = json.Unmarshal(documentRaw, &document); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&entityRev); err != nil {
		t.Fatal(err)
	}
	speech := in
	speech.RunID = domain.ID()
	speech.Source = filmCurrentSource(t, s, in.Source)
	speech.Generation = FilmGenerationV1{Kind: "speech-segment", Target: &domain.FilmEntityRefV1{EntityID: entity, Revision: entityRev}, Speech: &domain.FilmSpeechSelectionV1{DocumentID: doc, Revision: revision, SegmentID: line, ContentRevision: document.Segments[0].ContentRevision, VoiceVersionID: voice.ID}, ExpectedAudioDigest: domain.SpeechSegmentDigest(document.Segments[0], document.Voices[0])}
	speech.Budget.MaxImages = 0
	speech.Budget.MaxAudio = 1
	filmWire(t, "speech-segment-request", marshal(speech))
	filmWire(t, "speech-segment-post-202", filmCall(t, svc, "POST", prefix+"/film-runs", speech, 202))
	filmWire(t, "speech-segment-get-accepted", filmCall(t, svc, "GET", prefix+"/branches/"+scope.BranchID+"/film-run-admissions/"+speech.RunID, nil, 200))
	if _, err = a.Repo.Transition(ctx, speech.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	done, err := a.ExecuteStep(ctx, StepInput{RunID: speech.RunID, Step: 1})
	if err != nil || done.Outcome != "completed" || calls.Load() != 1 {
		t.Fatal(done, err, calls.Load())
	}
	filmStepFixture(t, s, p, scope, in.Source, "speech-adopt", entity, domain.FilmSpeechAdoptInputV1{DocumentID: doc, SegmentID: line, TakeID: strings.TrimPrefix(done.Result.ArtifactRefs[0], "take:")})
	if err = s.Pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, doc).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&entityRev); err != nil {
		t.Fatal(err)
	}
	assembly := speech
	assembly.RunID = domain.ID()
	assembly.Source = filmCurrentSource(t, s, in.Source)
	assembly.Generation = FilmGenerationV1{Kind: "speech-assembly", Target: &domain.FilmEntityRefV1{EntityID: entity, Revision: entityRev}, Document: &domain.FilmRevisionRefV1{ID: doc, Revision: revision}}
	assembly.Budget.MaxAudio = 0
	assembly.Budget.MaxOutputTokens = 1
	filmWire(t, "speech-assembly-request", marshal(assembly))
	filmWire(t, "speech-assembly-post-202", filmCall(t, svc, "POST", prefix+"/film-runs", assembly, 202))
	if _, err = exec.LookPath("ffmpeg"); err == nil {
		if _, err = a.Repo.Transition(ctx, assembly.RunID, Running, ""); err != nil {
			t.Fatal(err)
		}
		assembled, e := a.ExecuteStep(ctx, StepInput{RunID: assembly.RunID, Step: 1})
		if e != nil || assembled.Outcome != "completed" || calls.Load() != 1 {
			t.Fatal(assembled, e, calls.Load())
		}
	}
	// The single-frame adapter cannot quietly omit an additional active binding.
	secondBinding := domain.ID()
	spec.Name = "另一个仍有效的首帧条件"
	filmStepFixture(t, s, p, scope, in.Source, "reference-bind", source.Shot.EntityID, domain.FilmReferenceBindInputV1{ID: secondBinding, Spec: spec})
	more := video
	more.RunID = domain.ID()
	more.Source = filmCurrentSource(t, s, in.Source)
	rejected := filmCall(t, svc, "POST", prefix+"/film-runs", more, 409)
	if !strings.Contains(string(rejected), `"code":"FILM_GENERATION_INVALID"`) {
		t.Fatal("multiple active references were not explicitly rejected", string(rejected))
	}
	// Omitting the binding does not silently downgrade declared references to text-only.
	unselected := in
	unselected.RunID = domain.ID()
	unselected.Source = filmCurrentSource(t, s, in.Source)
	rejected = filmCall(t, svc, "POST", prefix+"/film-runs", unselected, 409)
	if !strings.Contains(string(rejected), `"code":"FILM_GENERATION_INVALID"`) {
		t.Fatal("unselected active references silently ignored", string(rejected))
	}
}
func filmCall(t *testing.T, svc *Service, method, path string, input any, status int) []byte {
	t.Helper()
	var body []byte
	if input != nil {
		body = marshal(input)
	}
	w := httptest.NewRecorder()
	svc.Handler().ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(body)))
	if w.Code != status {
		t.Fatalf("%s %s = %d: %s", method, path, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}
func filmCounts(t *testing.T, s *data.Store) (int, int, int) {
	t.Helper()
	var runs, outbox, rejects int
	err := s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM runtime_film_run_admissions)`).Scan(&runs, &outbox, &rejects)
	if err != nil {
		t.Fatal(err)
	}
	return runs, outbox, rejects
}
func filmWire(t *testing.T, name string, raw []byte) {
	t.Helper()
	if folder := os.Getenv("ORAFO_FILM_WIRE_DIR"); folder != "" {
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, name+".json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHarnessFilmStrictClosedRequest(t *testing.T) {
	id := domain.ID()
	source := domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: domain.ID(), ScriptRevision: 1, OriginOutlineCommandID: domain.ID(), Shot: &domain.FilmEntityRefV1{EntityID: id, Revision: 1}}
	in := CreateFilmRunRequest{SchemaVersion: 1, RunID: domain.ID(), SessionID: domain.ID(), BranchID: domain.ID(), Source: source, Generation: FilmGenerationV1{Kind: "shot-image", Prompt: "😀\n原话", Size: "1024x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 120}}
	raw := string(marshal(in))
	var got CreateFilmRunRequest
	if err := json.Unmarshal([]byte(raw), &got); err != nil || !reflect.DeepEqual(in, got) {
		t.Fatal(err, raw)
	}
	for name, bad := range map[string]string{"duplicate": strings.Replace(raw, `"maxSteps":1`, `"maxSteps":1,"maxSteps":2`, 1), "cross-kind": strings.Replace(raw, `"kind":"shot-image"`, `"kind":"shot-image","document":{"id":"`+id+`","revision":1}`, 1), "null-budget": strings.Replace(raw, `"maxImages":1`, `"maxImages":null`, 1), "case": strings.Replace(raw, "maxImages", "MaxImages", 1), "source-extra": strings.Replace(raw, `"scriptRevision":1`, `"scriptRevision":1,"foreign":true`, 1), "array-ref": strings.Replace(raw, `"size":"1024x1024"`, `"size":"1024x1024","imageBinding":[]`, 1), "surrogate": strings.Replace(raw, "😀", `\ud800`, 1), "trailing": raw + `{}`} {
		t.Run(name, func(t *testing.T) {
			if json.Unmarshal([]byte(bad), &got) == nil {
				t.Fatal("invalid request accepted")
			}
		})
	}
	scope := Scope{WorkspaceID: domain.ID(), ProjectID: domain.ID(), ActorID: domain.ID(), BranchID: in.BranchID}
	if err := normalizeFilmRequest(scope, in); err != nil {
		t.Fatal(err)
	}
	in.Budget.MaxImages = 2
	if normalizeFilmRequest(scope, in) == nil {
		t.Fatal("authorized implicit second image")
	}
	in.Budget.MaxImages = 1
	in.Generation.Video = &gateway.VideoInput{}
	if normalizeFilmRequest(scope, in) == nil {
		t.Fatal("in-process mixed variant")
	}
}

func TestHarnessFilmHTTPOriginalReceiptSourceChangeAndScope(t *testing.T) {
	svc, _, s, p, scope, in := filmFixture(t)
	ctx := context.Background()
	prefix := "/projects/" + scope.ProjectID
	before, err := s.SnapshotBranch(ctx, p, scope.ProjectID, scope.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	get := prefix + "/branches/" + scope.BranchID + "/film-run-admissions/" + in.RunID
	filmWire(t, "not-found", filmCall(t, svc, "GET", get, nil, 200))
	filmWire(t, "shot-image-request", marshal(in))
	post := filmCall(t, svc, "POST", prefix+"/film-runs", in, 202)
	filmWire(t, "shot-image-post-202", post)
	accepted := filmCall(t, svc, "GET", get, nil, 200)
	filmWire(t, "shot-image-get-accepted", accepted)
	var out FilmRunResponse
	_ = json.Unmarshal(post, &out)
	var receipt FilmRunAdmission
	_ = json.Unmarshal(accepted, &receipt)
	if receipt.State != "accepted" || receipt.Request == nil || !reflect.DeepEqual(*receipt.Request, in) || receipt.RequestHash != filmRequestHash(filmIdentity(scope), in) || receipt.InputDigest != out.Run.FilmSelection.Digest {
		t.Fatal("original receipt mismatch")
	}
	after, err := s.SnapshotBranch(ctx, p, scope.ProjectID, scope.BranchID)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("creation adopted/modified project", err)
	}
	filmCall(t, svc, "POST", prefix+"/film-runs", in, 202)
	if r, o, j := filmCounts(t, s); r != 1 || o != 1 || j != 0 {
		t.Fatal(r, o, j)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, in.Source.Shot.EntityID); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(accepted, filmCall(t, svc, "GET", get, nil, 200)) {
		t.Fatal("read reinterpreted changed source")
	}
	filmCall(t, svc, "POST", prefix+"/film-runs", in, 202)
	changed := in
	changed.RunID = domain.ID()
	filmCall(t, svc, "POST", prefix+"/film-runs", changed, 409)
	rejected := filmCall(t, svc, "GET", prefix+"/branches/"+scope.BranchID+"/film-run-admissions/"+changed.RunID, nil, 200)
	filmWire(t, "source-changed-rejected", rejected)
	if !strings.Contains(string(rejected), `"state":"rejected"`) {
		t.Fatal(string(rejected))
	}
	if r, o, j := filmCounts(t, s); r != 1 || o != 1 || j != 1 {
		t.Fatal(r, o, j)
	}
	other, err := s.CreateProject(ctx, p, "foreign", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	filmCall(t, svc, "GET", "/projects/"+other.ID+"/branches/"+other.BranchID+"/film-run-admissions/"+in.RunID, nil, 404)
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	filmCall(t, svc, "GET", get, nil, 200)
	filmCall(t, svc, "POST", prefix+"/film-runs", in, 403)
}

func TestHarnessFilmConcurrentAdmissionAndTransientIsNotRejected(t *testing.T) {
	svc, _, s, _, scope, in := filmFixture(t)
	ctx := context.Background()
	load := svc.Repo.LoadFilmSource
	svc.Repo.LoadFilmSource = func(context.Context, pgx.Tx, Scope, domain.FilmSourceSelectionV1, domain.FilmSourceDependenciesV1) (domain.FrozenFilmSourceV1, error) {
		return domain.FrozenFilmSourceV1{}, errors.New("synthetic read outage")
	}
	if _, err := svc.createFilmRun(ctx, scope, in); err == nil {
		t.Fatal("outage admitted")
	}
	if r, o, j := filmCounts(t, s); r != 0 || o != 0 || j != 0 {
		t.Fatal(r, o, j)
	}
	receipt, err := svc.Repo.FilmRunAdmission(ctx, scope, in.RunID)
	if err != nil || receipt.State != "not_found" {
		t.Fatal(receipt, err)
	}
	svc.Repo.LoadFilmSource = load
	// An unavailable adapter is not an accepted Run or a durable source reject.
	configured := svc.Gateway
	svc.Gateway = &gateway.Gateway{}
	if _, err = svc.createFilmRun(ctx, scope, in); err == nil {
		t.Fatal("unavailable image adapter admitted")
	}
	if r, o, j := filmCounts(t, s); r != 0 || o != 0 || j != 0 {
		t.Fatal(r, o, j)
	}
	svc.Gateway = configured
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := svc.createFilmRun(ctx, scope, in)
			if e == nil && v.ID != in.RunID {
				e = errors.New("different original identity")
			}
			results <- e
		}()
	}
	wg.Wait()
	close(results)
	for e := range results {
		if e != nil {
			t.Fatal(e)
		}
	}
	if r, o, j := filmCounts(t, s); r != 1 || o != 1 || j != 0 {
		t.Fatal(r, o, j)
	}
	changed := in
	changed.Generation.Prompt += "另一个决定"
	_, err = svc.createFilmRun(ctx, scope, changed)
	textProposalError(t, err, "IDEMPOTENCY_CONFLICT")
}

func TestHarnessFilmDurableRejectionOwnsGlobalRunID(t *testing.T) {
	svc, a, s, _, scope, in := filmFixture(t)
	ctx := context.Background()
	in.Source.Shot.Revision++
	_, err := svc.createFilmRun(ctx, scope, in)
	var rejection *filmAdmissionError
	if !errors.As(err, &rejection) || rejection.Admission.Code != "FILM_SOURCE_CHANGED" {
		t.Fatal(err)
	}
	generic := Run{ID: in.RunID, SessionID: in.SessionID, Scope: scope, Modality: "text", Mode: "discuss", Goal: "different old endpoint", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}, State: Queued, Revision: 1, PlanRevision: 1}
	textProposalError(t, a.Repo.Create(ctx, generic), "IDEMPOTENCY_CONFLICT")
	context, err := a.Repo.StoryOutlineContext(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	story := CreateStoryOutlineRunRequest{SchemaVersion: 1, RunID: in.RunID, SessionID: in.SessionID, BranchID: scope.BranchID, Idea: "其他入口也不能占用", BriefID: context.Brief.BriefID, BriefRevision: context.Brief.Revision, BriefDigest: context.BriefDigest, Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 120}}
	_, err = a.Repo.CreateStoryOutlineRun(ctx, scope, story)
	textProposalError(t, err, "IDEMPOTENCY_CONFLICT")
	if r, o, j := filmCounts(t, s); r != 0 || o != 0 || j != 1 {
		t.Fatal(r, o, j)
	}
}

func TestHarnessFilmWorkerConfigurationAndImmutableExecution(t *testing.T) {
	svc, a, _, _, scope, in := filmFixture(t)
	ctx := context.Background()
	run, err := svc.createFilmRun(ctx, scope, in)
	if err != nil {
		t.Fatal(err)
	}
	changed := run
	changed.Goal += "hidden override"
	if validateFilmRun(changed) == nil {
		t.Fatal("goal escaped frozen execution")
	}
	changed = run
	changed.Budget.MaxImages = 2
	if validateFilmRun(changed) == nil {
		t.Fatal("budget escaped frozen execution")
	}
	if _, err = a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	a.Gateway.Image.Model = "changed-adapter"
	out, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || out.Outcome != "requires_input" || !strings.Contains(out.Reason, "FILM_CONFIGURATION_CONFLICT") {
		t.Fatal(out, err)
	}
	if _, err = a.Repo.Attempt(ctx, run.ID+"-step-0001"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("configuration conflict dispatched", err)
	}
	for _, kind := range []string{"steer", "material"} {
		_, err = a.Repo.AcceptInput(ctx, Input{MessageID: domain.ID(), RunID: run.ID, Kind: kind, Text: "change", ExpectedPlanRevision: 1})
		textProposalError(t, err, "MEDIA_INPUT_IMMUTABLE")
	}
}

func TestHarnessFilmUnknownNeverResendsOrChangesIdentity(t *testing.T) {
	svc, a, s, _, scope, in := filmFixture(t)
	ctx := context.Background()
	run, err := svc.createFilmRun(ctx, scope, in)
	if err != nil {
		t.Fatal(err)
	}
	run, err = a.Repo.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Status: "dispatching", Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "image", Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens}}
	if ok, e := a.Repo.PrepareAttempt(ctx, run, attempt); e != nil || !ok {
		t.Fatal(ok, e)
	}
	for i := 0; i < 2; i++ {
		got, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if e != nil || got.Outcome != "unknown_outcome" {
			t.Fatal(got, e)
		}
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='cancelled' WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}
	next := in
	next.RunID = domain.ID()
	_, err = svc.createFilmRun(ctx, scope, next)
	textProposalError(t, err, "FILM_ACTIVE_CONFLICT")
	if r, o, j := filmCounts(t, s); r != 1 || o != 1 || j != 0 {
		t.Fatal(r, o, j)
	}
	receipt, err := a.Repo.FilmRunAdmission(ctx, scope, run.ID)
	if err != nil || receipt.State != "accepted" {
		t.Fatal(receipt, err)
	}
}

func TestHarnessFilmWorkerSourceFenceAndCandidateOnly(t *testing.T) {
	svc, a, s, p, scope, in := filmFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(pngBytes.Bytes()))
	}))
	defer model.Close()
	a.Gateway.Image.Endpoint = model.URL
	a.Gateway.Client = model.Client()
	run, err := svc.createFilmRun(ctx, scope, in)
	if err != nil {
		t.Fatal(err)
	}
	run, err = a.Repo.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, in.Source.Shot.EntityID); err != nil {
		t.Fatal(err)
	}
	blocked, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || blocked.Outcome != "requires_input" || calls.Load() != 0 {
		t.Fatal(blocked, err, calls.Load())
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision-1 WHERE id=$1`, in.Source.Shot.EntityID); err != nil {
		t.Fatal(err)
	}
	done, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || done.Outcome != "completed" || calls.Load() != 1 {
		t.Fatal(done, err, calls.Load())
	}
	_, err = a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || calls.Load() != 1 {
		t.Fatal("repeated provider", err)
	}
	snap, err := s.SnapshotBranch(ctx, p, scope.ProjectID, scope.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Takes) != 1 || len(snap.Assets) != 1 || len(snap.Clips) != 0 || len(snap.Captions) != 0 {
		t.Fatal("unexpected business writes")
	}
	raw := string(marshal(snap.Takes[0]))
	if !strings.Contains(raw, "candidate_only") || !strings.Contains(raw, "film") {
		t.Fatal("missing candidate provenance", raw)
	}
	var selected bool
	err = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes WHERE entity_id=$1 AND selected)`, in.Source.Shot.EntityID).Scan(&selected)
	if err != nil || selected {
		t.Fatal("automatically selected take", selected, err)
	}
}

func TestHarnessFilmSentenceIgnoresOtherSentenceButFencesOwnText(t *testing.T) {
	svc, a, s, p, scope, in := filmFixture(t)
	ctx := context.Background()
	entity, doc, first, second := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	filmStepFixture(t, s, p, scope, in.Source, "auxiliary-create", entity, domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "两句旁白", Content: "作者原话", X: 30, Y: 30})
	filmStepFixture(t, s, p, scope, in.Source, "speech-initialize", entity, domain.FilmSpeechInitializeInputV1{DocumentID: doc})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese", Version: 1}
	filmStepFixture(t, s, p, scope, in.Source, "speech-voice-create", entity, domain.FilmSpeechVoiceCreateInputV1{DocumentID: doc, Voice: voice})
	lines := []domain.FilmSpeechSegmentEditV1{{ID: first, Text: "钟声带她回家。", VoiceVersionID: voice.ID, PauseAfterMS: 100}, {ID: second, Text: "雨停了。", VoiceVersionID: voice.ID}}
	filmStepFixture(t, s, p, scope, in.Source, "speech-save", entity, domain.FilmSpeechSaveInputV1{DocumentID: doc, Segments: lines})
	var document domain.SpeechDocument
	var raw []byte
	var revision, entityRevision int64
	if err := s.Pool.QueryRow(ctx, `SELECT revision,document FROM speech_documents WHERE id=$1`, doc).Scan(&revision, &raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&entityRevision); err != nil {
		t.Fatal(err)
	}
	svc.Gateway.Speech = gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "qwen3-tts-flash", APIKey: "synthetic", AllowHTTP: true}
	svc.Gateway.SpeechProtocol = "dashscope"
	in.Source = filmCurrentSource(t, s, in.Source)
	in.Generation = FilmGenerationV1{Kind: "speech-segment", Target: &domain.FilmEntityRefV1{EntityID: entity, Revision: entityRevision}, Speech: &domain.FilmSpeechSelectionV1{DocumentID: doc, Revision: revision, SegmentID: first, ContentRevision: document.Segments[0].ContentRevision, VoiceVersionID: voice.ID}, ExpectedAudioDigest: domain.SpeechSegmentDigest(document.Segments[0], document.Voices[0])}
	in.Budget.MaxImages, in.Budget.MaxAudio = 0, 1
	run, err := svc.createFilmRun(ctx, scope, in)
	if err != nil {
		t.Fatal(err)
	}
	lines[1].Text = "第二句被作者改成了清晨的光。"
	lines[0].PauseAfterMS = 450 // Pause affects assembly, not this sentence's TTS.
	filmStepFixture(t, s, p, scope, in.Source, "speech-save", entity, domain.FilmSpeechSaveInputV1{DocumentID: doc, Segments: lines})
	if err = a.Repo.checkFilmSource(ctx, run); err != nil {
		t.Fatalf("unrelated sentence invalidated pinned source: %v", err)
	}
	if err = a.Repo.checkSpeechSegment(ctx, run); err != nil {
		t.Fatalf("unrelated sentence invalidated pinned speech: %v", err)
	}
	lines[0].Text = "作者改写了这一句。"
	filmStepFixture(t, s, p, scope, in.Source, "speech-save", entity, domain.FilmSpeechSaveInputV1{DocumentID: doc, Segments: lines})
	if _, err = a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	blocked, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || blocked.Outcome != "requires_input" {
		t.Fatal(blocked, err)
	}
	if _, err = a.Repo.Attempt(ctx, run.ID+"-step-0001"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("changed sentence dispatched", err)
	}
	got, err := a.Repo.FilmRunAdmission(ctx, scope, run.ID)
	if err != nil || got.State != "accepted" || got.RequestHash != filmRequestHash(filmIdentity(scope), in) || got.InputDigest != run.FilmSelection.Digest {
		t.Fatal("original admission changed", got, err)
	}
}

func TestHarnessFilmHashInteropFixture(t *testing.T) {
	id := func(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
	scope := domain.TextRevisionIdentity{WorkspaceID: id(1), ProjectID: id(2), BranchID: id(3), ActorID: id(4)}
	in := CreateFilmRunRequest{SchemaVersion: 1, RunID: id(5), SessionID: id(6), BranchID: id(3), Source: domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: id(7), ScriptRevision: 2, OriginOutlineCommandID: id(8), Shot: &domain.FilmEntityRefV1{EntityID: id(9), Revision: 3}}, Generation: FilmGenerationV1{Kind: "shot-image", Prompt: "<clock>&雨衣\u2028逐行\u2029😀\n原话", Size: "1536x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 120}}
	canonical := marshal(struct {
		Scope   domain.TextRevisionIdentity `json:"scope"`
		Request CreateFilmRunRequest        `json:"request"`
	}{scope, in})
	var redecoded struct {
		Request CreateFilmRunRequest        `json:"request"`
		Scope   domain.TextRevisionIdentity `json:"scope"`
	}
	if err := json.Unmarshal(canonical, &redecoded); err != nil || filmRequestHash(redecoded.Scope, redecoded.Request) != filmRequestHash(scope, in) {
		t.Fatal("semantic request hash did not survive decoding", err)
	}
	filmWire(t, "request-hash-interop", marshal(map[string]any{"schemaVersion": 1, "scope": scope, "request": in, "canonicalJSON": string(canonical), "requestHash": filmRequestHash(scope, in), "provenance": "synthetic fixed IDs; actual Go filmRequestHash encoder; no HTTP or provider"}))
}
