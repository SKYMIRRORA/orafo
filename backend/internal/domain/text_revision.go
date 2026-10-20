package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Text revisions compile trusted, authorized source reads. A digest is a content
// checksum, never authority. Callers must recheck membership, constraints, leases
// and scope in Store.Execute before using either the apply or undo plan.
type TextRevisionTarget struct {
	Kind       string `json:"kind"`
	ResourceID string `json:"resourceId"`
	PartID     string `json:"partId,omitempty"`
}
type SpeechRevisionTarget struct {
	DocumentID string `json:"documentId"`
	SegmentID  string `json:"segmentId"`
}
type TextRevisionIdentity struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type TextRevisionScope struct {
	TextRevisionIdentity
	Targets        []TextRevisionTarget   `json:"targets"`
	SpeechSegments []SpeechRevisionTarget `json:"speechSegments"`
}
type TextRevisionEdit struct {
	Target           TextRevisionTarget `json:"target"`
	ExpectedRevision int64              `json:"expectedRevision"`
	BeforeSHA256     string             `json:"beforeSHA256"`
	After            string             `json:"after"`
}
type SpeechRevisionMark struct {
	SpeechRevisionTarget
	ExpectedRevision int64 `json:"expectedRevision"`
}
type TextRevisionRequestV1 struct {
	ProposalID  string               `json:"proposalId"`
	BranchID    string               `json:"branchId"`
	Changes     []TextRevisionEdit   `json:"changes"`
	SpeechMarks []SpeechRevisionMark `json:"speechMarks"`
}

// Source and SpeechSource are internal inputs, not client-provided DTOs. The data
// resolver supplies actual branch identity, text, immutable IDs, and permissions.
type TextRevisionSource struct {
	Scope           TextRevisionIdentity
	Target          TextRevisionTarget
	OwnerEntityID   string
	Revision        int64
	ContentRevision int64
	Text            string
	Label           string
	Location        string
	BlockedCode     string
}
type TextRevisionSpeechSource struct {
	Scope           TextRevisionIdentity
	Target          SpeechRevisionTarget
	Revision        int64
	ContentRevision int64
	Text            string
	SelectedTakeID  string
	SelectedDigest  string
	NeedsReview     bool
	LinkedTargets   []TextRevisionTarget
	LinkProofSHA256 string
	BlockedCode     string
}
type TextRevisionChange struct {
	Target                TextRevisionTarget `json:"target"`
	OwnerEntityID         string             `json:"ownerEntityId,omitempty"`
	Label                 string             `json:"label"`
	Location              string             `json:"location"`
	BeforeRevision        int64              `json:"beforeRevision"`
	BeforeContentRevision int64              `json:"beforeContentRevision"`
	SourceIdentitySHA256  string             `json:"sourceIdentitySHA256"`
	Before                string             `json:"before"`
	After                 string             `json:"after"`
	BeforeSHA256          string             `json:"beforeSHA256"`
	AfterSHA256           string             `json:"afterSHA256"`
}
type TextRevisionSpeechUpdate struct {
	Target            SpeechRevisionTarget `json:"target"`
	BeforeRevision    int64                `json:"beforeRevision"`
	ContentRevision   int64                `json:"contentRevision"`
	TextSHA256        string               `json:"textSHA256"`
	SelectedTakeID    string               `json:"selectedTakeId"`
	SelectedDigest    string               `json:"selectedDigest"`
	BeforeNeedsReview bool                 `json:"beforeNeedsReview"`
	AfterNeedsReview  bool                 `json:"afterNeedsReview"`
	LinkedTargets     []TextRevisionTarget `json:"linkedTargets"`
	LinkProofSHA256   string               `json:"linkProofSHA256"`
}
type TextRevisionDiagnostic struct {
	Code     string              `json:"code"`
	Severity string              `json:"severity"`
	Target   *TextRevisionTarget `json:"target,omitempty"`
	Message  string              `json:"message"`
}
type TextRevisionPlanV1 struct {
	Kind          string                     `json:"kind"`
	SchemaVersion int                        `json:"schemaVersion"`
	ProposalID    string                     `json:"proposalId"`
	Scope         TextRevisionScope          `json:"scope"`
	Changes       []TextRevisionChange       `json:"changes"`
	SpeechUpdates []TextRevisionSpeechUpdate `json:"speechUpdates"`
	Diagnostics   []TextRevisionDiagnostic   `json:"diagnostics"`
	Digest        string                     `json:"digest"`
}
type TextRevisionUndoPlanV1 struct {
	Kind           string                     `json:"kind"`
	SchemaVersion  int                        `json:"schemaVersion"`
	OriginalDigest string                     `json:"originalDigest"`
	Scope          TextRevisionScope          `json:"scope"`
	Changes        []TextRevisionChange       `json:"changes"`
	SpeechRestores []TextRevisionSpeechUpdate `json:"speechRestores"`
	Digest         string                     `json:"digest"`
}

