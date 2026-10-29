package domain

import (
	"reflect"
	"strings"
	"unicode/utf8"
)

// StoryState is editorial metadata on the one canonical ScriptDocument. Anchors
// retain their original version when the text changes; the projection below is
// recomputed, never written back as evidence that a story event happened.
type StoryState struct {
	SchemaVersion int               `json:"schemaVersion"`
	Facts         []StoryFact       `json:"facts"`
	Knowledge     []StoryKnowledge  `json:"knowledge"`
	Obligations   []StoryObligation `json:"obligations"`
}
type StoryFact struct {
	ID       string         `json:"id"`
	Claim    string         `json:"claim"`
	Evidence []ScriptAnchor `json:"evidence"`
}
type StoryKnowledge struct {
	ID            string         `json:"id"`
	FactID        string         `json:"factId"`
	SubjectKind   string         `json:"subjectKind"`
	SubjectID     string         `json:"subjectId,omitempty"`
	State         string         `json:"state"`
	AcquiredAt    ScriptAnchor   `json:"acquiredAt"`
	Uses          []ScriptAnchor `json:"uses"`
	AcquiredOrder *int           `json:"acquiredOrder,omitempty"`
	UseOrders     []int          `json:"useOrders,omitempty"`
}
type StoryObligation struct {
	ID          string         `json:"id"`
	Promise     string         `json:"promise"`
	Setup       []ScriptAnchor `json:"setup"`
	PayoffPlan  string         `json:"payoffPlan"`
	Payoff      []ScriptAnchor `json:"payoff"`
	Disposition string         `json:"disposition"`
	Reason      string         `json:"reason"`
}
type StoryStateIssue struct {
	Code     string `json:"code"`
	RecordID string `json:"recordId"`
	BlockID  string `json:"blockId,omitempty"`
	Message  string `json:"message"`
}
type StoryStateRecordStatus struct {
	ID    string `json:"id"`
	State string `json:"state"`
}
type StoryStateProjection struct {
	Facts       []StoryStateRecordStatus `json:"facts"`
	Knowledge   []StoryStateRecordStatus `json:"knowledge"`
	Obligations []StoryStateRecordStatus `json:"obligations"`
	Issues      []StoryStateIssue        `json:"issues"`
}

