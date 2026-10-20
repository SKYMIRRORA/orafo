package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"unicode/utf8"
)

// Strict decoding is limited to this new contract. Existing command wire formats
// are not globally changed. Missing/null text is never interpreted as clearing it.
func textRevisionJSONValue(d *json.Decoder) error {
	token, e := d.Token()
	if e != nil {
		return e
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, e := d.Token()
			if e != nil {
				return e
			}
			s, ok := key.(string)
			if !ok || seen[s] {
				return E("invalid_argument", "文字修订 JSON 字段重复或无效")
			}
			seen[s] = true
			if e = textRevisionJSONValue(d); e != nil {
				return e
			}
		}
		end, e := d.Token()
		if e != nil || end != json.Delim('}') {
			return E("invalid_argument", "文字修订 JSON 对象不完整")
		}
	case '[':
		for d.More() {
			if e = textRevisionJSONValue(d); e != nil {
				return e
			}
		}
		end, e := d.Token()
		if e != nil || end != json.Delim(']') {
			return E("invalid_argument", "文字修订 JSON 数组不完整")
		}
	default:
		return E("invalid_argument", "文字修订 JSON 格式无效")
	}
	return nil
}

// encoding/json replaces unpaired escaped UTF-16 surrogates. Reject those before
// it decodes strings; legitimate replacement characters and paired emoji remain valid.
func textRevisionEscapedScalars(raw []byte) error {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		i++
		for i < len(raw) && raw[i] != '"' {
			if raw[i] != '\\' {
				i++
				continue
			}
			i++
			if i >= len(raw) {
				break
			}
			if raw[i] != 'u' {
				i++
				continue
			}
			if i+4 >= len(raw) {
				return E("invalid_argument", "文字修订 Unicode 转义不完整")
			}
			n, e := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
			if e != nil {
				return E("invalid_argument", "文字修订 Unicode 转义无效")
			}
			i += 5
			if n >= 0xD800 && n <= 0xDBFF {
				if i+5 >= len(raw) || raw[i] != '\\' || raw[i+1] != 'u' {
					return E("invalid_argument", "文字修订不接受未配对的 Unicode 代理项")
				}
				low, e := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
				if e != nil || low < 0xDC00 || low > 0xDFFF {
					return E("invalid_argument", "文字修订不接受未配对的 Unicode 代理项")
				}
				i += 6
			} else if n >= 0xDC00 && n <= 0xDFFF {
				return E("invalid_argument", "文字修订不接受未配对的 Unicode 代理项")
			}
		}
	}
	return nil
}
func decodeTextRevisionObject(raw []byte, out any, required, optional []string) error {
	if !utf8.Valid(raw) {
		return E("invalid_argument", "文字修订 JSON 必须是有效 UTF-8")
	}
	if e := textRevisionEscapedScalars(raw); e != nil {
		return e
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if e := textRevisionJSONValue(decoder); e != nil {
		return e
	}
	if _, e := decoder.Token(); e != io.EOF {
		return E("invalid_argument", "只接受一个文字修订 JSON 对象")
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil || fields == nil {
		return E("invalid_argument", "需要明确的文字修订对象")
	}
	allowed := map[string]bool{}
	for _, k := range append(append([]string{}, required...), optional...) {
		allowed[k] = true
	}
	for k, v := range fields {
		if !allowed[k] || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return E("invalid_argument", "文字修订含未知字段或 null")
		}
	}
	for _, k := range required {
		if _, ok := fields[k]; !ok {
			return E("invalid_argument", "文字修订缺少必填字段 "+k)
		}
	}
	if e := json.Unmarshal(raw, out); e != nil {
		return E("invalid_argument", "文字修订字段类型无效")
	}
	return nil
}
func (v *TextRevisionTarget) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionTarget
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"kind", "resourceId"}, []string{"partId"})
}
func (v *SpeechRevisionTarget) UnmarshalJSON(raw []byte) error {
	type plain SpeechRevisionTarget
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"documentId", "segmentId"}, nil)
}
func (v *TextRevisionEdit) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionEdit
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"target", "expectedRevision", "beforeSHA256", "after"}, nil)
}

// SpeechRevisionMark embeds a target; a dedicated flat shape prevents the embedded
// UnmarshalJSON method from swallowing expectedRevision.
func (v *SpeechRevisionMark) UnmarshalJSON(raw []byte) error {
	var w struct {
		DocumentID       string `json:"documentId"`
		SegmentID        string `json:"segmentId"`
		ExpectedRevision int64  `json:"expectedRevision"`
	}
	if e := decodeTextRevisionObject(raw, &w, []string{"documentId", "segmentId", "expectedRevision"}, nil); e != nil {
		return e
	}
	*v = SpeechRevisionMark{SpeechRevisionTarget: SpeechRevisionTarget{DocumentID: w.DocumentID, SegmentID: w.SegmentID}, ExpectedRevision: w.ExpectedRevision}
	return nil
}
func (v *TextRevisionRequestV1) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionRequestV1
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"proposalId", "branchId", "changes", "speechMarks"}, nil)
}
func (v *TextRevisionScope) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionScope
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"workspaceId", "projectId", "branchId", "actorId", "targets", "speechSegments"}, nil)
}
func (v *TextRevisionChange) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionChange
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"target", "label", "location", "beforeRevision", "beforeContentRevision", "sourceIdentitySHA256", "before", "after", "beforeSHA256", "afterSHA256"}, []string{"ownerEntityId"})
}
func (v *TextRevisionSpeechUpdate) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionSpeechUpdate
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"target", "beforeRevision", "contentRevision", "textSHA256", "selectedTakeId", "selectedDigest", "beforeNeedsReview", "afterNeedsReview", "linkedTargets", "linkProofSHA256"}, nil)
}
func (v *TextRevisionDiagnostic) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionDiagnostic
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"code", "severity", "message"}, []string{"target"})
}
func (v *TextRevisionPlanV1) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionPlanV1
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"kind", "schemaVersion", "proposalId", "scope", "changes", "speechUpdates", "diagnostics", "digest"}, nil)
}

// Decode only the new command contract strictly; older command decoding is unchanged.
func DecodeTextRevisionCommand(raw []byte) (Command, error) {
	var out Command
	if e := decodeTextRevisionObject(raw, &out, []string{"commandId", "type", "schemaVersion", "workspaceId", "projectId", "branchId", "actor", "scope", "expectedRevisions", "payload", "correlationId"}, []string{"causationId", "editLeases"}); e != nil {
		return out, e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return out, e
	}
	if e := decodeTextRevisionObject(fields["actor"], &out.Actor, []string{"kind", "id"}, nil); e != nil {
		return out, e
	}
	if e := decodeTextRevisionObject(fields["scope"], &out.Scope, []string{"entityIds"}, []string{"assetIds", "usageIds", "boardItemIds"}); e != nil {
		return out, e
	}
	return out, nil
}
func DecodeTextRevisionApplyPayload(raw []byte) (TextRevisionPlanV1, error) {
	var v struct {
		Plan TextRevisionPlanV1 `json:"plan"`
	}
	e := decodeTextRevisionObject(raw, &v, []string{"plan"}, nil)
	return v.Plan, e
}

type TextRevisionUndoPayload struct {
	CommandID          string `json:"commandId"`
	ExpectedUndoDigest string `json:"expectedUndoDigest"`
}

func DecodeTextRevisionUndoPayload(raw []byte) (TextRevisionUndoPayload, error) {
	var v TextRevisionUndoPayload
	e := decodeTextRevisionObject(raw, &v, []string{"commandId", "expectedUndoDigest"}, nil)
	return v, e
}