func textRevisionUUID(s string) bool { v, e := uuid.Parse(s); return e == nil && v.String() == s }
func textRevisionSHA(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
func textRevisionHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func textRevisionKey(t TextRevisionTarget) string {
	return t.Kind + ":" + t.ResourceID + ":" + t.PartID
}
func speechRevisionKey(t SpeechRevisionTarget) string { return t.DocumentID + ":" + t.SegmentID }
func validateTextRevisionTarget(t TextRevisionTarget) bool {
	if !textRevisionUUID(t.ResourceID) {
		return false
	}
	switch t.Kind {
	case "entity-content", "caption-text":
		return t.PartID == ""
	case "script-block":
		return textRevisionUUID(t.PartID)
	case "design-layer":
		return t.PartID != "" && len(t.PartID) <= 120 && utf8.ValidString(t.PartID) && !strings.ContainsAny(t.PartID, "\x00\r\n")
	}
	return false
}
func normalizedTextRevisionScope(s TextRevisionScope) (TextRevisionScope, error) {
	for _, id := range []string{s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID} {
		if !textRevisionUUID(id) {
			return s, E("invalid_argument", "修订身份必须为规范 UUID")
		}
	}
	if len(s.Targets) < 1 || len(s.Targets) > 50 || len(s.SpeechSegments) > 50 {
		return s, E("invalid_argument", "一次修订需选择 1–50 个文字目标，最多标记 50 个配音句段")
	}
	s.Targets = append([]TextRevisionTarget{}, s.Targets...)
	s.SpeechSegments = append([]SpeechRevisionTarget{}, s.SpeechSegments...)
	sort.Slice(s.Targets, func(i, j int) bool { return textRevisionKey(s.Targets[i]) < textRevisionKey(s.Targets[j]) })
	sort.Slice(s.SpeechSegments, func(i, j int) bool {
		return speechRevisionKey(s.SpeechSegments[i]) < speechRevisionKey(s.SpeechSegments[j])
	})
	for i, t := range s.Targets {
		if !validateTextRevisionTarget(t) || (i > 0 && t == s.Targets[i-1]) {
			return s, E("invalid_argument", "文字目标无效或重复")
		}
	}
	for i, t := range s.SpeechSegments {
		if !textRevisionUUID(t.DocumentID) || !textRevisionUUID(t.SegmentID) || (i > 0 && t == s.SpeechSegments[i-1]) {
			return s, E("invalid_argument", "配音目标无效或重复")
		}
	}
	return s, nil
}
func sourceTextRevisionIdentity(s TextRevisionSource) string {
	return textRevisionHash(struct {
		Scope  TextRevisionIdentity
		Target TextRevisionTarget
		Owner  string
	}{s.Scope, s.Target, s.OwnerEntityID})
}
func validateTextRevisionSource(s TextRevisionSource, scope TextRevisionScope) error {
	if s.Scope != scope.TextRevisionIdentity {
		return E("scope_mismatch", "文字目标不在固定工作区、项目、分支和身份内")
	}
	if !validateTextRevisionTarget(s.Target) || s.Revision < 1 || s.ContentRevision < 0 || !utf8.ValidString(s.Text) || len(s.Text) > 1000000 || s.Label == "" || !utf8.ValidString(s.Label+s.Location) || len(s.Label+s.Location) > 2000 {
		return E("invalid_argument", "文字来源结构不完整")
	}
	if s.Target.Kind == "script-block" && s.ContentRevision < 1 {
		return E("invalid_argument", "剧本块需要真实内容修订")
	}
	if s.Target.Kind != "script-block" && s.ContentRevision != 0 {
		return E("invalid_argument", "非剧本目标不能伪造内容修订")
	}
	if s.Target.Kind != "caption-text" && !textRevisionUUID(s.OwnerEntityID) {
		return E("invalid_argument", "文字目标缺少所属对象")
	}
	if (s.Target.Kind == "entity-content" || s.Target.Kind == "design-layer") && s.OwnerEntityID != s.Target.ResourceID {
		return E("scope_mismatch", "文字层或文稿所属对象不一致")
	}
	if s.Target.Kind == "caption-text" && s.OwnerEntityID != "" {
		return E("invalid_argument", "字幕不能伪造所属文稿")
	}
	if s.BlockedCode != "" {
		return &Error{Code: "text_revision_blocked", Message: "目标受保护或不支持此次文字修订", Details: Row{"target": s.Target, "reason": s.BlockedCode}}
	}
	return nil
}
func textRevisionChange(s TextRevisionSource, after string) TextRevisionChange {
	return TextRevisionChange{Target: s.Target, OwnerEntityID: s.OwnerEntityID, Label: s.Label, Location: s.Location, BeforeRevision: s.Revision, BeforeContentRevision: s.ContentRevision, SourceIdentitySHA256: sourceTextRevisionIdentity(s), Before: s.Text, After: after, BeforeSHA256: ScriptHash(s.Text), AfterSHA256: ScriptHash(after)}
}

func CompileTextRevisionPlanV1(scope TextRevisionScope, request TextRevisionRequestV1, sources []TextRevisionSource, speech []TextRevisionSpeechSource) (TextRevisionPlanV1, error) {
	var plan TextRevisionPlanV1
	scope, e := normalizedTextRevisionScope(scope)
	if e != nil {
		return plan, e
	}
	if !textRevisionUUID(request.ProposalID) || request.BranchID != scope.BranchID {
		return plan, E("scope_mismatch", "提案或分支身份不一致")
	}
	if len(request.Changes) != len(scope.Targets) || len(request.SpeechMarks) != len(scope.SpeechSegments) {
		return plan, E("scope_mismatch", "提案必须精确覆盖已选文字与配音标记范围")
	}
	sm := map[TextRevisionTarget]TextRevisionSource{}
	for _, s := range sources {
		if _, ok := sm[s.Target]; ok {
			return plan, E("invalid_argument", "服务器文字来源重复")
		}
		sm[s.Target] = s
	}
	em := map[TextRevisionTarget]TextRevisionEdit{}
	for _, edit := range request.Changes {
		if !validateTextRevisionTarget(edit.Target) || edit.ExpectedRevision < 1 || !textRevisionSHA(edit.BeforeSHA256) || !utf8.ValidString(edit.After) {
			return plan, E("invalid_argument", "文字修改结构或原文摘要无效")
		}
		if _, ok := em[edit.Target]; ok {
			return plan, E("invalid_argument", "不能重复修改同一文字目标")
		}
		em[edit.Target] = edit
	}
	plan = TextRevisionPlanV1{Kind: "text-revision", SchemaVersion: 1, ProposalID: request.ProposalID, Scope: scope, Changes: []TextRevisionChange{}, SpeechUpdates: []TextRevisionSpeechUpdate{}, Diagnostics: []TextRevisionDiagnostic{}}
	revisions := map[string]int64{}
	total := 0
	for _, t := range scope.Targets {
		edit, ok := em[t]
		if !ok {
			return TextRevisionPlanV1{}, E("scope_mismatch", "提案含有固定范围以外的文字目标")
		}
		source, ok := sm[t]
		if !ok {
			return TextRevisionPlanV1{}, E("not_found", "固定文字目标已不存在")
		}
		if e = validateTextRevisionSource(source, scope); e != nil {
			return TextRevisionPlanV1{}, e
		}
		if r, ok := revisions[t.ResourceID]; ok && r != source.Revision {
			return TextRevisionPlanV1{}, E("invalid_argument", "同一资源不能包含不同版本的来源")
		}
		revisions[t.ResourceID] = source.Revision
		if source.Revision != edit.ExpectedRevision || ScriptHash(source.Text) != edit.BeforeSHA256 {
			return TextRevisionPlanV1{}, &Error{Code: "text_revision_changed", Message: "原文或修订已变化，请重新核对整组差异", Details: Row{"target": t}}
		}
		if t.Kind == "script-block" && utf8.RuneCountInString(edit.After) > 100000 {
			return TextRevisionPlanV1{}, E("invalid_argument", "单个剧本块正文不能超过 100000 字符")
		}
		if source.Text == edit.After {
			return TextRevisionPlanV1{}, E("no_change", "所选文字没有实际改变，请取消该目标后重新预览")
		}
		total += utf8.RuneCountInString(source.Text) + utf8.RuneCountInString(edit.After)
		if total > 200000 {
			return TextRevisionPlanV1{}, E("invalid_argument", "本次原文和新文总量超过 200000 字符")
		}
		plan.Changes = append(plan.Changes, textRevisionChange(source, edit.After))
	}
	speechMap := map[SpeechRevisionTarget]TextRevisionSpeechSource{}
	for _, s := range speech {
		if s.Scope != scope.TextRevisionIdentity {
			return TextRevisionPlanV1{}, E("scope_mismatch", "配音来源越过固定范围")
		}
		if _, ok := speechMap[s.Target]; ok {
			return TextRevisionPlanV1{}, E("invalid_argument", "配音来源重复")
		}
		if !textRevisionUUID(s.Target.DocumentID) || !textRevisionUUID(s.Target.SegmentID) || s.Revision < 1 || s.ContentRevision < 1 || !utf8.ValidString(s.Text) || !textRevisionUUID(s.SelectedTakeID) || !textRevisionSHA(s.SelectedDigest) || !textRevisionSHA(s.LinkProofSHA256) {
			return TextRevisionPlanV1{}, E("invalid_argument", "配音关联来源不完整")
		}
		for _, target := range s.LinkedTargets {
			if !validateTextRevisionTarget(target) {
				return TextRevisionPlanV1{}, E("invalid_argument", "配音关联文字身份无效")
			}
		}
		speechMap[s.Target] = s
	}
	marks := map[SpeechRevisionTarget]SpeechRevisionMark{}
	for _, mark := range request.SpeechMarks {
		if mark.ExpectedRevision < 1 {
			return TextRevisionPlanV1{}, E("invalid_argument", "配音标记需要当前版本")
		}
		if _, ok := marks[mark.SpeechRevisionTarget]; ok {
			return TextRevisionPlanV1{}, E("invalid_argument", "配音标记重复")
		}
		marks[mark.SpeechRevisionTarget] = mark
	}
	marked := map[SpeechRevisionTarget]bool{}
	speechRevisions := map[string]int64{}
	for _, t := range scope.SpeechSegments {
		mark, ok := marks[t]
		if !ok {
			return TextRevisionPlanV1{}, E("scope_mismatch", "配音标记不在固定选择中")
		}
		source, ok := speechMap[t]
		if !ok {
			return TextRevisionPlanV1{}, E("text_revision_speech_link_missing", "没有可核对的现有配音关联")
		}
		if rev, exists := speechRevisions[t.DocumentID]; exists && rev != source.Revision {
			return TextRevisionPlanV1{}, E("invalid_argument", "同一配音文档不能混合不同来源版本")
		}
		speechRevisions[t.DocumentID] = source.Revision
		if source.Revision != mark.ExpectedRevision {
			return TextRevisionPlanV1{}, E("text_revision_changed", "配音句段已变化，请重新核对")
		}
		if source.BlockedCode != "" {
			return TextRevisionPlanV1{}, E("text_revision_blocked", "配音句段不允许此次标记")
		}
		links := []TextRevisionTarget{}
		seen := map[TextRevisionTarget]bool{}
		for _, target := range source.LinkedTargets {
			if _, ok := em[target]; ok && !seen[target] {
				seen[target] = true
				links = append(links, target)
			}
		}
		if len(links) == 0 {
			return TextRevisionPlanV1{}, E("text_revision_speech_link_missing", "选定配音与本次文字没有现有明确关联")
		}
		sort.Slice(links, func(i, j int) bool { return textRevisionKey(links[i]) < textRevisionKey(links[j]) })
		plan.SpeechUpdates = append(plan.SpeechUpdates, TextRevisionSpeechUpdate{Target: t, BeforeRevision: source.Revision, ContentRevision: source.ContentRevision, TextSHA256: ScriptHash(source.Text), SelectedTakeID: source.SelectedTakeID, SelectedDigest: source.SelectedDigest, BeforeNeedsReview: source.NeedsReview, AfterNeedsReview: true, LinkedTargets: links, LinkProofSHA256: source.LinkProofSHA256})
		marked[t] = true
		if source.NeedsReview {
			plan.Diagnostics = append(plan.Diagnostics, TextRevisionDiagnostic{Code: "speech_already_needs_review", Severity: "info", Message: "所选配音已标记需更新，本次不会生成或替换音频"})
		}
	}
	for _, t := range scope.Targets {
		linked, unmarked := false, false
		for _, s := range speech {
			for _, target := range s.LinkedTargets {
				if target == t {
					linked = true
					if !marked[s.Target] {
						unmarked = true
					}
				}
			}
		}
		target := t
		if !linked {
			plan.Diagnostics = append(plan.Diagnostics, TextRevisionDiagnostic{Code: "speech_link_missing", Severity: "info", Target: &target, Message: "未找到可核对的配音关联，本次仅修改文字"})
		} else if unmarked {
			plan.Diagnostics = append(plan.Diagnostics, TextRevisionDiagnostic{Code: "speech_update_not_selected", Severity: "warning", Target: &target, Message: "相关配音未选择更新标记，本次仅修改选中文字"})
		}
	}
	plan.Digest = textRevisionHash(plan)
	return plan, nil
}

func validateTextRevisionPlanDigest(plan TextRevisionPlanV1) error {
	d := plan.Digest
	plan.Digest = ""
	if plan.Kind != "text-revision" || plan.SchemaVersion != 1 || !textRevisionSHA(d) || textRevisionHash(plan) != d {
		return E("invalid_argument", "修订提案内容或摘要已改变")
	}
	return nil
}

// ValidateTextRevisionApplyV1 recompiles from freshly authorized source reads.
// It never accepts a matching client digest as proof of authorization.
func ValidateTextRevisionApplyV1(plan TextRevisionPlanV1, scope TextRevisionScope, sources []TextRevisionSource, speech []TextRevisionSpeechSource) error {
	if e := validateTextRevisionPlanDigest(plan); e != nil {
		return e
	}
	s, e := normalizedTextRevisionScope(scope)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(s, plan.Scope) {
		return E("scope_mismatch", "采纳不能扩大或更换固定选择")
	}
	request := TextRevisionRequestV1{ProposalID: plan.ProposalID, BranchID: scope.BranchID, Changes: []TextRevisionEdit{}, SpeechMarks: []SpeechRevisionMark{}}
	for _, c := range plan.Changes {
		request.Changes = append(request.Changes, TextRevisionEdit{Target: c.Target, ExpectedRevision: c.BeforeRevision, BeforeSHA256: c.BeforeSHA256, After: c.After})
	}
	for _, s := range plan.SpeechUpdates {
		request.SpeechMarks = append(request.SpeechMarks, SpeechRevisionMark{SpeechRevisionTarget: s.Target, ExpectedRevision: s.BeforeRevision})
	}
	actual, e := CompileTextRevisionPlanV1(scope, request, sources, speech)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual, plan) {
		return E("text_revision_changed", "文字身份、来源或配音关联已变化，整组修改未应用")
	}
	return nil
}