func storyStateText(s string, max int, required bool) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= max && (!required || strings.TrimSpace(s) != "")
}
func storyAnchorValid(a ScriptAnchor) bool {
	return ValidID(a.SourceScriptID) && ValidID(a.SourceBranchID) && ValidID(a.BlockID) && a.ScriptRevision > 0 && a.BlockContentRevision > 0 && ValidSHA256(a.BlockSHA256) && a.OffsetUnit == "unicode_scalar" && a.Start >= 0 && a.End > a.Start && a.End-a.Start == utf8.RuneCountInString(a.Quote) && storyStateText(a.Quote, 4000, true) && a.SHA256 == ScriptHash(a.Quote)
}
func ValidateStoryState(s *StoryState) error {
	if s == nil {
		return nil
	}
	bad := func() error {
		return E("story_state_invalid", "故事状态需要唯一身份、固定正文依据和有效的事实、认知或伏笔合同")
	}
	if s.SchemaVersion != 1 || s.Facts == nil || s.Knowledge == nil || s.Obligations == nil || len(s.Facts) > 200 || len(s.Knowledge) > 400 || len(s.Obligations) > 200 {
		return bad()
	}
	ids, facts := map[string]bool{}, map[string]bool{}
	add := func(id string) bool {
		if !ValidID(id) || ids[id] {
			return false
		}
		ids[id] = true
		return true
	}
	anchors := func(aa []ScriptAnchor, required bool) bool {
		if len(aa) > 30 || required && len(aa) == 0 {
			return false
		}
		for _, a := range aa {
			if !storyAnchorValid(a) {
				return false
			}
		}
		return true
	}
	for _, f := range s.Facts {
		if !add(f.ID) || !storyStateText(f.Claim, 2000, true) || !anchors(f.Evidence, true) {
			return bad()
		}
		facts[f.ID] = true
	}
	for _, k := range s.Knowledge {
		if k.Uses == nil {
			return bad()
		}
		if k.AcquiredOrder != nil && (*k.AcquiredOrder < 0 || *k.AcquiredOrder > 1000000) || len(k.UseOrders) != 0 && len(k.UseOrders) != len(k.Uses) {
			return bad()
		}
		for _, n := range k.UseOrders {
			if n < 0 || n > 1000000 {
				return bad()
			}
		}
		if !add(k.ID) || !facts[k.FactID] || (k.SubjectKind != "character" && k.SubjectKind != "audience") || k.SubjectKind == "character" && !ValidID(k.SubjectID) || k.SubjectKind == "audience" && k.SubjectID != "" || !storyAnchorValid(k.AcquiredAt) || !anchors(k.Uses, false) {
			return bad()
		}
		switch k.State {
		case "known", "believed", "suspected", "unknown":
		default:
			return bad()
		}
	}
	for _, o := range s.Obligations {
		if o.Payoff == nil {
			return bad()
		}
		if !add(o.ID) || !storyStateText(o.Promise, 2000, true) || !anchors(o.Setup, true) || !storyStateText(o.PayoffPlan, 2000, false) || !anchors(o.Payoff, false) || !storyStateText(o.Reason, 1000, false) {
			return bad()
		}
		switch o.Disposition {
		case "tracking":
		case "open", "cancelled":
			if strings.TrimSpace(o.Reason) == "" {
				return bad()
			}
		case "completed":
			if len(o.Payoff) == 0 || strings.TrimSpace(o.Reason) == "" {
				return bad()
			}
		default:
			return bad()
		}
	}
	return nil
}

// Only unchanged old anchors may remain stale. New bindings are verified against
// the actual canonical block, including branch, hash, scalar range and revision.
func ValidateStoryStateChange(next, before *StoryState, d ScriptDocument, script, branch string, currentRevision int64) error {
	if e := ValidateStoryState(next); e != nil {
		return e
	}
	if next == nil {
		return E("story_state_invalid", "请明确提交故事状态，不能隐式清除")
	}
	old := map[string][]ScriptAnchor{}
	collect := func(s *StoryState, set func(string, []ScriptAnchor)) {
		if s == nil {
			return
		}
		for _, f := range s.Facts {
			set(f.ID, f.Evidence)
		}
		for _, k := range s.Knowledge {
			set(k.ID, append([]ScriptAnchor{k.AcquiredAt}, k.Uses...))
		}
		for _, o := range s.Obligations {
			set(o.ID, append(append([]ScriptAnchor{}, o.Setup...), o.Payoff...))
		}
	}
	collect(before, func(id string, aa []ScriptAnchor) { old[id] = aa })
	var failure error
	collect(next, func(id string, aa []ScriptAnchor) {
		for _, a := range aa {
			retained := false
			for _, b := range old[id] {
				if reflect.DeepEqual(a, b) {
					retained = true
					break
				}
			}
			if !retained && (a.ScriptRevision != currentRevision || a.SourceScriptID != script || a.SourceBranchID != branch || !ScriptAnchorCurrent(d, a)) {
				failure = E("story_anchor_stale", "新增或重新绑定的依据已变化，请明确重新选择当前正文；旧记录仍保留")
			}
		}
	})
	// Completing a debt is a new claim. Old completed debts can be retained as
	// stale, but a changed completion must prove all its current original anchors.
	for _, o := range next.Obligations {
		unchanged := false
		if before != nil {
			for _, b := range before.Obligations {
				if reflect.DeepEqual(o, b) {
					unchanged = true
				}
			}
		}
		if o.Disposition == "completed" && !unchanged {
			for _, a := range append(append([]ScriptAnchor{}, o.Setup...), o.Payoff...) {
				if a.SourceScriptID != script || a.SourceBranchID != branch || !ScriptAnchorCurrent(d, a) {
					failure = E("story_anchor_stale", "完成回收须核对当前埋设与实际回收正文")
				}
			}
		}
	}
	return failure
}

