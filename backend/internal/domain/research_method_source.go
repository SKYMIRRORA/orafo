package domain

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const ResearchMethodMaxSourcesV1 = 16
const ResearchMethodMaxSelectedBytesV1 = 65536

type ResearchMethodSourceRangeV1 struct {
	Kind   string `json:"kind"`
	Start  *int   `json:"start,omitempty"`
	End    *int   `json:"end,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

func (v ResearchMethodSourceRangeV1) Validate() error {
	if v.Kind == "full" && v.Start == nil && v.End == nil && v.SHA256 == "" {
		return nil
	}
	if v.Kind == "range" && v.Start != nil && v.End != nil && *v.Start >= 0 && *v.End > *v.Start && ValidSHA256(v.SHA256) {
		return nil
	}
	return E("research_source_invalid", "资料范围需明确为全文或带原文校验的字符范围")
}
func (v *ResearchMethodSourceRangeV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodSourceRangeV1
	var p plain
	var k struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &k); e != nil {
		return e
	}
	keys := []string{"kind"}
	if k.Kind == "range" {
		keys = append(keys, "start", "end", "sha256")
	} else if k.Kind != "full" {
		return E("research_source_invalid", "资料范围类型无效")
	}
	if e := DecodeTextRevisionObjectStrict(raw, &p, keys, nil); e != nil {
		return e
	}
	*v = ResearchMethodSourceRangeV1(p)
	return v.Validate()
}

type ResearchMethodProvidedTextV1 struct {
	Text    string `json:"text"`
	Locator string `json:"locator"`
}
type ResearchMethodScriptSourceV1 struct {
	ScriptID string `json:"scriptId"`
	Revision int64  `json:"revision"`
	BlockID  string `json:"blockId"`
	SHA256   string `json:"sha256"`
}
type ResearchMethodAssetSourceV1 struct {
	AssetID string `json:"assetId"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Name    string `json:"name"`
}
type ResearchMethodSourceRefV1 struct {
	SourceID  string                        `json:"sourceId"`
	Label     string                        `json:"label"`
	Kind      string                        `json:"kind"`
	Selection ResearchMethodSourceRangeV1   `json:"selection"`
	Provided  *ResearchMethodProvidedTextV1 `json:"provided,omitempty"`
	Script    *ResearchMethodScriptSourceV1 `json:"script,omitempty"`
	Asset     *ResearchMethodAssetSourceV1  `json:"asset,omitempty"`
}

func researchText(v string, max int, blank bool) bool {
	return utf8.ValidString(v) && !strings.ContainsRune(v, 0) && len(v) <= max && (blank || strings.TrimSpace(v) != "")
}
func (v ResearchMethodSourceRefV1) Validate() error {
	bad := func() error {
		return E("research_source_invalid", "资料标识、实际类型与固定来源不完整")
	}
	if !ValidProjectRecipeID(v.SourceID) || !researchText(v.Label, 800, false) {
		return bad()
	}
	if e := v.Selection.Validate(); e != nil {
		return e
	}
	switch v.Kind {
	case "provided-text":
		if v.Provided == nil || v.Script != nil || v.Asset != nil || !researchText(v.Provided.Text, ScriptFileMaxBytes, false) || !researchText(v.Provided.Locator, 2000, true) {
			return bad()
		}
	case "script-revision":
		if v.Script == nil || v.Provided != nil || v.Asset != nil || !ValidProjectRecipeID(v.Script.ScriptID) || v.Script.Revision < 1 || !ValidSHA256(v.Script.SHA256) || (v.Script.BlockID != "" && !ValidProjectRecipeID(v.Script.BlockID)) {
			return bad()
		}
	case "text-asset":
		if v.Asset == nil || v.Provided != nil || v.Script != nil || !ValidProjectRecipeID(v.Asset.AssetID) || !ValidSHA256(v.Asset.SHA256) || v.Asset.Size < 1 || v.Asset.Size > ScriptFileMaxBytes {
			return bad()
		}
		if !researchText(v.Asset.Name, 300, false) || filepath.Base(strings.ReplaceAll(v.Asset.Name, "\\", "/")) != v.Asset.Name {
			return bad()
		}
		switch strings.ToLower(filepath.Ext(v.Asset.Name)) {
		case ".txt", ".md", ".markdown", ".fountain":
		default:
			return E("research_source_unsupported", "当前资料读取仅支持UTF-8文本、Markdown和Fountain原件")
		}
	default:
		return bad()
	}
	return nil
}
func (v *ResearchMethodSourceRefV1) UnmarshalJSON(raw []byte) error {
	var k struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &k); e != nil {
		return e
	}
	keys := []string{"sourceId", "label", "kind", "selection"}
	switch k.Kind {
	case "provided-text":
		keys = append(keys, "provided")
	case "script-revision":
		keys = append(keys, "script")
	case "text-asset":
		keys = append(keys, "asset")
	default:
		return E("research_source_invalid", "资料类型未实现")
	}
	type plain ResearchMethodSourceRefV1
	var p plain
	if e := DecodeTextRevisionObjectStrict(raw, &p, keys, nil); e != nil {
		return e
	}
	*v = ResearchMethodSourceRefV1(p)
	return v.Validate()
}
func (v *ResearchMethodProvidedTextV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodProvidedTextV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"text", "locator"}, nil)
}
func (v *ResearchMethodScriptSourceV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodScriptSourceV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"scriptId", "revision", "blockId", "sha256"}, nil)
}
func (v *ResearchMethodAssetSourceV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodAssetSourceV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"assetId", "sha256", "size", "name"}, nil)
}

