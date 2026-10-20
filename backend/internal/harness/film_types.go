package harness

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// FilmGenerationV1 is a closed union. Its JSON encoder emits only the selected
// variant and its decoder rejects mixed controls, unknown keys and null values.
type FilmGenerationV1 struct {
	Kind                string                        `json:"kind"`
	Target              *domain.FilmEntityRefV1       `json:"target,omitempty"`
	Prompt              string                        `json:"prompt,omitempty"`
	Size                string                        `json:"size,omitempty"`
	ImageBinding        *domain.FilmRevisionRefV1     `json:"imageBinding,omitempty"`
	Video               *gateway.VideoInput           `json:"video,omitempty"`
	Speech              *domain.FilmSpeechSelectionV1 `json:"speech,omitempty"`
	ReadingID           string                        `json:"readingId,omitempty"`
	ExpectedAudioDigest string                        `json:"expectedAudioDigest,omitempty"`
	Document            *domain.FilmRevisionRefV1     `json:"document,omitempty"`
}

func (g FilmGenerationV1) MarshalJSON() ([]byte, error) {
	m := map[string]any{"kind": g.Kind}
	switch g.Kind {
	case "direction-image":
		m["target"], m["prompt"], m["size"] = g.Target, g.Prompt, g.Size
	case "shot-image":
		m["prompt"], m["size"] = g.Prompt, g.Size
		if g.ImageBinding != nil {
			m["imageBinding"] = g.ImageBinding
		}
	case "shot-video":
		m["prompt"], m["imageBinding"], m["video"] = g.Prompt, g.ImageBinding, g.Video
	case "speech-segment":
		m["target"], m["speech"], m["readingId"], m["expectedAudioDigest"] = g.Target, g.Speech, g.ReadingID, g.ExpectedAudioDigest
	case "speech-assembly":
		m["target"], m["document"] = g.Target, g.Document
	default:
		return nil, fmt.Errorf("unknown film generation kind")
	}
	return json.Marshal(m)
}
func (g *FilmGenerationV1) UnmarshalJSON(raw []byte) error {
	var kind struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &kind); err != nil {
		return err
	}
	keys := []string{"kind"}
	var optional []string
	switch kind.Kind {
	case "direction-image":
		keys = append(keys, "target", "prompt", "size")
	case "shot-image":
		keys = append(keys, "prompt", "size")
		optional = []string{"imageBinding"}
	case "shot-video":
		keys = append(keys, "prompt", "imageBinding", "video")
	case "speech-segment":
		keys = append(keys, "target", "speech", "readingId", "expectedAudioDigest")
	case "speech-assembly":
		keys = append(keys, "target", "document")
	default:
		return &RuntimeError{"FILM_GENERATION_INVALID", "请选择一种已实现的单项制作"}
	}
	type plain FilmGenerationV1
	*g = FilmGenerationV1{}
	if err := domain.DecodeTextRevisionObjectStrict(raw, (*plain)(g), keys, optional); err != nil {
		return err
	}
	if g.Video != nil {
		var f map[string]json.RawMessage
		_ = json.Unmarshal(raw, &f)
		if err := domain.DecodeTextRevisionObjectStrict(f["video"], g.Video, []string{"durationSeconds", "resolution", "ratio"}, []string{"model"}); err != nil {
			return err
		}
	}
	return nil
}

type CreateFilmRunRequest struct {
	SchemaVersion int                          `json:"schemaVersion"`
	RunID         string                       `json:"runId"`
	SessionID     string                       `json:"sessionId"`
	BranchID      string                       `json:"branchId"`
	Source        domain.FilmSourceSelectionV1 `json:"source"`
	Generation    FilmGenerationV1             `json:"generation"`
	Budget        Budget                       `json:"budget"`
}

func (v *CreateFilmRunRequest) UnmarshalJSON(raw []byte) error {
	type plain CreateFilmRunRequest
	if err := domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"schemaVersion", "runId", "sessionId", "branchId", "source", "generation", "budget"}, nil); err != nil {
		return err
	}
	var f map[string]json.RawMessage
	_ = json.Unmarshal(raw, &f)
	return domain.DecodeTextRevisionObjectStrict(f["budget"], &v.Budget, []string{"maxSteps", "maxImages", "maxAudio", "maxVideos", "maxOutputTokens", "maxDurationSeconds"}, nil)
}

type FilmSelectionV1 struct {
	Kind            string                      `json:"kind"`
	SchemaVersion   int                         `json:"schemaVersion"`
	Scope           domain.TextRevisionIdentity `json:"scope"`
	Request         CreateFilmRunRequest        `json:"request"`
	Source          domain.FrozenFilmSourceV1   `json:"source"`
	ConfigurationID string                      `json:"configurationId"`
	ExecutionDigest string                      `json:"executionDigest"`
	Digest          string                      `json:"digest"`
}
type FilmRunResponse struct {
	Run       Run              `json:"run"`
	Admission FilmRunAdmission `json:"admission"`
}