func ProjectStoryState(d ScriptDocument, script, branch string, characters ...map[string]bool) StoryStateProjection {
	p := StoryStateProjection{Facts: []StoryStateRecordStatus{}, Knowledge: []StoryStateRecordStatus{}, Obligations: []StoryStateRecordStatus{}, Issues: []StoryStateIssue{}}
	if d.StoryState == nil {
		return p
	}
	current := func(a ScriptAnchor) bool {
		return a.SourceScriptID == script && a.SourceBranchID == branch && ScriptAnchorCurrent(d, a)
	}
	issue := func(code, id, block, message string) {
		p.Issues = append(p.Issues, StoryStateIssue{code, id, block, message})
	}
	check := func(id string, aa []ScriptAnchor) bool {
		ok := true
		for _, a := range aa {
			if !current(a) {
				ok = false
				issue("story_anchor_stale", id, a.BlockID, "原文依据已变化或移除，保留原版本，需重新核对")
			}
		}
		return ok
	}
	facts := map[string]bool{}
	for _, f := range d.StoryState.Facts {
		ok := check(f.ID, f.Evidence)
		facts[f.ID] = ok
		state := "current"
		if !ok {
			state = "needs_review"
		}
		p.Facts = append(p.Facts, StoryStateRecordStatus{f.ID, state})
	}
	for _, k := range d.StoryState.Knowledge {
		ok := check(k.ID, append([]ScriptAnchor{k.AcquiredAt}, k.Uses...))
		if k.SubjectKind == "character" {
			if len(characters) == 0 {
				ok = false
				issue("story_subject_unverified", k.ID, k.AcquiredAt.BlockID, "当前人物身份未核对，不能把原文锚匹配当成人物仍有效")
			} else if !characters[0][k.SubjectID] {
				ok = false
				issue("story_subject_unavailable", k.ID, k.AcquiredAt.BlockID, "原人物已移除或类型变化，保留原记录待复核")
			}
		}
		if !facts[k.FactID] {
			ok = false
			issue("story_fact_stale", k.ID, k.AcquiredAt.BlockID, "依赖的事实依据需复核，不能沿用原认知结论")
		}
		if k.State == "known" && current(k.AcquiredAt) {
			if len(k.Uses) > 0 && (k.AcquiredOrder == nil || len(k.UseOrders) != len(k.Uses)) {
				ok = false
				issue("knowledge_order_unknown", k.ID, k.AcquiredAt.BlockID, "故事时点未完整登记；叙述顺序不能证明知情先后，闪回等情况需人工核对")
			}
			for i, a := range k.Uses {
				if current(a) && k.AcquiredOrder != nil && len(k.UseOrders) == len(k.Uses) && k.UseOrders[i] < *k.AcquiredOrder {
					ok = false
					issue("knowledge_before_learning", k.ID, a.BlockID, "这里已使用信息，却早于所登记的知情或揭示位置")
				}
			}
		}
		state := "current"
		if !ok {
			state = "needs_review"
		}
		p.Knowledge = append(p.Knowledge, StoryStateRecordStatus{k.ID, state})
	}
	for _, o := range d.StoryState.Obligations {
		ok := check(o.ID, append(append([]ScriptAnchor{}, o.Setup...), o.Payoff...))
		state := o.Disposition
		if !ok {
			state = "needs_review"
		} else if o.Disposition == "tracking" && len(o.Payoff) == 0 {
			state = "awaiting_payoff"
		}
		p.Obligations = append(p.Obligations, StoryStateRecordStatus{o.ID, state})
	}
	return p
}
