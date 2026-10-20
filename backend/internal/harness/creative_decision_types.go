package harness

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"io"
	"strings"
	"time"
)

type CreativeSelectorV1 struct {
	Kind            string `json:"kind"`
	OptionSetDigest string `json:"optionSetDigest"`
	OptionID        string `json:"optionId"`
}
type CreativeProfileV1 struct {
	Mode      string              `json:"mode"`
	DeciderID string              `json:"deciderId"`
	Selector  *CreativeSelectorV1 `json:"selector"`
}
type CreativeOptionV1 struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	Description     string   `json:"description"`
	Value           string   `json:"value"`
	EvidenceTakeIDs []string `json:"evidenceTakeIds"`
}
type CreativeRejectionV1 struct {
	OptionID        string `json:"optionId"`
	Reason          string `json:"reason"`
	ReopenCondition string `json:"reopenCondition"`
}
type CreativeCreateV1 struct {
	PlanID               string             `json:"planId"`
	ExpectedPlanRevision int64              `json:"expectedPlanRevision"`
	TaskID               string             `json:"taskId"`
	ExpectedTaskRevision int64              `json:"expectedTaskRevision"`
	Matter               string             `json:"matter"`
	Question             string             `json:"question"`
	Options              []CreativeOptionV1 `json:"options"`
	Profile              CreativeProfileV1  `json:"profile"`
}
type CreativeCommandV1 struct {
	SchemaVersion           int                   `json:"schemaVersion"`
	MessageID               string                `json:"messageId"`
	BranchID                string                `json:"branchId"`
	RequestID               string                `json:"requestId"`
	ExpectedRevision        int64                 `json:"expectedRevision"`
	Action                  string                `json:"action"`
	Create                  *CreativeCreateV1     `json:"create,omitempty"`
	ExpectedPlanRevision    int64                 `json:"expectedPlanRevision,omitempty"`
	ExpectedTaskRevision    int64                 `json:"expectedTaskRevision,omitempty"`
	ExpectedProfileRevision int64                 `json:"expectedProfileRevision,omitempty"`
	OptionID                string                `json:"optionId,omitempty"`
	Reason                  string                `json:"reason,omitempty"`
	Rejections              []CreativeRejectionV1 `json:"rejections,omitempty"`
	DeciderID               string                `json:"deciderId,omitempty"`
	Profile                 *CreativeProfileV1    `json:"profile,omitempty"`
}
type CreativeIdentityV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type CreativeEvidenceV1 struct {
	TakeID   string `json:"takeId"`
	Revision int64  `json:"revision"`
	AssetID  string `json:"assetId"`
	SHA256   string `json:"sha256"`
}
type CreativeRecordV1 struct {
	SchemaVersion     int                   `json:"schemaVersion"`
	ID                string                `json:"id"`
	Revision          int64                 `json:"revision"`
	Scope             CreativeIdentityV1    `json:"scope"`
	PlanID            string                `json:"planId"`
	PlanRevision      int64                 `json:"planRevision"`
	TaskID            string                `json:"taskId"`
	Generation        int                   `json:"generation"`
	RunID             string                `json:"runId"`
	EntityID          string                `json:"entityId"`
	TargetRevision    int64                 `json:"targetRevision"`
	Matter            string                `json:"matter"`
	Question          string                `json:"question"`
	Options           []CreativeOptionV1    `json:"options"`
	OptionSetDigest   string                `json:"optionSetDigest"`
	Profile           CreativeProfileV1     `json:"profile"`
	ProfileRevision   int64                 `json:"profileRevision"`
	SourceDigest      string                `json:"sourceDigest"`
	Evidence          []CreativeEvidenceV1  `json:"evidence"`
	State             string                `json:"state"`
	EffectiveState    string                `json:"effectiveState"`
	InvalidationCode  string                `json:"invalidationCode"`
	SelectedOptionID  string                `json:"selectedOptionId"`
	Rejections        []CreativeRejectionV1 `json:"rejections"`
	ResolutionActorID string                `json:"resolutionActorId"`
	ResolutionKind    string                `json:"resolutionKind"`
	ResolutionReason  string                `json:"resolutionReason"`
	Consumed          bool                  `json:"consumed"`
	CreatedAt         time.Time             `json:"createdAt"`
	UpdatedAt         time.Time             `json:"updatedAt"`
}
type CreativeReceiptV1 struct {
	SchemaVersion    int                `json:"schemaVersion"`
	Kind             string             `json:"kind"`
	State            string             `json:"state"`
	Scope            CreativeIdentityV1 `json:"scope"`
	MessageID        string             `json:"messageId"`
	RequestID        string             `json:"requestId"`
	Command          *CreativeCommandV1 `json:"command"`
	CanonicalRequest *string            `json:"canonicalRequest"`
	RequestHash      *string            `json:"requestHash"`
	Record           *CreativeRecordV1  `json:"record"`
	Code             string             `json:"code"`
	Message          string             `json:"message"`
	RecordedAt       *time.Time         `json:"recordedAt"`
}
type CreativePinV1 struct {
	RequestID       string `json:"requestId"`
	Revision        int64  `json:"revision"`
	ProfileRevision int64  `json:"profileRevision"`
	OptionID        string `json:"optionId"`
	Digest          string `json:"digest"`
	Content         string `json:"content"`
}

