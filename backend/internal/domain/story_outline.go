package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const StoryOutlineCompiler = "orafo-story-outline-v1"
const StoryOutlineMaxBytes = 128 * 1024
const StoryOutlineMaxPlanBytes = 1536 * 1024

// Suggestions contain local keys only. The model cannot allocate business IDs,
// claim media, or bind an existing character/location in this first contract.
type StoryOutlineScene struct {
	LocalKey  string `json:"localKey"`
	Heading   string `json:"heading"`
	ActionKey string `json:"actionKey"`
	Action    string `json:"action"`
}
type StoryOutlineShot struct {
	LocalKey        string  `json:"localKey"`
	SceneKey        string  `json:"sceneKey"`
	SourceKey       string  `json:"sourceKey"`
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	DurationSeconds float64 `json:"durationSeconds"`
}
type StoryOutlineSuggestion struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Title         string              `json:"title"`
	Synopsis      string              `json:"synopsis"`
	Scenes        []StoryOutlineScene `json:"scenes"`
	Shots         []StoryOutlineShot  `json:"shots"`
	Assumptions   []string            `json:"assumptions"`
}

// Input and proposal identity are supplied by the authorized server-side run
// resolver, never trusted directly from a browser or generated model object.
// This frozen projection uses the existing Harness budget fields. Admission is
// still responsible for authorization, account limits and durable allocation.
type StoryOutlineBudget struct {
	MaxSteps           int `json:"maxSteps"`
	MaxImages          int `json:"maxImages"`
	MaxAudio           int `json:"maxAudio"`
	MaxVideos          int `json:"maxVideos"`
	MaxOutputTokens    int `json:"maxOutputTokens"`
	MaxDurationSeconds int `json:"maxDurationSeconds"`
}
type StoryOutlineInput struct {
	SchemaVersion  int                `json:"schemaVersion"`
	RunID          string             `json:"runId"`
	SessionID      string             `json:"sessionId"`
	BranchID       string             `json:"branchId"`
	Idea           string             `json:"idea"`
	BriefID        string             `json:"briefId"`
	BriefRevision  int64              `json:"briefRevision"`
	BriefDigest    string             `json:"briefDigest"`
	ReadReferences []string           `json:"readReferences"`
	Budget         StoryOutlineBudget `json:"budget"`
}
type StoryOutlineProposal struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ID            string                 `json:"id"`
	RunID         string                 `json:"runId"`
	InputDigest   string                 `json:"inputDigest"`
	Suggestion    StoryOutlineSuggestion `json:"suggestion"`
}
type StoryOutlineDraft struct {
	Revision          int64                  `json:"revision"`
	Suggestion        StoryOutlineSuggestion `json:"suggestion"`
	SelectedSceneKeys []string               `json:"selectedSceneKeys"`
	SelectedShotKeys  []string               `json:"selectedShotKeys"`
}
type StoryOutlineScope struct {
	WorkspaceID     string `json:"workspaceId"`
	ProjectID       string `json:"projectId"`
	BranchID        string `json:"branchId"`
	ActorID         string `json:"actorId"`
	BoardID         string `json:"boardId"`
	BriefID         string `json:"briefId"`
	ProjectRevision int64  `json:"projectRevision"`
	BranchRevision  int64  `json:"branchRevision"`
	BoardRevision   int64  `json:"boardRevision"`
	BriefRevision   int64  `json:"briefRevision"`
	BriefDigest     string `json:"briefDigest"`
}
type StoryOutlineEntity struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	Properties Row    `json:"properties"`
}
type StoryOutlineBoardItem struct {
	ID       string  `json:"id"`
	BoardID  string  `json:"boardId"`
	EntityID string  `json:"entityId"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}
type StoryOutlinePlan struct {
	Kind              string                  `json:"kind"`
	SchemaVersion     int                     `json:"schemaVersion"`
	CompilerVersion   string                  `json:"compilerVersion"`
	Scope             StoryOutlineScope       `json:"scope"`
	CommandID         string                  `json:"commandId"`
	InputDigest       string                  `json:"inputDigest"`
	ProposalID        string                  `json:"proposalId"`
	ProposalDigest    string                  `json:"proposalDigest"`
	DraftRevision     int64                   `json:"draftRevision"`
	DraftDigest       string                  `json:"draftDigest"`
	ScriptEntityID    string                  `json:"scriptEntityId"`
	ScriptDocumentID  string                  `json:"scriptDocumentId"`
	Document          ScriptDocument          `json:"document"`
	Entities          []StoryOutlineEntity    `json:"entities"`
	BoardItems        []StoryOutlineBoardItem `json:"boardItems"`
	CommandScope      Scope                   `json:"commandScope"`
	ExpectedRevisions map[string]int64        `json:"expectedRevisions"`
	Digest            string                  `json:"digest"`
}

var storyLocalKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
var storyDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

func storyError(field, message string) error {
	e := E("invalid_argument", message)
	e.Details = Row{"field": field}
	return e
}
func storyText(s string, maxBytes int, required bool) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && len(s) <= maxBytes && (!required || strings.TrimSpace(s) != "")
}
func storyHash(v any) string {
	b, _ := json.Marshal(v) // Callers validate every float/string before hashing.
	return ScriptHash(string(b))
}
func StoryOutlineInputDigest(v StoryOutlineInput) (string, error) {
	if v.SchemaVersion != 1 {
		return "", storyError("schemaVersion", "仅支持叙事起稿版本 1")
	}
	for key, id := range map[string]string{"runId": v.RunID, "sessionId": v.SessionID, "branchId": v.BranchID, "briefId": v.BriefID} {
		if !ValidProjectRecipeID(id) {
			return "", storyError(key, "起稿身份须为规范 UUID")
		}
	}
	if !storyText(v.Idea, 8000, true) {
		return "", storyError("idea", "原话须为有效文字，最多 8000 UTF-8 字节")
	}
	if v.BriefRevision < 1 || !storyDigest.MatchString(v.BriefDigest) {
		return "", storyError("briefRevision", "简报修订或摘要无效")
	}
	if v.ReadReferences == nil || len(v.ReadReferences) != 0 {
		return "", storyError("readReferences", "本批只读取原话与固定简报，不接收外部引用")
	}
	if v.Budget.MaxSteps < 1 || v.Budget.MaxSteps > 32 || v.Budget.MaxImages != 0 || v.Budget.MaxAudio != 0 || v.Budget.MaxVideos != 0 || v.Budget.MaxOutputTokens < 1 || v.Budget.MaxOutputTokens > 16384 || v.Budget.MaxDurationSeconds < 1 || v.Budget.MaxDurationSeconds > 86400 {
		return "", storyError("budget", "起稿须冻结有效的纯文字预算，不准入图像、音频或视频额度")
	}
	return storyHash(v), nil
}

func ValidateStoryOutlineSuggestion(v StoryOutlineSuggestion) error {
	if v.SchemaVersion != 1 {
		return storyError("schemaVersion", "仅支持叙事建议版本 1")
	}
	if !storyText(v.Title, 800, true) || utf8.RuneCountInString(v.Title) > 200 {
		return storyError("title", "故事标题须为 1 至 200 个字符")
	}
	if !storyText(v.Synopsis, 16000, true) {
		return storyError("synopsis", "梗概为空或超过 16000 UTF-8 字节")
	}
	if len(v.Scenes) < 1 || len(v.Scenes) > 12 {
		return storyError("scenes", "本批须为 1 至 12 个场次")
	}
	if len(v.Shots) < 1 || len(v.Shots) > 36 {
		return storyError("shots", "本批须为 1 至 36 个镜头建议")
	}
	if v.Assumptions == nil || len(v.Assumptions) > 32 {
		return storyError("assumptions", "请显式提供创作假设列表，最多 32 项")
	}
	seen := map[string]bool{}
	add := func(key, field string) error {
		if !storyLocalKey.MatchString(key) || seen[key] {
			return storyError(field, "建议内身份无效或重复")
		}
		seen[key] = true
		return nil
	}
	scenes := map[string]StoryOutlineScene{}
	for i, s := range v.Scenes {
		field := fmt.Sprintf("scenes[%d]", i)
		if e := add(s.LocalKey, field+".localKey"); e != nil {
			return e
		}
		if e := add(s.ActionKey, field+".actionKey"); e != nil {
			return e
		}
		if !storyText(s.Heading, 800, true) || utf8.RuneCountInString(s.Heading) > 200 {
			return storyError(field+".heading", "场次标题须为 1 至 200 个字符")
		}
		if !storyText(s.Action, 16000, true) {
			return storyError(field+".action", "场次正文为空或超出本批范围")
		}
		scenes[s.LocalKey] = s
	}
	for i, s := range v.Shots {
		field := fmt.Sprintf("shots[%d]", i)
		if e := add(s.LocalKey, field+".localKey"); e != nil {
			return e
		}
		scene, ok := scenes[s.SceneKey]
		if !ok || s.SourceKey != scene.ActionKey {
			return storyError(field+".sourceKey", "镜头必须引用所属场次的有效正文")
		}
		if !storyText(s.Title, 800, true) || utf8.RuneCountInString(s.Title) > 200 {
			return storyError(field+".title", "镜头标题须为 1 至 200 个字符")
		}
		if !storyText(s.Description, 32000, true) || utf8.RuneCountInString(s.Description) > 10000 {
			return storyError(field+".description", "镜头描述为空或超过 10000 个字符")
		}
		if math.IsNaN(s.DurationSeconds) || math.IsInf(s.DurationSeconds, 0) || s.DurationSeconds <= 0 || s.DurationSeconds > 3600 {
			return storyError(field+".durationSeconds", "镜头建议时长须大于 0 且不超过 3600 秒")
		}
	}
	for i, s := range v.Assumptions {
		if !storyText(s, 1000, true) {
			return storyError(fmt.Sprintf("assumptions[%d]", i), "创作假设为空或超出范围")
		}
	}
	b, e := json.Marshal(v)
	if e != nil || len(b) > StoryOutlineMaxBytes {
		return storyError("suggestion", "结构化建议超过 128 KiB，不能静默截断")
	}
	return nil
}

// CompileStoryOutline is pure. Permissions, archive state, source loading, new-ID
// availability and compare-and-swap belong in the future command transaction.
// It emits no media, timeline usage, character, location or coverage confirmation.
func CompileStoryOutline(scope StoryOutlineScope, input StoryOutlineInput, proposal StoryOutlineProposal, draft StoryOutlineDraft, commandID string) (StoryOutlinePlan, error) {
	var p StoryOutlinePlan
	inputDigest, e := StoryOutlineInputDigest(input)
	if e != nil {
		return p, e
	}
	ids := map[string]bool{}
	for key, id := range map[string]string{"workspaceId": scope.WorkspaceID, "projectId": scope.ProjectID, "branchId": scope.BranchID, "actorId": scope.ActorID, "boardId": scope.BoardID, "briefId": scope.BriefID, "commandId": commandID} {
		if !ValidProjectRecipeID(id) || ids[id] {
			return p, storyError(key, "应用范围身份无效或重复")
		}
		ids[id] = true
	}
	if scope.ProjectRevision < 1 || scope.BranchRevision < 1 || scope.BoardRevision < 1 || scope.BriefRevision < 1 {
		return p, storyError("scope", "应用范围缺少当前修订")
	}
	if input.BranchID != scope.BranchID || input.BriefID != scope.BriefID || input.BriefRevision != scope.BriefRevision || input.BriefDigest != scope.BriefDigest {
		return p, storyError("scope", "简报或分支已变化，请保留人稿并重新预览")
	}
	if proposal.SchemaVersion != 1 || !ValidProjectRecipeID(proposal.ID) || proposal.RunID != input.RunID || proposal.InputDigest != inputDigest {
		return p, storyError("proposal", "建议不属于这次固定输入")
	}
	if e = ValidateStoryOutlineSuggestion(proposal.Suggestion); e != nil {
		return p, e
	}
	if e = ValidateStoryOutlineSuggestion(draft.Suggestion); e != nil {
		return p, e
	}
	if draft.Revision < 1 {
		return p, storyError("draftRevision", "人稿修订须为正整数")
	}
	// Editing changes words and order, not original local-key/source identities.
	originalScenes := map[string]StoryOutlineScene{}
	for _, s := range proposal.Suggestion.Scenes {
		originalScenes[s.LocalKey] = s
	}
	originalShots := map[string]StoryOutlineShot{}
	for _, s := range proposal.Suggestion.Shots {
		originalShots[s.LocalKey] = s
	}
	for i, s := range draft.Suggestion.Scenes {
		old, ok := originalScenes[s.LocalKey]
		if !ok || s.ActionKey != old.ActionKey {
			return p, storyError(fmt.Sprintf("scenes[%d].localKey", i), "请保留原建议场次和正文身份")
		}
	}
	for i, s := range draft.Suggestion.Shots {
		old, ok := originalShots[s.LocalKey]
		if !ok || s.SceneKey != old.SceneKey || s.SourceKey != old.SourceKey {
			return p, storyError(fmt.Sprintf("shots[%d].localKey", i), "请保留镜头的原场次和来源身份")
		}
	}
	selected := func(values []string, available map[string]bool, field string) (map[string]bool, error) {
		out := map[string]bool{}
		if len(values) == 0 {
			return nil, storyError(field, "请至少选定一项后确认")
		}
		for _, key := range values {
			if !available[key] || out[key] {
				return nil, storyError(field, "选定项不存在或重复")
			}
			out[key] = true
		}
		return out, nil
	}
	sceneKeys := map[string]bool{}
	for _, s := range draft.Suggestion.Scenes {
		sceneKeys[s.LocalKey] = true
	}
	shotKeys := map[string]bool{}
	for _, s := range draft.Suggestion.Shots {
		shotKeys[s.LocalKey] = true
	}
	chosenScenes, e := selected(draft.SelectedSceneKeys, sceneKeys, "selectedSceneKeys")
	if e != nil {
		return p, e
	}
	chosenShots, e := selected(draft.SelectedShotKeys, shotKeys, "selectedShotKeys")
	if e != nil {
		return p, e
	}
	for _, shot := range draft.Suggestion.Shots {
		if chosenShots[shot.LocalKey] && !chosenScenes[shot.SceneKey] {
			return p, storyError("selectedShotKeys", "保留的镜头必须保留其来源场次")
		}
	}
	for _, reserved := range []string{input.RunID, input.SessionID, proposal.ID} {
		ids[reserved] = true
	}
	generated, identityConflict := map[string]string{}, false
	id := func(role, key string) string {
		identity := role + ":" + key
		value := uuid.NewSHA1(uuid.NameSpaceURL, []byte(StoryOutlineCompiler+":"+commandID+":"+identity)).String()
		if ids[value] || (generated[value] != "" && generated[value] != identity) {
			identityConflict = true
		}
		generated[value] = identity
		return value
	}
	p = StoryOutlinePlan{Kind: "story-outline-plan", SchemaVersion: 1, CompilerVersion: StoryOutlineCompiler, Scope: scope, CommandID: commandID, InputDigest: inputDigest, ProposalID: proposal.ID, ProposalDigest: storyHash(proposal), DraftRevision: draft.Revision, DraftDigest: storyHash(draft), ScriptEntityID: id("entity", "script"), ScriptDocumentID: id("document", "script"), Entities: []StoryOutlineEntity{}, BoardItems: []StoryOutlineBoardItem{}, CommandScope: Scope{EntityIDs: []string{}, BoardItemIDs: []string{}}, ExpectedRevisions: map[string]int64{scope.ProjectID: scope.ProjectRevision, scope.BranchID: scope.BranchRevision, scope.BoardID: scope.BoardRevision, scope.BriefID: scope.BriefRevision}}
	p.Document = ScriptDocument{SchemaVersion: 1, Blocks: []ScriptBlock{{ID: id("block", "synopsis"), Kind: "raw", Text: draft.Suggestion.Synopsis, ContentRevision: 1}}, Scenes: []ScriptScene{}, Requirements: []ScriptRequirement{}, Links: []ScriptLink{}, Confirmations: []ScriptConfirmation{}, Proposals: []ScriptProposal{}}
	addEntity := func(entity StoryOutlineEntity, x, y float64) {
		boardID := id("board", entity.ID)
		p.Entities = append(p.Entities, entity)
		p.BoardItems = append(p.BoardItems, StoryOutlineBoardItem{boardID, scope.BoardID, entity.ID, x, y})
		p.CommandScope.EntityIDs = append(p.CommandScope.EntityIDs, entity.ID)
		p.CommandScope.BoardItemIDs = append(p.CommandScope.BoardItemIDs, boardID)
		p.ExpectedRevisions[entity.ID] = 0
		p.ExpectedRevisions[boardID] = 0
	}
	actions := map[string]ScriptBlock{}
	for _, s := range draft.Suggestion.Scenes {
		if !chosenScenes[s.LocalKey] {
			continue
		}
		sceneID, headingID := id("scene", s.LocalKey), id("heading", s.LocalKey)
		p.Document.Scenes = append(p.Document.Scenes, ScriptScene{ID: sceneID, HeadingBlockID: headingID, Number: fmt.Sprint(len(p.Document.Scenes) + 1)})
		action := ScriptBlock{ID: id("action", s.ActionKey), Kind: "action", Text: s.Action, SceneID: sceneID, ContentRevision: 1}
		p.Document.Blocks = append(p.Document.Blocks, ScriptBlock{ID: headingID, Kind: "scene", Text: s.Heading, SceneID: sceneID, ContentRevision: 1}, action)
		actions[s.ActionKey] = action
	}
	addEntity(StoryOutlineEntity{p.ScriptEntityID, "script", draft.Suggestion.Title, ScriptText(p.Document), Row{}}, 80, 80)
	for _, s := range draft.Suggestion.Shots {
		if !chosenShots[s.LocalKey] {
			continue
		}
		block := actions[s.SourceKey]
		anchor := ScriptAnchor{SourceScriptID: p.ScriptDocumentID, SourceBranchID: scope.BranchID, BlockSHA256: ScriptHash(block.Text), BlockID: block.ID, BlockContentRevision: 1, ScriptRevision: 1, Start: 0, End: utf8.RuneCountInString(block.Text), OffsetUnit: "unicode_scalar", Quote: block.Text, SHA256: ScriptHash(block.Text)}
		requirementID, proposalID, entityID, linkID := id("requirement", s.LocalKey), id("proposal", s.LocalKey), id("shot", s.LocalKey), id("link", s.LocalKey)
		p.Document.Requirements = append(p.Document.Requirements, ScriptRequirement{ID: requirementID, Revision: 1, Text: s.Title, Anchor: anchor, Disposition: "active"})
		p.Document.Links = append(p.Document.Links, ScriptLink{ID: linkID, Revision: 1, RequirementID: requirementID, TargetEntityID: entityID, TargetTitle: s.Title})
		p.Document.Proposals = append(p.Document.Proposals, ScriptProposal{ID: proposalID, RequirementID: requirementID, RequirementRevision: 1, Anchor: anchor, Title: s.Title, Description: s.Description, DurationSeconds: s.DurationSeconds, State: "applied", TargetEntityID: entityID, LinkID: linkID, AppliedCommandID: commandID})
		n := len(p.Document.Proposals) - 1
		addEntity(StoryOutlineEntity{entityID, "shot", s.Title, s.Description, Row{"durationSeconds": s.DurationSeconds, "shotNumber": n + 1}}, 460+float64(n%3)*360, 80+float64(n/3)*400)
	}
	if identityConflict {
		return StoryOutlinePlan{}, storyError("scope", "新对象身份与当前范围冲突，请重新建立应用计划")
	}
	if e = ValidateScript(p.Document); e != nil {
		return StoryOutlinePlan{}, e
	}
	for _, r := range p.Document.Requirements {
		if !ScriptAnchorCurrent(p.Document, r.Anchor) {
			return StoryOutlinePlan{}, storyError("document", "编译的来源锚点不一致")
		}
	}
	for _, entity := range p.Entities {
		if e = ValidateEntityProperties(entity.Type, entity.Properties); e != nil {
			return StoryOutlinePlan{}, e
		}
	}
	p.ExpectedRevisions[p.ScriptDocumentID] = 0
	encoded, e := json.Marshal(p)
	if e != nil || len(encoded)+64 > StoryOutlineMaxPlanBytes {
		return StoryOutlinePlan{}, storyError("selectedShotKeys", "本次场镜的完整来源计划过大，请减少场镜或缩短正文")
	}
	p.Digest = ScriptHash(string(encoded))
	return p, nil
}

// Recompile against authoritative inputs; a digest string alone is not a plan.
func ValidateStoryOutlinePlan(plan StoryOutlinePlan, scope StoryOutlineScope, input StoryOutlineInput, proposal StoryOutlineProposal, draft StoryOutlineDraft, commandID string) error {
	expected, e := CompileStoryOutline(scope, input, proposal, draft, commandID)
	if e != nil {
		return e
	}
	a, e := json.Marshal(plan)
	if e != nil {
		return storyError("plan", "应用计划包含无效值")
	}
	b, _ := json.Marshal(expected)
	if string(a) != string(b) {
		return storyError("plan", "应用计划或当前版本已变化，请重新预览")
	}
	return nil
}