type ResearchMethodSourceSnapshotV1 struct {
	SchemaVersion  int                       `json:"schemaVersion"`
	Source         ResearchMethodSourceRefV1 `json:"source"`
	OriginalSHA256 string                    `json:"originalSHA256"`
	OriginalBytes  int                       `json:"originalBytes"`
	TextSHA256     string                    `json:"textSHA256"`
	BOMRemoved     bool                      `json:"bomRemoved"`
	Start          int                       `json:"start"`
	End            int                       `json:"end"`
	OffsetUnit     string                    `json:"offsetUnit"`
	Text           string                    `json:"text"`
	SHA256         string                    `json:"sha256"`
	Digest         string                    `json:"digest"`
}

func researchSourceDigest(v ResearchMethodSourceSnapshotV1) string {
	v.Digest = ""
	b, _ := json.Marshal(v)
	return ScriptHash(string(b))
}

// Only the authorized runtime resolver supplies actual bytes. This pure helper
// does not grant access, resolve IDs, fetch a URL, or certify a source as true.
func CompileResearchMethodSourceV1(ref ResearchMethodSourceRefV1, actual []byte) (ResearchMethodSourceSnapshotV1, error) {
	out := ResearchMethodSourceSnapshotV1{SchemaVersion: 1, Source: ref, OriginalSHA256: ScriptHash(string(actual)), OriginalBytes: len(actual), OffsetUnit: "unicode_scalar"}
	if e := ref.Validate(); e != nil {
		return out, e
	}
	if len(actual) < 1 || len(actual) > ScriptFileMaxBytes {
		return out, E("research_source_invalid", "原资料字节范围无效")
	}
	switch ref.Kind {
	case "provided-text":
		if !bytes.Equal(actual, []byte(ref.Provided.Text)) {
			return out, E("research_source_changed", "作者原文字节不一致")
		}
	case "text-asset":
		if ref.Asset.SHA256 != out.OriginalSHA256 || ref.Asset.Size != int64(len(actual)) {
			return out, E("research_source_changed", "资料原件与固定SHA或字节数不一致")
		}
	case "script-revision":
		if ref.Script.SHA256 != out.OriginalSHA256 {
			return out, E("research_source_changed", "保存稿件的原文与固定SHA不一致")
		}
	}
	decoded := actual
	// BOM handling is an explicit file-decoding fact. Author-provided and Script
	// text remains byte-for-byte untouched, including a literal leading U+FEFF.
	if ref.Kind == "text-asset" && bytes.HasPrefix(decoded, []byte{0xef, 0xbb, 0xbf}) {
		out.BOMRemoved = true
		decoded = decoded[3:]
	}
	if !utf8.Valid(decoded) || bytes.IndexByte(decoded, 0) >= 0 {
		return out, E("research_source_encoding_invalid", "资料必须是有效UTF-8文本；未修补或丢弃非法字节")
	}
	text := string(decoded)
	out.TextSHA256 = ScriptHash(text)
	runes := []rune(text)
	out.Start = 0
	out.End = len(runes)
	if ref.Selection.Kind == "range" {
		out.Start = *ref.Selection.Start
		out.End = *ref.Selection.End
		if out.End > len(runes) {
			return out, E("research_source_range_invalid", "选区超出真实原文范围")
		}
	}
	out.Text = string(runes[out.Start:out.End])
	out.SHA256 = ScriptHash(out.Text)
	if ref.Selection.Kind == "range" && out.SHA256 != ref.Selection.SHA256 {
		return out, E("research_source_range_invalid", "选区原文校验不一致")
	}
	if !researchText(out.Text, ResearchMethodMaxSelectedBytesV1, false) {
		return out, E("research_source_too_large", "本次所选资料需非空且不超过65536 UTF-8字节；请明确缩小范围")
	}
	out.Digest = researchSourceDigest(out)
	return out, nil
}