func filmIdentity(scope Scope) domain.TextRevisionIdentity { return storyOutlineIdentity(scope) }
func filmDependencies(g FilmGenerationV1) domain.FilmSourceDependenciesV1 {
	return domain.FilmSourceDependenciesV1{Target: g.Target, ImageBinding: g.ImageBinding, Speech: g.Speech, Document: g.Document}
}
func filmModality(kind string) string {
	switch kind {
	case "direction-image", "shot-image":
		return "image"
	case "shot-video":
		return "video"
	case "speech-segment":
		return "speech"
	case "speech-assembly":
		return "audio_assembly"
	}
	return ""
}
func filmDigestValid(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
func normalizeFilmRequest(scope Scope, in CreateFilmRunRequest) error {
	invalid := func(message string) error { return &RuntimeError{"FILM_GENERATION_INVALID", message} }
	if in.SchemaVersion != 1 {
		return invalid("制作协议版本无效")
	}
	for _, id := range []string{in.RunID, in.SessionID, in.BranchID, scope.WorkspaceID, scope.ProjectID, scope.ActorID} {
		if !domain.ValidProjectRecipeID(id) {
			return invalid("制作身份无效")
		}
	}
	if scope.BranchID != "" && scope.BranchID != in.BranchID {
		return invalid("制作分支不一致")
	}
	if err := in.Budget.Validate(); err != nil {
		return invalid("请指定有效的完整制作预算")
	}
	g, b := in.Generation, in.Budget
	images, audio, videos := 0, 0, 0
	switch g.Kind {
	case "direction-image":
		images = 1
		if g.Target == nil || in.Source.Shot != nil || in.Source.Usage != nil {
			return invalid("视觉方向需要一个明确辅助对象")
		}
	case "shot-image":
		images = 1
		if in.Source.Shot == nil {
			return invalid("画格需要一个已确认镜头")
		}
	case "shot-video":
		videos = 1
		if in.Source.Shot == nil || g.ImageBinding == nil || g.Video == nil {
			return invalid("视频需要一个镜头和已批准首帧")
		}
	case "speech-segment":
		audio = 1
		if g.Target == nil || g.Speech == nil || !filmDigestValid(g.ExpectedAudioDigest) {
			return invalid("配音需要已保存的一句和固定声线")
		}
	case "speech-assembly":
		if g.Target == nil || g.Document == nil || in.Source.Usage != nil {
			return invalid("拼接需要已保存采用与顺序的声音文档")
		}
	default:
		return invalid("未实现的制作种类")
	}
	if b.MaxSteps != 1 || b.MaxImages != images || b.MaxAudio != audio || b.MaxVideos != videos {
		return invalid("每次只授权一个输出；本地声音拼接没有供应商输出预算")
	}
	if images+videos > 0 && (strings.TrimSpace(g.Prompt) == "" || len(g.Prompt) > 32000) {
		return invalid("请保存明确的制作描述")
	}
	if images > 0 && g.Size != "1024x1024" && g.Size != "1536x1024" && g.Size != "1024x1536" {
		return invalid("图片尺寸尚未支持")
	}
	// In-process callers must obey exactly the same closed wire union as HTTP.
	raw, err := json.Marshal(g)
	if err != nil {
		return err
	}
	var round FilmGenerationV1
	if err = json.Unmarshal(raw, &round); err != nil {
		return err
	}
	if !reflect.DeepEqual(round, g) {
		return invalid("制作参数混入其他种类控制")
	}
	return nil
}
func validateFilmRun(run Run) error {
	f := run.FilmSelection
	if f == nil {
		return &RuntimeError{"FILM_UNAVAILABLE", "原制作没有冻结来源"}
	}
	if err := normalizeFilmRequest(run.Scope, f.Request); err != nil {
		return err
	}
	copy := *f
	copy.Digest = ""
	if f.Source.SchemaVersion != 1 || !filmDigestValid(f.Source.Digest) {
		return &RuntimeError{"FILM_UNAVAILABLE", "固定来源摘要缺失或无效"}
	}
	if f.Kind != "harness-film-selection" || f.SchemaVersion != 1 || f.Digest == "" || textRevisionHash(copy) != f.Digest || f.Scope != filmIdentity(run.Scope) || f.Request.RunID != run.ID || f.Request.SessionID != run.SessionID || f.Request.BranchID != run.Scope.BranchID || f.Request.Budget != run.Budget || run.Modality != filmModality(f.Request.Generation.Kind) || run.Mode != "delegate" || !run.Scope.AllowGeneration || len(run.Scope.ObjectIDs) != 1 || len(run.Scope.AllowedTools) != 0 || run.PlanRevision != 1 || run.Brief != nil || run.FrozenPrompt != nil || run.Method != nil || run.ImageEdit != nil || run.Experiment != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil || run.SkillRef != "" || f.ExecutionDigest != filmExecutionDigest(run) {
		return &RuntimeError{"FILM_UNAVAILABLE", "原制作的完整冻结身份不一致"}
	}
	if f.Source.Identity != (domain.FilmIdentityV1{WorkspaceID: run.Scope.WorkspaceID, ProjectID: run.Scope.ProjectID, BranchID: run.Scope.BranchID}) || !reflect.DeepEqual(f.Source.Selection, f.Request.Source) || !reflect.DeepEqual(f.Source.Dependencies, filmDependencies(f.Request.Generation)) {
		return &RuntimeError{"FILM_UNAVAILABLE", "固定来源与原创建请求不一致"}
	}
	return nil
}

func filmExecutionDigest(run Run) string {
	return textRevisionHash(struct {
		Goal                     string
		Modality                 string
		Scope                    Scope
		Budget                   Budget
		Size                     string
		Prompt                   PromptDefinition
		Speech                   *gateway.SpeechInput
		SpeechSegment            *FrozenSpeechSegment
		SpeechAssembly           *FrozenSpeechAssembly
		Video                    *gateway.VideoInput
		References               []FrozenReferenceInput
		ReferenceModel           string
		ReferenceConfigurationID string
	}{run.Goal, run.Modality, run.Scope, run.Budget, run.Size, run.Prompt, run.Speech, run.SpeechSegment, run.SpeechAssembly, run.Video, run.ReferenceInputs, run.ReferenceModel, run.ReferenceConfigurationID})
}
