package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"os/exec"
	"reflect"
	"strings"
)

type SpeechAssemblySegment struct {
	ID              string `json:"id"`
	ContentRevision int64  `json:"contentRevision"`
	TakeID          string `json:"takeId"`
	TakeRevision    int64  `json:"takeRevision"`
	AssetID         string `json:"assetId"`
	SHA256          string `json:"sha256"`
	Size            int64  `json:"size"`
	MIME            string `json:"mime"`
	PauseAfterMS    int    `json:"pauseAfterMs"`
}
type FrozenSpeechAssembly struct {
	DocumentID string                  `json:"documentId"`
	Revision   int64                   `json:"revision"`
	EntityID   string                  `json:"entityId"`
	Segments   []SpeechAssemblySegment `json:"segments"`
	Recipe     string                  `json:"recipe"`
}

const speechAssemblyRecipe = "ordered-adopted-segments_pcm-s16le_mono_24000_pause-after-each_v1"

func (r *Repository) pinSpeechAssembly(ctx context.Context, scope Scope, id string, revision int64) (*FrozenSpeechAssembly, error) {
	if !domain.ValidID(id) || revision < 1 || len(scope.ObjectIDs) != 1 {
		return nil, &RuntimeError{"SPEECH_ASSEMBLY_INVALID", "请指定声音文档与已核对修订"}
	}
	var raw []byte
	var entity string
	var current int64
	e := r.Pool.QueryRow(ctx, `SELECT entity_id,revision,document FROM speech_documents WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&entity, &current, &raw)
	if e != nil || entity != scope.ObjectIDs[0] {
		return nil, &RuntimeError{"SPEECH_SOURCE_UNAVAILABLE", "声音文档不属于当前目标"}
	}
	if current != revision {
		return nil, &RuntimeError{"SPEECH_SOURCE_CONFLICT", "声音文档已变化，请重新核对采用版本和句后停顿"}
	}
	var d domain.SpeechDocument
	if e = json.Unmarshal(raw, &d); e != nil {
		return nil, e
	}
	if len(d.Segments) == 0 {
		return nil, &RuntimeError{"SPEECH_ASSEMBLY_EMPTY", "至少需要一句当前已采用声音"}
	}
	out := &FrozenSpeechAssembly{DocumentID: id, Revision: revision, EntityID: entity, Recipe: speechAssemblyRecipe, Segments: []SpeechAssemblySegment{}}
	var duration int64
	for _, s := range d.Segments {
		v, ok := domain.SpeechVoice(d, s.VoiceVersionID)
		if !ok || !domain.SpeechSelectionCurrent(s, v) {
			return nil, &RuntimeError{"SPEECH_SELECTION_STALE", "每一句必须明确采用与当前文字、声线一致的版本，旧采用不能直接拼接"}
		}
		part := SpeechAssemblySegment{ID: s.ID, ContentRevision: s.ContentRevision, TakeID: s.SelectedTakeID, PauseAfterMS: s.PauseAfterMS}
		var ms int64
		e = r.Pool.QueryRow(ctx, `SELECT t.revision,a.id,a.sha256,a.size,a.mime_type,COALESCE(a.duration_ms,0) FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.branch_id=$3 AND t.project_id=$4 AND a.workspace_id=$5`, s.SelectedTakeID, entity, scope.BranchID, scope.ProjectID, scope.WorkspaceID).Scan(&part.TakeRevision, &part.AssetID, &part.SHA256, &part.Size, &part.MIME, &ms)
		if e != nil || !strings.HasPrefix(part.MIME, "audio/") || ms <= 0 {
			return nil, &RuntimeError{"SPEECH_AUDIO_UNAVAILABLE", "原句音频或实测时长不可用，未用估算时长拼接"}
		}
		duration += ms + int64(part.PauseAfterMS)
		if duration > 1800000 {
			return nil, &RuntimeError{"SPEECH_ASSEMBLY_LIMIT", "当前本地拼接上限30分钟（含停顿）"}
		}
		out.Segments = append(out.Segments, part)
	}
	return out, nil
}
func (r *Repository) checkSpeechAssembly(ctx context.Context, run Run) error {
	if run.SpeechAssembly == nil {
		return nil
	}
	f, e := r.pinSpeechAssembly(ctx, run.Scope, run.SpeechAssembly.DocumentID, run.SpeechAssembly.Revision)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(f, run.SpeechAssembly) {
		return &RuntimeError{"SPEECH_SOURCE_CONFLICT", "已核对采用来源已变化"}
	}
	return nil
}

func (s *Service) speechAssemblyRoutes(router chi.Router) {
	router.Post("/speech-documents/assemble", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID               string `json:"id"`
			ProjectID        string `json:"projectId"`
			BranchID         string `json:"branchId"`
			TargetObjectID   string `json:"targetObjectId"`
			DocumentID       string `json:"documentId"`
			ExpectedRevision int64  `json:"expectedRevision"`
		}
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		ws, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		if !domain.ValidID(in.ID) {
			writeError(w, &RuntimeError{"RUN_ID_INVALID", "本地拼接需要稳定请求身份"})
			return
		}
		branch, e := s.Repo.ResolveBranch(r.Context(), ws, in.ProjectID, in.BranchID)
		if e != nil {
			writeError(w, e)
			return
		}
		scope := Scope{WorkspaceID: ws, ProjectID: in.ProjectID, BranchID: branch, ActorID: actor, ObjectIDs: []string{in.TargetObjectID}, AllowGeneration: true}
		if e = validateBranch(r.Context(), s.Repo.Pool, scope, false); e != nil {
			writeError(w, e)
			return
		}
		if old, e := s.Repo.Get(r.Context(), in.ID); e == nil {
			if old.Scope.WorkspaceID == ws && old.Scope.ActorID == actor && old.Scope.ProjectID == in.ProjectID && old.Scope.BranchID == branch && old.SpeechAssembly != nil && old.SpeechAssembly.DocumentID == in.DocumentID && old.SpeechAssembly.Revision == in.ExpectedRevision && old.SpeechAssembly.EntityID == in.TargetObjectID {
				writeJSON(w, 202, old)
				return
			}
			writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "请求身份已用于另一份制作"})
			return
		}
		f, e := s.Repo.pinSpeechAssembly(r.Context(), scope, in.DocumentID, in.ExpectedRevision)
		if e != nil {
			writeError(w, e)
			return
		}
		run := Run{ID: in.ID, SessionID: domain.ID(), Scope: scope, Goal: "按已采用版本拼接逐句声音", Modality: "audio_assembly", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 3600}, SpeechAssembly: f, State: Queued, Revision: 1, PlanRevision: 1}
		if e = s.Repo.Create(r.Context(), run); e != nil {
			writeError(w, e)
			return
		}
		saved, e := s.Repo.Get(r.Context(), run.ID)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, saved)
	})
}

// The existing Temporal run activity executes this deterministic local tool.
// Repeating a interrupted render is safe: it has no external paid side effect;
// final registration still uses the existing stable operation id and spool.
func (a *Activities) executeSpeechAssembly(ctx context.Context, run Run, step int) (StepResult, error) {
	op := fmt.Sprintf("%s-step-%04d", run.ID, step)
	attempt, e := a.Repo.Attempt(ctx, op)
	if e == nil {
		if attempt.Status == "succeeded" || attempt.Status == "failed" {
			return attemptStep(attempt), nil
		}
		if saved, se := a.loadSpool(op); se == nil {
			attempt.Result = saved
			return a.finalize(ctx, run, attempt)
		}
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return StepResult{}, e
	} else {
		if err := a.checkFilmConfiguration(run); err != nil {
			return StepResult{Step: step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		if err := a.Repo.checkFilmSource(ctx, run); err != nil {
			return StepResult{Step: step, Outcome: "requires_input", Reason: err.Error()}, nil
		}
		if a.Repo.Expired(run) {
			return StepResult{Step: step, Outcome: "blocked", Reason: "DEADLINE_REACHED: local assembly was not started"}, nil
		}
		if e = a.Repo.checkSpeechAssembly(ctx, run); e != nil {
			return StepResult{Step: step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		attempt = Attempt{OperationID: op, RunID: run.ID, Step: step, Status: "dispatching", Request: gateway.Request{OperationID: op, Modality: "audio_assembly", Count: 1, MaxOutputTokens: 1}, Render: PromptRender{}}
		ok, e := a.Repo.PrepareAttempt(ctx, run, attempt)
		if e != nil {
			return StepResult{Step: step, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if !ok {
			return a.executeSpeechAssembly(ctx, run, step)
		}
	}
	callCtx, finish := a.providerContext(ctx, run.ID, op)
	defer finish()
	wav, normalizations, e := a.renderSpeechAssembly(callCtx, run)
	if e != nil {
		return StepResult{Step: step, Outcome: "requires_input", Reason: "LOCAL_ASSEMBLY_HELD: " + e.Error() + "; resume retries the same frozen local render without a provider call"}, nil
	}
	stale := a.Repo.checkSpeechAssembly(ctx, run) != nil
	result := gateway.Result{Outcome: "completed", UsageCertainty: "not_applicable", Artifacts: []gateway.Artifact{{Name: "逐句配音-拼接.wav", MIME: "audio/wav", Data: wav, Provenance: map[string]any{"kind": "speech_assembly", "speechDocumentId": run.SpeechAssembly.DocumentID, "assembly": run.SpeechAssembly, "sourceWAVNormalizations": normalizations, "stale": stale, "adoption": "candidate_only", "loudnessProcessing": "none"}}}}
	if e = a.saveSpool(op, result); e != nil {
		return StepResult{}, e
	}
	attempt.Result = result
	return a.finalize(ctx, run, attempt)
}

type speechPCMBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *speechPCMBuffer) Len() int      { return b.buffer.Len() }
func (b *speechPCMBuffer) Bytes() []byte { return b.buffer.Bytes() }

func (b *speechPCMBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errors.New("decoded audio exceeds 30 minute local assembly limit")
	}
	return b.buffer.Write(p)
}
func (a *Activities) renderSpeechAssembly(ctx context.Context, run Run) ([]byte, []speechAssemblyWAVProof, error) {
	load := a.LoadAsset
	if run.NarrationMethodSound != nil && a.NarrationLoadAudio != nil {
		load = a.NarrationLoadAudio
	}
	if load == nil {
		return nil, nil, errors.New("authorized audio source loader unavailable")
	}
	if run.SpeechAssembly.Recipe != speechAssemblyRecipe {
		return nil, nil, errors.New("unsupported frozen assembly recipe")
	}
	normalizations := []speechAssemblyWAVProof{}
	pcm := &speechPCMBuffer{limit: 24000 * 2 * 1800}
	ffmpeg := os.Getenv("ORAFO_FFMPEG")
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	for _, part := range run.SpeechAssembly.Segments {
		b, e := load(ctx, run.Scope, part.AssetID)
		if e != nil {
			return nil, nil, e
		}
		hash := sha256.Sum256(b)
		if int64(len(b)) != part.Size || hex.EncodeToString(hash[:]) != part.SHA256 {
			return nil, nil, errors.New("original audio bytes failed size/hash verification")
		}
		b, proof, e := normalizeSpeechWAV(b)
		if e != nil {
			return nil, nil, e
		}
		if proof != nil {
			normalizations = append(normalizations, speechAssemblyWAVProof{SegmentID: part.ID, SourceAssetID: part.AssetID, Normalization: proof})
		}
		cmd := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-xerror", "-nostdin", "-i", "pipe:0", "-map", "0:a:0", "-vn", "-ac", "1", "-ar", "24000", "-f", "s16le", "pipe:1")
		cmd.Stdin = bytes.NewReader(b)
		cmd.Stdout = pcm
		cmd.Stderr = &speechPCMBuffer{limit: 16384}
		before := pcm.Len()
		if e = cmd.Run(); e != nil {
			return nil, nil, errors.New("audio decoding failed; original files remain unchanged")
		}
		if pcm.Len() == before || (pcm.Len()-before)%2 != 0 {
			return nil, nil, errors.New("empty or invalid decoded audio")
		}
		if _, e = pcm.Write(make([]byte, part.PauseAfterMS*48)); e != nil {
			return nil, nil, e
		}
	}
	if pcm.Len() == 0 {
		return nil, nil, errors.New("empty assembly")
	}
	out := make([]byte, 44+pcm.Len())
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16)
	binary.LittleEndian.PutUint16(out[20:22], 1)
	binary.LittleEndian.PutUint16(out[22:24], 1)
	binary.LittleEndian.PutUint32(out[24:28], 24000)
	binary.LittleEndian.PutUint32(out[28:32], 48000)
	binary.LittleEndian.PutUint16(out[32:34], 2)
	binary.LittleEndian.PutUint16(out[34:36], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:44], uint32(pcm.Len()))
	copy(out[44:], pcm.Bytes())
	return out, normalizations, nil
}