func creativeError(code, msg string) error { return &RuntimeError{Code: code, Message: msg} }
func creativeIdentity(s Scope) CreativeIdentityV1 {
	return CreativeIdentityV1{s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID}
}
func creativeUUID(s string) bool {
	u, e := uuid.Parse(s)
	return e == nil && u.String() == s && u != uuid.Nil
}
func creativeText(s string, max int) bool { return strings.TrimSpace(s) != "" && len([]rune(s)) <= max }
func creativeMatter(s string) bool        { return s == "visual.palette" || s == "visual.lighting" }

// Token walk rejects duplicate object keys and null except the explicit selector.
func creativeJSON(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var walk func(string) error
	walk = func(key string) error {
		v, e := d.Token()
		if e != nil {
			return e
		}
		if v == nil && key != "selector" {
			return fmt.Errorf("null forbidden: %s", key)
		}
		del, ok := v.(json.Delim)
		if !ok {
			return nil
		}
		switch del {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				name := k.(string)
				if seen[name] {
					return fmt.Errorf("duplicate key: %s", name)
				}
				seen[name] = true
				if e = walk(name); e != nil {
					return e
				}
			}
			if key == "profile" && !seen["selector"] {
				return fmt.Errorf("selector must be explicit")
			}
		case '[':
			for d.More() {
				if e = walk(""); e != nil {
					return e
				}
			}
		default:
			return fmt.Errorf("invalid delimiter")
		}
		_, e = d.Token()
		return e
	}
	if e := walk(""); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(out)
}
func (c *CreativeCommandV1) UnmarshalJSON(raw []byte) error {
	type alias CreativeCommandV1
	var v alias
	if e := creativeJSON(raw, &v); e != nil {
		return e
	}
	*c = CreativeCommandV1(v)
	if e := creativeCommandShape(raw, *c); e != nil {
		return e
	}
	return c.validate()
}

