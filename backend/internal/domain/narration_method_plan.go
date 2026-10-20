package domain

import (
	"encoding/json"
	"github.com/google/uuid"
)

const NarrationMethodProfileV1 = "narration-caption-v1"

// Limits are independent authorizations, not interchangeable credits. Reading
// previews/receipts and listening to existing bytes consume none of them.
type NarrationMethodBudgetV1 struct {
	MaxTTSOperations   int   `json:"maxTTSOperations"`
	MaxASROperations   int   `json:"maxASROperations"`
	MaxASRMilliseconds int64 `json:"maxASRMilliseconds"`
	MaxLocalMixes      int   `json:"maxLocalMixes"`
	MaxCommands        int   `json:"maxCommands"`
	MaxDurationSeconds int   `json:"maxDurationSeconds"`
}

func (v NarrationMethodBudgetV1) Validate() error {
	if v.MaxTTSOperations < 0 || v.MaxTTSOperations > 480 || v.MaxASROperations < 0 || v.MaxASROperations > 481 || v.MaxASRMilliseconds < 0 || v.MaxASRMilliseconds > 240500000 || v.MaxLocalMixes < 1 || v.MaxLocalMixes > 100 || v.MaxCommands < 1 || v.MaxCommands > 4096 || v.MaxDurationSeconds < 60 || v.MaxDurationSeconds > 86400 || (v.MaxASROperations == 0) != (v.MaxASRMilliseconds == 0) {
		return E("narration_budget_invalid", "请分别核对本次配音、转录、转录时长、本地混音与修改上限")
	}
	return nil
}
func (v *NarrationMethodBudgetV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMethodBudgetV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"maxTTSOperations", "maxASROperations", "maxASRMilliseconds", "maxLocalMixes", "maxCommands", "maxDurationSeconds"}, nil); e != nil {
		return e
	}
	*v = NarrationMethodBudgetV1(p)
	return v.Validate()
}

type NarrationMethodInitialPlanV1 struct {
	SchemaVersion          int                                `json:"schemaVersion"`
	Kind                   string                             `json:"kind"`
	InvocationID           string                             `json:"invocationId"`
	Input                  NarrationMethodInputV1             `json:"input"`
	Source                 NarrationMethodSourceSnapshotV1    `json:"source"`
	SourceDigest           string                             `json:"sourceDigest"`
	Budget                 NarrationMethodBudgetV1            `json:"budget"`
	MaxConcurrent          int                                `json:"maxConcurrent"`
	OutputEntityID         string                             `json:"outputEntityId"`
	SpeechDocumentID       string                             `json:"speechDocumentId"`
	Stages                 []NarrationMethodStageDefinitionV1 `json:"stages"`
	InitialASRRequired     bool                               `json:"initialASRRequired"`
	InitialASRMilliseconds int64                              `json:"initialASRMilliseconds"`
	Digest                 string                             `json:"digest"`
}

func NarrationMethodDerivedID(parent, purpose, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo/narration-caption/v1/"+parent+"/"+purpose+"/"+key)).String()
}
func CompileNarrationMethodInitialPlanV1(id string, input NarrationMethodInputV1, source NarrationMethodSourceSnapshotV1, budget NarrationMethodBudgetV1, concurrent int) (NarrationMethodInitialPlanV1, error) {
	var out NarrationMethodInitialPlanV1
	if !ValidProjectRecipeID(id) || concurrent < 1 || concurrent > 4 {
		return out, E("narration_method_invalid", "请核对本次制作身份与同时制作上限")
	}
	if e := input.Validate(); e != nil {
		return out, e
	}
	if e := budget.Validate(); e != nil {
		return out, e
	}
	sourceDigest, e := NarrationSourceSnapshotDigestV1(source)
	if e != nil {
		return out, e
	}
	a, _ := json.Marshal(input.Source)
	b, _ := json.Marshal(source.Selection)
	if string(a) != string(b) {
		return out, E("narration_source_changed", "当前输入与已核对原件不一致")
	}
	if input.OutputMode == "dub" && (budget.MaxTTSOperations < 1 || budget.MaxASROperations < 1) {
		return out, E("narration_budget_invalid", "配音字幕至少需要明确一次本句制作与声音对齐额度")
	}
	initialASR := source.Media != nil && source.Transcript == nil
	if !initialASR {
		if _, e := NarrationInitialTextDraftV1(id, source, nil); e != nil {
			return out, e
		}
	}
	ms := int64(0)
	if initialASR {
		ms = source.Media.EndMS - source.Media.StartMS
		if budget.MaxASROperations < 1 || budget.MaxASRMilliseconds < ms {
			return out, E("narration_budget_invalid", "当前转录额度不覆盖本次明确选择的原件范围")
		}
	}
	// Reject unsupported language before any durable or paid action. This is the
	// existing ASR language set, not an unverified provider language promise.
	valid := false
	for _, language := range []string{"zh", "yue", "en", "ja", "ko", "th", "vi", "id", "ms", "fil", "ar", "tr", "fr", "de", "es", "it", "pt", "pl", "ru", "uk"} {
		if input.Language == language {
			valid = true
		}
	}
	if !valid {
		return out, E("narration_input_invalid", "请选择当前转录服务支持的原内容语言")
	}
	out = NarrationMethodInitialPlanV1{SchemaVersion: 1, Kind: "narration-method-plan", InvocationID: id, Input: input, Source: source, SourceDigest: sourceDigest, Budget: budget, MaxConcurrent: concurrent, OutputEntityID: NarrationMethodDerivedID(id, "entity", "audio"), SpeechDocumentID: NarrationMethodDerivedID(id, "document", "speech"), Stages: NarrationMethodStageDefinitionsV1(), InitialASRRequired: initialASR, InitialASRMilliseconds: ms}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = ScriptHash(string(raw))
	// The result owns its frozen inputs. UI/editor mutation cannot alter a plan
	// that has already been checked and compared by the server.
	raw, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	var copied NarrationMethodInitialPlanV1
	e = json.Unmarshal(raw, &copied)
	return copied, e
}