// PlanTextRevisionUndoV1 only accepts the original plan loaded from CommandLog.
// The caller verifies original actor/type/undone_by and commits these narrow
// inverses in one command transaction. No historic document is restored wholesale.
func PlanTextRevisionUndoV1(original TextRevisionPlanV1, scope TextRevisionScope, sources []TextRevisionSource, speech []TextRevisionSpeechSource) (TextRevisionUndoPlanV1, error) {
	var out TextRevisionUndoPlanV1
	if e := validateTextRevisionPlanDigest(original); e != nil {
		return out, e
	}
	s, e := normalizedTextRevisionScope(scope)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(s, original.Scope) {
		return out, E("scope_mismatch", "撤销范围必须与原采纳一致")
	}
	sm := map[TextRevisionTarget]TextRevisionSource{}
	for _, v := range sources {
		if _, ok := sm[v.Target]; ok {
			return out, E("invalid_argument", "当前文字来源重复")
		}
		sm[v.Target] = v
	}
	out = TextRevisionUndoPlanV1{Kind: "text-revision-undo", SchemaVersion: 1, OriginalDigest: original.Digest, Scope: s, Changes: []TextRevisionChange{}, SpeechRestores: []TextRevisionSpeechUpdate{}}
	currentRevisions := map[string]int64{}
	for _, c := range original.Changes {
		now, ok := sm[c.Target]
		if !ok {
			return TextRevisionUndoPlanV1{}, E("undo_conflict", "原文字目标已不存在，整组未撤销")
		}
		if e = validateTextRevisionSource(now, s); e != nil {
			return TextRevisionUndoPlanV1{}, e
		}
		if now.Revision <= c.BeforeRevision || now.Text != c.After || sourceTextRevisionIdentity(now) != c.SourceIdentitySHA256 || (c.Target.Kind == "script-block" && now.ContentRevision != c.BeforeContentRevision+1) {
			return TextRevisionUndoPlanV1{}, &Error{Code: "undo_conflict", Message: "本组修改字段已有后续变化，整组未撤销", Details: Row{"target": c.Target}}
		}
		if rev, exists := currentRevisions[now.Target.ResourceID]; exists && rev != now.Revision {
			return TextRevisionUndoPlanV1{}, E("invalid_argument", "撤销读取混合了同一资源不同版本")
		}
		currentRevisions[now.Target.ResourceID] = now.Revision
		out.Changes = append(out.Changes, textRevisionChange(now, c.Before))
	}
	speechMap := map[SpeechRevisionTarget]TextRevisionSpeechSource{}
	for _, v := range speech {
		if _, ok := speechMap[v.Target]; ok {
			return TextRevisionUndoPlanV1{}, E("invalid_argument", "配音来源重复")
		}
		speechMap[v.Target] = v
	}
	for _, c := range original.SpeechUpdates {
		if c.BeforeNeedsReview {
			continue
		} // this operation did not introduce the flag
		now, ok := speechMap[c.Target]
		if !ok || now.Scope != s.TextRevisionIdentity || now.Revision <= c.BeforeRevision || now.ContentRevision != c.ContentRevision || !now.NeedsReview || now.BlockedCode != "" || ScriptHash(now.Text) != c.TextSHA256 || now.SelectedTakeID != c.SelectedTakeID || now.SelectedDigest != c.SelectedDigest || now.LinkProofSHA256 != c.LinkProofSHA256 {
			return TextRevisionUndoPlanV1{}, E("undo_conflict", "配音标记已有后续采用、改文或来源变化，整组未撤销")
		}
		restore := c
		restore.BeforeRevision = now.Revision
		restore.BeforeNeedsReview = true
		restore.AfterNeedsReview = false
		restore.LinkedTargets = append([]TextRevisionTarget{}, c.LinkedTargets...)
		out.SpeechRestores = append(out.SpeechRestores, restore)
	}
	out.Digest = textRevisionHash(out)
	return out, nil
}