func ValidateResearchMethodSourcesV1(sources []ResearchMethodSourceSnapshotV1, noSources bool) error {
	if len(sources) > ResearchMethodMaxSourcesV1 || noSources != (len(sources) == 0) {
		return E("research_sources_invalid", "资料数量或明确无资料选择不一致")
	}
	seen := map[string]bool{}
	total := 0
	for _, s := range sources {
		if e := s.Source.Validate(); e != nil {
			return e
		}
		if seen[s.Source.SourceID] || s.SchemaVersion != 1 || s.OffsetUnit != "unicode_scalar" || s.Start < 0 || s.End <= s.Start || s.End-s.Start != utf8.RuneCountInString(s.Text) || s.SHA256 != ScriptHash(s.Text) || !ValidSHA256(s.OriginalSHA256) || !ValidSHA256(s.TextSHA256) || s.OriginalBytes < 1 || s.OriginalBytes > ScriptFileMaxBytes || s.Digest != researchSourceDigest(s) {
			return E("research_source_unverifiable", "固定资料与可读原文不一致")
		}
		if !researchText(s.Text, ResearchMethodMaxSelectedBytesV1, false) {
			return E("research_source_unverifiable", "固定选区编码或长度无效")
		}
		if s.Source.Selection.Kind == "range" && (s.Start != *s.Source.Selection.Start || s.End != *s.Source.Selection.End || s.SHA256 != s.Source.Selection.SHA256) {
			return E("research_source_unverifiable", "固定选区不等于明确授权的原范围")
		}
		if s.Source.Selection.Kind == "full" && (s.Start != 0 || s.SHA256 != s.TextSHA256) {
			return E("research_source_unverifiable", "全文范围与解码原文不一致")
		}
		switch s.Source.Kind {
		case "provided-text":
			actual, e := CompileResearchMethodSourceV1(s.Source, []byte(s.Source.Provided.Text))
			if e != nil || actual.Digest != s.Digest {
				return E("research_source_unverifiable", "作者提供的固定文字不一致")
			}
		case "text-asset":
			if s.OriginalSHA256 != s.Source.Asset.SHA256 || int64(s.OriginalBytes) != s.Source.Asset.Size {
				return E("research_source_unverifiable", "资料原件身份不一致")
			}
		case "script-revision":
			if s.BOMRemoved || s.OriginalSHA256 != s.Source.Script.SHA256 || s.TextSHA256 != s.OriginalSHA256 {
				return E("research_source_unverifiable", "保存稿件身份不一致")
			}
		}
		seen[s.Source.SourceID] = true
		total += len(s.Text)
	}
	if total > ResearchMethodMaxSelectedBytesV1 {
		return E("research_source_too_large", "本次所选资料总字节数超限；未自动截断")
	}
	return nil
}

type ResearchMethodEvidenceAnchorV1 struct {
	SourceID     string `json:"sourceId"`
	SourceDigest string `json:"sourceDigest"`
	Start        int    `json:"start"`
	End          int    `json:"end"`
	OffsetUnit   string `json:"offsetUnit"`
	Quote        string `json:"quote"`
	SHA256       string `json:"sha256"`
}

func (a ResearchMethodEvidenceAnchorV1) Validate(s ResearchMethodSourceSnapshotV1) error {
	if e := ValidateResearchMethodSourcesV1([]ResearchMethodSourceSnapshotV1{s}, false); e != nil {
		return e
	}
	if a.SourceID != s.Source.SourceID || a.SourceDigest != s.Digest || a.OffsetUnit != "unicode_scalar" || a.Start < s.Start || a.End <= a.Start || a.End > s.End || a.SHA256 != ScriptHash(a.Quote) {
		return E("research_evidence_invalid", "引文来源、范围或校验不一致")
	}
	runes := []rune(s.Text)
	if string(runes[a.Start-s.Start:a.End-s.Start]) != a.Quote {
		return E("research_evidence_invalid", "引用文字不等于实际资料原文")
	}
	return nil
}