func creativeShape(raw []byte, required, optional []string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, fmt.Errorf("expected object")
	}
	allowed := map[string]bool{}
	for _, k := range required {
		allowed[k] = true
		if _, ok := fields[k]; !ok {
			return nil, fmt.Errorf("required field: %s", k)
		}
	}
	for _, k := range optional {
		allowed[k] = true
	}
	for k := range fields {
		if !allowed[k] {
			return nil, fmt.Errorf("unexpected field: %s", k)
		}
	}
	return fields, nil
}
func creativeProfileShape(raw []byte) error {
	f, e := creativeShape(raw, []string{"mode", "deciderId", "selector"}, nil)
	if e != nil {
		return e
	}
	if string(f["selector"]) != "null" {
		_, e = creativeShape(f["selector"], []string{"kind", "optionSetDigest", "optionId"}, nil)
	}
	return e
}
func creativeCommandShape(raw []byte, c CreativeCommandV1) error {
	required := []string{"schemaVersion", "messageId", "branchId", "requestId", "expectedRevision", "action"}
	optional := []string{}
	if c.Action == "create" {
		required = append(required, "create")
	} else {
		required = append(required, "expectedPlanRevision", "expectedTaskRevision", "expectedProfileRevision")
		switch c.Action {
		case "choose":
			required = append(required, "optionId")
			optional = append(optional, "reason")
		case "reject-options":
			required = append(required, "rejections")
		case "delegate":
			required = append(required, "deciderId", "reason")
		case "configure":
			required = append(required, "profile", "reason")
		case "defer", "cancel", "reopen":
			required = append(required, "reason")
		}
	}
	f, e := creativeShape(raw, required, optional)
	if e != nil {
		return e
	}
	if c.Action == "create" {
		v, e := creativeShape(f["create"], []string{"planId", "expectedPlanRevision", "taskId", "expectedTaskRevision", "matter", "question", "options", "profile"}, nil)
		if e != nil {
			return e
		}
		if e = creativeProfileShape(v["profile"]); e != nil {
			return e
		}
		var opts []json.RawMessage
		if e = json.Unmarshal(v["options"], &opts); e != nil {
			return e
		}
		for _, o := range opts {
			if _, e = creativeShape(o, []string{"id", "label", "description", "value", "evidenceTakeIds"}, nil); e != nil {
				return e
			}
		}
	}
	if c.Action == "configure" {
		return creativeProfileShape(f["profile"])
	}
	if c.Action == "reject-options" {
		var rows []json.RawMessage
		if e = json.Unmarshal(f["rejections"], &rows); e != nil {
			return e
		}
		for _, r := range rows {
			if _, e = creativeShape(r, []string{"optionId", "reason", "reopenCondition"}, nil); e != nil {
				return e
			}
		}
	}
	return nil
}
func validateCreativeProfileShape(p CreativeProfileV1) error {
	if !creativeUUID(p.DeciderID) {
		return creativeError("DECISION_INVALID", "决定者身份无效")
	}
	switch p.Mode {
	case "human-required", "offer-options":
		if p.Selector != nil {
			return creativeError("CONTROL_SELECTOR_UNSUPPORTED", "人选模式不能配置自动选择")
		}
	case "autonomous":
		if p.Selector == nil || p.Selector.Kind != "declared-default" || !creativeUUID(p.Selector.OptionID) || len(p.Selector.OptionSetDigest) != 64 || strings.ToLower(p.Selector.OptionSetDigest) != p.Selector.OptionSetDigest {
			return creativeError("CONTROL_SELECTOR_UNSUPPORTED", "仅支持明确固定候选集的默认项")
		}
		if _, e := hex.DecodeString(p.Selector.OptionSetDigest); e != nil {
			return creativeError("CONTROL_SELECTOR_UNSUPPORTED", "候选集摘要无效")
		}
	default:
		return creativeError("CONTROL_SELECTOR_UNSUPPORTED", "不支持这个决定模式")
	}
	return nil
}
func validateCreativeProfile(p CreativeProfileV1, options []CreativeOptionV1) error {
	if e := validateCreativeProfileShape(p); e != nil {
		return e
	}
	if p.Mode == "autonomous" {
		if p.Selector.OptionSetDigest != imageHash(marshal(options)) {
			return creativeError("CONTROL_SELECTOR_UNSUPPORTED", "固定候选集摘要不一致")
		}
		found := false
		for _, o := range options {
			found = found || o.ID == p.Selector.OptionID
		}
		if !found {
			return creativeError("CONTROL_SELECTOR_UNSUPPORTED", "默认项不存在")
		}
	}
	return nil
}
func (c CreativeCommandV1) validate() error {
	bad := func() error { return creativeError("DECISION_INVALID", "决定命令字段或范围无效") }
	if c.SchemaVersion != 1 || !creativeUUID(c.MessageID) || !creativeUUID(c.BranchID) || !creativeUUID(c.RequestID) || len([]rune(c.Reason)) > 2000 {
		return bad()
	}
	if c.Action == "create" {
		v := c.Create
		if v == nil || c.ExpectedRevision != 0 || c.ExpectedPlanRevision != 0 || c.ExpectedTaskRevision != 0 || c.ExpectedProfileRevision != 0 || c.OptionID != "" || c.Reason != "" || c.Rejections != nil || c.DeciderID != "" || c.Profile != nil {
			return bad()
		}
		if !creativeUUID(v.PlanID) || !creativeUUID(v.TaskID) || v.ExpectedPlanRevision < 1 || v.ExpectedTaskRevision < 1 || !creativeMatter(v.Matter) || !creativeText(v.Question, 2000) || len(v.Options) < 2 || len(v.Options) > 8 {
			return bad()
		}
		ids := map[string]bool{}
		for _, o := range v.Options {
			if !creativeUUID(o.ID) || ids[o.ID] || !creativeText(o.Label, 120) || len([]rune(o.Description)) > 2000 || !creativeText(o.Value, 1000) || o.EvidenceTakeIDs == nil || len(o.EvidenceTakeIDs) > 8 {
				return bad()
			}
			ids[o.ID] = true
			seen := map[string]bool{}
			for _, id := range o.EvidenceTakeIDs {
				if !creativeUUID(id) || seen[id] {
					return bad()
				}
				seen[id] = true
			}
		}
		return validateCreativeProfile(v.Profile, v.Options)
	}
	if c.Create != nil || c.ExpectedRevision < 1 || c.ExpectedPlanRevision < 1 || c.ExpectedTaskRevision < 1 || c.ExpectedProfileRevision < 1 {
		return bad()
	}
	if c.Action != "choose" && c.OptionID != "" || c.Action != "reject-options" && c.Rejections != nil || c.Action != "delegate" && c.DeciderID != "" || c.Action != "configure" && c.Profile != nil {
		return bad()
	}
	switch c.Action {
	case "choose":
		if !creativeUUID(c.OptionID) {
			return bad()
		}
	case "reject-options":
		if len(c.Rejections) < 1 || len(c.Rejections) > 8 {
			return bad()
		}
		seen := map[string]bool{}
		for _, v := range c.Rejections {
			if !creativeUUID(v.OptionID) || seen[v.OptionID] || !creativeText(v.Reason, 1000) || !creativeText(v.ReopenCondition, 1000) {
				return bad()
			}
			seen[v.OptionID] = true
		}
	case "delegate":
		if !creativeUUID(c.DeciderID) || !creativeText(c.Reason, 2000) {
			return bad()
		}
	case "configure":
		if c.Profile == nil || !creativeText(c.Reason, 2000) {
			return bad()
		}
		return validateCreativeProfileShape(*c.Profile)
	case "defer", "cancel", "reopen":
		if !creativeText(c.Reason, 2000) {
			return bad()
		}
	default:
		return bad()
	}
	return nil
}
