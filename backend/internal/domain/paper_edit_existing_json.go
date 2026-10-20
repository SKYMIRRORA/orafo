package domain

import "encoding/json"

func paperExistingObject(raw []byte, out any, required []string) error {
	if e := decodeTextRevisionObject(raw, out, required, nil); e != nil {
		return E("invalid_argument", "已有节目纸剪 JSON 缺少字段、含重复或未知字段、或文字无效")
	}
	return nil
}
func (v *PaperExistingRequest) UnmarshalJSON(b []byte) error {
	type plain PaperExistingRequest
	return paperExistingObject(b, (*plain)(v), []string{"schemaVersion", "commandId", "branchId", "targetUsageId", "transcriptId", "transcriptRevision", "segmentId", "mode", "trackIds", "companions"})
}
func (v *PaperExistingCompanion) UnmarshalJSON(b []byte) error {
	type plain PaperExistingCompanion
	return paperExistingObject(b, (*plain)(v), []string{"usageId", "strategy"})
}
func (v *PaperExistingPlan) UnmarshalJSON(b []byte) error {
	type plain PaperExistingPlan
	return paperExistingObject(b, (*plain)(v), []string{"kind", "schemaVersion", "compilerVersion", "scope", "request", "source", "cut", "effects", "changes", "diagnostics", "removedTargetDurationTick", "programDurationBeforeTick", "programDurationAfterTick", "actualProgramDurationDelta", "inputDigest", "digest"})
}
func (v *PaperExistingUndoRequest) UnmarshalJSON(b []byte) error {
	type plain PaperExistingUndoRequest
	return paperExistingObject(b, (*plain)(v), []string{"schemaVersion", "commandId", "branchId", "originalCommandId"})
}
func (v *PaperExistingUndoPlan) UnmarshalJSON(b []byte) error {
	type plain PaperExistingUndoPlan
	return paperExistingObject(b, (*plain)(v), []string{"kind", "schemaVersion", "compilerVersion", "scope", "request", "originalPlanDigest", "changes", "digest"})
}
func DecodePaperExistingPayload(raw []byte) (PaperExistingPlan, error) {
	var v struct {
		Plan PaperExistingPlan `json:"plan"`
	}
	e := paperExistingObject(raw, &v, []string{"plan"})
	return v.Plan, e
}
func DecodePaperExistingUndoPayload(raw []byte) (PaperExistingUndoPlan, error) {
	var v struct {
		Plan PaperExistingUndoPlan `json:"plan"`
	}
	e := paperExistingObject(raw, &v, []string{"plan"})
	return v.Plan, e
}
func CanonicalPaperExistingPayload(kind string, raw []byte) (json.RawMessage, error) {
	if kind == PaperExistingApply {
		p, e := DecodePaperExistingPayload(raw)
		if e != nil {
			return nil, e
		}
		return json.Marshal(struct {
			Plan PaperExistingPlan `json:"plan"`
		}{p})
	}
	if kind == PaperExistingUndo {
		p, e := DecodePaperExistingUndoPayload(raw)
		if e != nil {
			return nil, e
		}
		return json.Marshal(struct {
			Plan PaperExistingUndoPlan `json:"plan"`
		}{p})
	}
	return nil, E("invalid_argument", "不是已有节目纸剪命令")
}
