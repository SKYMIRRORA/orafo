package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

const AssetUseAlgorithm = "asset-use-v1"
const AssetUseMaxRecords = 5000
const AssetUseMaxBatchBytes = 8 << 20

var assetUseInstantPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

type AssetUseProof struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url"`
}
type AssetUsePurposes struct {
	Mode   string   `json:"mode"`
	Values []string `json:"values"`
}
type AssetUseExpiry struct {
	Mode string `json:"mode"`
	At   string `json:"at"`
}
type AssetUseValues struct {
	SchemaVersion        int              `json:"schemaVersion"`
	SourceName           string           `json:"sourceName"`
	SourceURL            string           `json:"sourceUrl"`
	Creator              string           `json:"creator"`
	SourceNotes          string           `json:"sourceNotes"`
	Proofs               []AssetUseProof  `json:"proofs"`
	Purposes             AssetUsePurposes `json:"purposes"`
	CommercialUse        string           `json:"commercialUse"`
	OriginalDistribution string           `json:"originalDistribution"`
	ValidFrom            string           `json:"validFrom"`
	Expiry               AssetUseExpiry   `json:"expiry"`
	TimeZone             string           `json:"timeZone"`
	RestrictionsText     string           `json:"restrictionsText"`
}
type AssetUseIdentity struct {
	AssetID string `json:"assetId"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}
type AssetUseSourceAudit struct {
	SourceWorkspaceID  string `json:"sourceWorkspaceId"`
	SourceProjectID    string `json:"sourceProjectId"`
	SourceAssetID      string `json:"sourceAssetId"`
	SourceRecordID     string `json:"sourceRecordId"`
	SourceRevision     int64  `json:"sourceRevision"`
	SourceSHA256       string `json:"sourceSha256"`
	SourceSize         int64  `json:"sourceSize"`
	SourceValuesDigest string `json:"sourceValuesDigest"`
	SourceRegisteredBy string `json:"sourceRegisteredBy"`
	SourceRegisteredAt string `json:"sourceRegisteredAt"`
	ArchiveSHA256      string `json:"archiveSha256"`
	ImportedBy         string `json:"importedBy"`
	ImportedAt         string `json:"importedAt"`
}
type AssetUseRecord struct {
	ID              string                `json:"id"`
	WorkspaceID     string                `json:"workspaceId"`
	ProjectID       string                `json:"projectId"`
	AssetID         string                `json:"assetId"`
	SHA256          string                `json:"sha256"`
	Size            int64                 `json:"size"`
	Revision        int64                 `json:"revision"`
	Values          AssetUseValues        `json:"values"`
	ValuesDigest    string                `json:"valuesDigest"`
	RegisteredBy    string                `json:"registeredBy"`
	RegisteredAt    string                `json:"registeredAt"`
	UpdatedAt       string                `json:"updatedAt"`
	ValidFromUTC    string                `json:"validFromUtc"`
	ExpiresAtUTC    string                `json:"expiresAtUtc"`
	SourceAudit     []AssetUseSourceAudit `json:"sourceAudit"`
	ImportedPending bool                  `json:"importedPending"`
}
type AssetUseHistoryItem struct {
	ID        string         `json:"id"`
	CommandID string         `json:"commandId"`
	ActorID   string         `json:"actorId"`
	Reason    string         `json:"reason"`
	CreatedAt string         `json:"createdAt"`
	Record    AssetUseRecord `json:"record"`
}
type AssetUseHistoryPage struct {
	Items      []AssetUseHistoryItem `json:"items"`
	NextCursor string                `json:"nextCursor"`
}
type AssetUseContext struct {
	Purpose    string `json:"purpose"`
	Commercial string `json:"commercial"`
}
type AssetUseFinding struct {
	Code    string `json:"code"`
	Status  string `json:"status"`
	Field   string `json:"field"`
	Message string `json:"message"`
}
type AssetUseEvaluation struct {
	Findings     []AssetUseFinding `json:"findings"`
	NextChangeAt string            `json:"nextChangeAt"`
}

// Project archives must not silently discard a future policy field or audit
// identity. SQL heads and immutable events use the same complete typed shape.
func (r *AssetUseRecord) UnmarshalJSON(raw []byte) error {
	type plain AssetUseRecord
	var v plain
	if e := StrictAssetUseJSON(raw, &v); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	if len(fields) != reflect.TypeOf(plain{}).NumField() {
		return E("invalid_asset_use", "使用记录头字段缺失")
	}
	*r = AssetUseRecord(v)
	return nil
}

func (r *AssetUseSourceAudit) UnmarshalJSON(raw []byte) error {
	type plain AssetUseSourceAudit
	var v plain
	if e := StrictAssetUseJSON(raw, &v); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	if len(fields) != reflect.TypeOf(plain{}).NumField() {
		return E("invalid_asset_use", "使用记录来源审计字段缺失")
	}
	*r = AssetUseSourceAudit(v)
	return nil
}

func UnknownAssetUseValues() AssetUseValues {
	return AssetUseValues{SchemaVersion: 1, Proofs: []AssetUseProof{}, Purposes: AssetUsePurposes{Mode: "unspecified", Values: []string{}}, CommercialUse: "unspecified", OriginalDistribution: "unspecified", Expiry: AssetUseExpiry{Mode: "unspecified"}}
}
func AssetUseValuesDigest(v AssetUseValues) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func useText(v string, n int) bool {
	return utf8.ValidString(v) && !strings.ContainsRune(v, 0) && utf8.RuneCountInString(v) <= n
}
func useURL(v string) bool {
	if v == "" {
		return true
	}
	if !useText(v, 2048) || v != strings.TrimSpace(v) {
		return false
	}
	if strings.ContainsAny(v, "\\ \t\r\n\v\f") {
		return false
	}
	for _, r := range v {
		if r < 32 || r == 127 {
			return false
		}
	}
	u, e := url.Parse(v)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}

// StrictAssetUseJSON rejects unknown fields, duplicate keys, trailing values and
// invalid UTF-8 before encoding/json can silently replace or override them.
func StrictAssetUseJSON(raw []byte, dst any) error {
	if !utf8.Valid(raw) || len(raw) > 256<<10 {
		return E("invalid_asset_use", "使用记录编码或大小无效")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 32 {
			return fmt.Errorf("nesting")
		}
		t, e := d.Token()
		if e != nil {
			return e
		}
		if t == nil {
			return fmt.Errorf("null field")
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				s, ok := k.(string)
				if !ok || seen[s] {
					return fmt.Errorf("duplicate key")
				}
				seen[s] = true
				if e = walk(depth + 1); e != nil {
					return e
				}
			}
		case '[':
			for d.More() {
				if e = walk(depth + 1); e != nil {
					return e
				}
			}
		default:
			return fmt.Errorf("delimiter")
		}
		_, e = d.Token()
		return e
	}
	if e := walk(0); e != nil {
		return E("invalid_asset_use", "使用记录 JSON 无效或含重复字段")
	}
	if _, e := d.Token(); e != io.EOF {
		return E("invalid_asset_use", "使用记录不能含多个 JSON 值")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(dst); e != nil {
		return E("invalid_asset_use", "使用记录含未知字段或字段类型错误")
	}
	return nil
}
func (v *AssetUseValues) UnmarshalJSON(b []byte) error {
	type plain AssetUseValues
	var p plain
	if e := StrictAssetUseJSON(b, &p); e != nil {
		return e
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(b, &keys)
	if len(keys) != 13 {
		return E("invalid_asset_use", "使用记录字段缺失")
	}
	for _, key := range []string{"purposes", "expiry"} {
		var nested map[string]json.RawMessage
		_ = json.Unmarshal(keys[key], &nested)
		if len(nested) != 2 {
			return E("invalid_asset_use", "用途或期限字段缺失")
		}
	}
	var proofs []map[string]json.RawMessage
	_ = json.Unmarshal(keys["proofs"], &proofs)
	for _, proof := range proofs {
		if len(proof) != 4 {
			return E("invalid_asset_use", "证明字段缺失")
		}
	}
	*v = AssetUseValues(p)
	return ValidateAssetUseValues(*v)
}
func ValidateAssetUseValues(v AssetUseValues) error {
	bad := func() error { return E("invalid_asset_use", "来源记录、用途条件或时间格式无效") }
	if v.SchemaVersion != 1 || !useText(v.SourceName, 300) || !useText(v.Creator, 300) || !useText(v.SourceNotes, 4000) || !useText(v.RestrictionsText, 4000) || !useURL(v.SourceURL) || v.Proofs == nil || len(v.Proofs) > 10 || v.Purposes.Values == nil {
		return bad()
	}
	seen := map[string]bool{}
	for _, p := range v.Proofs {
		key := strings.ToLower(p.ID)
		if len(p.ID) != 36 || !ValidID(p.ID) || seen[key] || !useText(p.Title, 200) || strings.TrimSpace(p.Title) == "" || !useText(p.Text, 4000) || !useURL(p.URL) || (strings.TrimSpace(p.Text) == "" && p.URL == "") {
			return bad()
		}
		seen[key] = true
	}
	if !oneOf(v.Purposes.Mode, "unspecified", "unrestricted", "only") || (v.Purposes.Mode == "only" && len(v.Purposes.Values) == 0) || (v.Purposes.Mode != "only" && len(v.Purposes.Values) != 0) {
		return bad()
	}
	seen = map[string]bool{}
	for _, p := range v.Purposes.Values {
		if !oneOf(p, "internal_review", "client_delivery", "public_distribution") || seen[p] {
			return bad()
		}
		seen[p] = true
	}
	if !oneOf(v.CommercialUse, "unspecified", "allowed", "forbidden") || !oneOf(v.OriginalDistribution, "unspecified", "allowed", "forbidden") || !oneOf(v.Expiry.Mode, "unspecified", "none", "at") || (v.Expiry.Mode != "at" && v.Expiry.At != "") || (v.Expiry.Mode == "at" && v.Expiry.At == "") {
		return bad()
	}
	if !useText(v.TimeZone, 100) {
		return bad()
	}
	var loc *time.Location
	if v.TimeZone != "" {
		var e error
		loc, e = time.LoadLocation(v.TimeZone)
		if e != nil || v.TimeZone == "Local" {
			return bad()
		}
	}
	var start, end time.Time
	for i, s := range []string{v.ValidFrom, v.Expiry.At} {
		if s == "" {
			continue
		}
		if loc == nil || len(s) > 64 || !assetUseInstantPattern.MatchString(s) || strings.HasPrefix(s, "0000-") {
			return bad()
		}
		t, e := time.Parse(time.RFC3339Nano, s)
		if e != nil {
			return bad()
		}
		_, offset := t.Zone()
		_, real := t.In(loc).Zone()
		if offset != real {
			return E("invalid_asset_use", "时间偏移与所选时区在该时刻不一致")
		}
		if i == 0 {
			start = t
		} else {
			end = t
		}
	}
	if v.ValidFrom != "" && v.Expiry.Mode == "at" && !start.Before(end) {
		return bad()
	}
	b, e := json.Marshal(v)
	if e != nil || len(b) > 64<<10 {
		return E("invalid_asset_use", "使用记录最多 64 KiB")
	}
	return nil
}
func ValidateAssetUseContext(v AssetUseContext) error {
	if !oneOf(v.Purpose, "unspecified", "internal_review", "client_delivery", "public_distribution") || !oneOf(v.Commercial, "unspecified", "yes", "no") {
		return E("invalid_asset_use_context", "请明确本次交付用途和商业使用声明")
	}
	return nil
}
func AssetUseNormalizedTimes(v AssetUseValues) (string, string) {
	a, b := "", ""
	if t, e := time.Parse(time.RFC3339Nano, v.ValidFrom); e == nil {
		a = t.UTC().Format(time.RFC3339Nano)
	}
	if t, e := time.Parse(time.RFC3339Nano, v.Expiry.At); e == nil {
		b = t.UTC().Format(time.RFC3339Nano)
	}
	return a, b
}

// EvaluateAssetUse checks supplied declarations, never legal validity. It does
// not grant permission or consume exceptions; the delivery transaction does that.
func EvaluateAssetUse(r AssetUseRecord, c AssetUseContext, originalDistribution bool, now time.Time) AssetUseEvaluation {
	o := AssetUseEvaluation{Findings: []AssetUseFinding{}}
	add := func(code, status, field, message string) {
		o.Findings = append(o.Findings, AssetUseFinding{code, status, field, message})
	}
	if ValidateAssetUseValues(r.Values) != nil || ValidateAssetUseContext(c) != nil || r.ValuesDigest != AssetUseValuesDigest(r.Values) || !ValidID(r.AssetID) || !ValidSHA256(r.SHA256) || r.Size <= 0 || r.Revision < 1 {
		add("record_unavailable", "unavailable", "record", "使用记录身份或内容损坏，无法完成检查")
		return o
	}
	if r.RegisteredBy == "" {
		add("unregistered", "unknown", "record", "此原件尚未登记来源与使用条件")
		return o
	}
	v := r.Values
	if v.Purposes.Mode == "only" {
		if c.Purpose == "unspecified" {
			add("purpose_missing", "context_incomplete", "purpose", "先填写本次交付用途")
		} else {
			ok := false
			for _, x := range v.Purposes.Values {
				ok = ok || x == c.Purpose
			}
			if !ok {
				add("purpose_excluded", "conflict", "purposes", "本次用途不在用户记录的允许范围")
			} else {
				add("purpose_matches", "satisfied", "purposes", "本次用途符合已登记的显式条件")
			}
		}
	} else if v.Purposes.Mode == "unspecified" {
		add("purpose_unknown", "unknown", "purposes", "未登记用途范围")
	} else {
		add("purpose_unrestricted", "satisfied", "purposes", "用户记录未限定用途类别")
	}
	if v.CommercialUse == "forbidden" {
		if c.Commercial == "unspecified" {
			add("commercial_missing", "context_incomplete", "commercial", "先填写本次是否商业使用")
		} else if c.Commercial == "yes" {
			add("commercial_forbidden", "conflict", "commercialUse", "已登记条件禁止商业使用")
		} else {
			add("commercial_matches", "satisfied", "commercialUse", "本次非商业声明未与已登记条件冲突")
		}
	} else if v.CommercialUse == "allowed" {
		add("commercial_allowed", "satisfied", "commercialUse", "用户记录允许商业使用，真实性未经系统认证")
	} else {
		add("commercial_unknown", "unknown", "commercialUse", "未登记商业使用条件")
	}
	if originalDistribution {
		switch v.OriginalDistribution {
		case "forbidden":
			add("original_forbidden", "conflict", "originalDistribution", "已登记条件禁止提供此原件字节")
		case "allowed":
			add("original_allowed", "satisfied", "originalDistribution", "未发现与已登记原件分发条件冲突")
		default:
			add("original_unknown", "unknown", "originalDistribution", "未登记原件分发条件")
		}
	}
	next := func(t time.Time) {
		if t.After(now) && (o.NextChangeAt == "" || t.Before(mustUseTime(o.NextChangeAt))) {
			o.NextChangeAt = t.UTC().Format(time.RFC3339Nano)
		}
	}
	if v.ValidFrom != "" {
		t := mustUseTime(v.ValidFrom)
		if now.Before(t) {
			add("not_yet_valid", "not_yet_valid", "validFrom", "尚未到用户登记的生效时间")
			next(t)
		} else {
			add("valid_from_reached", "satisfied", "validFrom", "已到用户登记的生效时间")
		}
	}
	switch v.Expiry.Mode {
	case "at":
		t := mustUseTime(v.Expiry.At)
		if !now.Before(t) {
			add("expired", "expired", "expiry", "已到用户登记的截止时刻")
		} else {
			add("before_expiry", "satisfied", "expiry", "尚未到用户登记的截止时刻")
			next(t)
		}
	case "none":
		add("no_expiry_declared", "satisfied", "expiry", "用户明确记录无截止时间")
	default:
		add("expiry_unknown", "unknown", "expiry", "未登记使用期限")
	}
	if strings.TrimSpace(v.RestrictionsText) != "" {
		add("free_text_review", "manual_review", "restrictionsText", "本次交付需人工核对其他条件原文")
	}
	if r.ImportedPending && (v.Purposes.Mode != "unspecified" || v.CommercialUse == "allowed" || v.OriginalDistribution == "allowed" || v.Expiry.Mode == "none") {
		add("imported_allowance_review", "manual_review", "sourceAudit", "导入的来源允许项尚未在本工作区明确核对")
	}
	return o
}
func mustUseTime(s string) time.Time { t, _ := time.Parse(time.RFC3339Nano, s); return t }
