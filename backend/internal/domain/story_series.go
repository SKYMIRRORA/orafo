package domain

import (
	"encoding/json"
	"sort"
	"strconv"
)

const StorySeriesSaveCommand = "story.series.save"

type StorySeriesSelection struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}

func (s StorySeriesSelection) Validate() error {
	if !ValidProjectRecipeID(s.ID) || s.Revision < 1 || !ValidSHA256(s.Digest) {
		return E("story_series_invalid", "请选择明确的联合核对记录、版本与摘要")
	}
	return nil
}

type StorySeriesSaveInput struct {
	ID       string      `json:"id"`
	Document StorySeries `json:"document"`
}

func CanonicalStorySeriesPayload(raw json.RawMessage) (json.RawMessage, error) {
	var in StorySeriesSaveInput
	if e := StrictFilmJSON(raw, &in, []string{"id", "document"}); e != nil {
		return nil, e
	}
	if !ValidProjectRecipeID(in.ID) {
		return nil, E("story_series_invalid", "联合核对身份无效")
	}
	if e := ValidateStorySeries(in.Document); e != nil {
		return nil, e
	}
	return json.Marshal(in)
}

// A series is private editorial metadata. Members refer to the original saved
// documents; this object never owns a second prose body or an execution plan.
type StorySeries struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Title         string                 `json:"title"`
	Members       []StorySeriesMember    `json:"members"`
	Subjects      []StorySeriesSubject   `json:"subjects"`
	Knowledge     []StorySeriesKnowledge `json:"knowledge"`
	Debts         []StorySeriesDebt      `json:"debts"`
}
type StorySeriesMember struct {
	ID             string `json:"id"`
	ProjectID      string `json:"projectId"`
	BranchID       string `json:"branchId"`
	EntityID       string `json:"entityId"`
	ScriptID       string `json:"scriptId"`
	Revision       int64  `json:"revision"`
	EntityRevision int64  `json:"entityRevision"`
	DocumentSHA256 string `json:"documentSha256"`
	EpisodeOrder   int    `json:"episodeOrder"`
}
type StorySeriesSubjectBinding struct {
	MemberID string `json:"memberId"`
	EntityID string `json:"entityId"`
}
type StorySeriesSubject struct {
	ID       string                      `json:"id"`
	Name     string                      `json:"name"`
	Bindings []StorySeriesSubjectBinding `json:"bindings"`
}
type StorySeriesRecordRef struct {
	MemberID string `json:"memberId"`
	RecordID string `json:"recordId"`
}

// Cross-document metadata stores identities and hashes only. Actual excerpts
// are read from a currently authorized original, never cached in this record.
type StorySeriesAnchorPin struct {
	SourceScriptID       string `json:"sourceScriptId"`
	SourceBranchID       string `json:"sourceBranchId"`
	BlockSHA256          string `json:"blockSha256"`
	BlockID              string `json:"blockId"`
	BlockContentRevision int64  `json:"blockContentRevision"`
	ScriptRevision       int64  `json:"scriptRevision"`
	Start                int    `json:"start"`
	End                  int    `json:"end"`
	OffsetUnit           string `json:"offsetUnit"`
	SHA256               string `json:"sha256"`
}

func StorySeriesPinAnchor(a ScriptAnchor) StorySeriesAnchorPin {
	return StorySeriesAnchorPin{a.SourceScriptID, a.SourceBranchID, a.BlockSHA256, a.BlockID, a.BlockContentRevision, a.ScriptRevision, a.Start, a.End, a.OffsetUnit, a.SHA256}
}
func (a StorySeriesAnchorPin) Valid() bool {
	return ValidProjectRecipeID(a.SourceScriptID) && ValidProjectRecipeID(a.SourceBranchID) && ValidProjectRecipeID(a.BlockID) && a.ScriptRevision > 0 && a.BlockContentRevision > 0 && ValidSHA256(a.BlockSHA256) && ValidSHA256(a.SHA256) && a.OffsetUnit == "unicode_scalar" && a.Start >= 0 && a.End > a.Start && a.End-a.Start <= 4000
}
func (a StorySeriesAnchorPin) Current(d ScriptDocument, script, branch string) bool {
	if a.SourceScriptID != script || a.SourceBranchID != branch {
		return false
	}
	for _, b := range d.Blocks {
		if b.ID == a.BlockID {
			r := []rune(b.Text)
			return b.ContentRevision == a.BlockContentRevision && ScriptHash(b.Text) == a.BlockSHA256 && a.OffsetUnit == "unicode_scalar" && a.Start >= 0 && a.End > a.Start && a.End <= len(r) && ScriptHash(string(r[a.Start:a.End])) == a.SHA256
		}
	}
	return false
}

type StorySeriesAnchor struct {
	MemberID string               `json:"memberId"`
	Anchor   StorySeriesAnchorPin `json:"anchor"`
}
type StorySeriesUse struct {
	MemberID string               `json:"memberId"`
	Anchor   StorySeriesAnchorPin `json:"anchor"`
	Order    *int                 `json:"order,omitempty"`
}
type StorySeriesKnowledge struct {
	ID            string               `json:"id"`
	Fact          StorySeriesRecordRef `json:"fact"`
	SubjectKind   string               `json:"subjectKind"`
	SubjectID     string               `json:"subjectId,omitempty"`
	State         string               `json:"state"`
	Acquired      StorySeriesAnchor    `json:"acquired"`
	AcquiredOrder *int                 `json:"acquiredOrder,omitempty"`
	Uses          []StorySeriesUse     `json:"uses"`
}
type StorySeriesDebt struct {
	ID          string               `json:"id"`
	Obligation  StorySeriesRecordRef `json:"obligation"`
	PayoffPlan  string               `json:"payoffPlan"`
	Payoff      []StorySeriesAnchor  `json:"payoff"`
	Disposition string               `json:"disposition"`
	Reason      string               `json:"reason"`
}
type StorySeriesSource struct {
	MemberID   string                 `json:"memberId"`
	Pin        StorySeriesMember      `json:"pin"`
	Document   *ScriptDocument        `json:"document,omitempty"`
	Characters []StorySeriesCharacter `json:"characters"`
	Available  bool                   `json:"available"`
	Code       string                 `json:"code,omitempty"`
}
type StorySeriesCharacter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type StorySeriesIssue struct {
	Code     string `json:"code"`
	RecordID string `json:"recordId"`
	MemberID string `json:"memberId,omitempty"`
	BlockID  string `json:"blockId,omitempty"`
	Message  string `json:"message"`
}
type StorySeriesProjection struct {
	Members   []StoryStateRecordStatus `json:"members"`
	Knowledge []StoryStateRecordStatus `json:"knowledge"`
	Debts     []StoryStateRecordStatus `json:"debts"`
	Issues    []StorySeriesIssue       `json:"issues"`
	Ready     bool                     `json:"ready"`
}

func StorySeriesDigest(s StorySeries) string { return ProductVisualHash(s) }
func StorySeriesMemberCurrent(want, got StorySeriesMember) bool {
	return want.ProjectID == got.ProjectID && want.BranchID == got.BranchID && want.EntityID == got.EntityID && want.ScriptID == got.ScriptID && want.Revision == got.Revision && want.EntityRevision == got.EntityRevision && want.DocumentSHA256 == got.DocumentSHA256
}
func ValidateStorySeries(s StorySeries) error {
	bad := func() error {
		return E("story_series_invalid", "联合核对需要唯一成员、明确的原稿版本、人物映射、故事时点及来源关系")
	}
	if s.SchemaVersion != 1 || !storyStateText(s.Title, 120, true) || s.Members == nil || len(s.Members) < 1 || len(s.Members) > 8 || s.Subjects == nil || len(s.Subjects) > 100 || s.Knowledge == nil || len(s.Knowledge) > 200 || s.Debts == nil || len(s.Debts) > 200 {
		return bad()
	}
	ids, members, docs, orders := map[string]bool{}, map[string]StorySeriesMember{}, map[string]bool{}, map[int]bool{}
	add := func(id string) bool {
		if !ValidProjectRecipeID(id) || ids[id] {
			return false
		}
		ids[id] = true
		return true
	}
	for _, m := range s.Members {
		key := m.ProjectID + ":" + m.BranchID + ":" + m.ScriptID
		if !add(m.ID) || !ValidProjectRecipeID(m.ProjectID) || !ValidProjectRecipeID(m.BranchID) || !ValidProjectRecipeID(m.EntityID) || !ValidProjectRecipeID(m.ScriptID) || m.Revision < 1 || m.EntityRevision < 1 || !ValidSHA256(m.DocumentSHA256) || m.EpisodeOrder < 1 || m.EpisodeOrder > 10000 || docs[key] || orders[m.EpisodeOrder] {
			return bad()
		}
		members[m.ID] = m
		docs[key] = true
		orders[m.EpisodeOrder] = true
	}
	bindings, subjects := map[string]bool{}, map[string]map[string]string{}
	for _, s := range s.Subjects {
		if !add(s.ID) || !storyStateText(s.Name, 120, true) || s.Bindings == nil || len(s.Bindings) < 1 || len(s.Bindings) > 8 {
			return bad()
		}
		set := map[string]string{}
		for _, b := range s.Bindings {
			key := b.MemberID + ":" + b.EntityID
			if members[b.MemberID].ID == "" || !ValidProjectRecipeID(b.EntityID) || set[b.MemberID] != "" || bindings[key] {
				return bad()
			}
			bindings[key] = true
			set[b.MemberID] = b.EntityID
		}
		subjects[s.ID] = set
	}
	ref := func(r StorySeriesRecordRef) bool {
		return members[r.MemberID].ID != "" && ValidProjectRecipeID(r.RecordID)
	}
	anchor := func(a StorySeriesAnchor) bool {
		m := members[a.MemberID]
		return m.ID != "" && a.Anchor.Valid() && a.Anchor.SourceScriptID == m.ScriptID && a.Anchor.SourceBranchID == m.BranchID
	}
	order := func(v *int) bool { return v == nil || *v >= 0 && *v <= 1000000 }
	for _, k := range s.Knowledge {
		if !add(k.ID) || !ref(k.Fact) || !anchor(k.Acquired) || !order(k.AcquiredOrder) || k.Uses == nil || len(k.Uses) > 30 {
			return bad()
		}
		if k.SubjectKind != "audience" && k.SubjectKind != "character" || k.SubjectKind == "audience" && k.SubjectID != "" || k.SubjectKind == "character" && subjects[k.SubjectID][k.Acquired.MemberID] == "" {
			return bad()
		}
		switch k.State {
		case "known", "believed", "suspected", "unknown":
		default:
			return bad()
		}
		for _, u := range k.Uses {
			if !anchor(StorySeriesAnchor{u.MemberID, u.Anchor}) || !order(u.Order) || k.SubjectKind == "character" && subjects[k.SubjectID][u.MemberID] == "" {
				return bad()
			}
		}
	}
	for _, d := range s.Debts {
		if !add(d.ID) || !ref(d.Obligation) || !storyStateText(d.PayoffPlan, 2000, false) || d.Payoff == nil || len(d.Payoff) > 30 || !storyStateText(d.Reason, 1000, false) {
			return bad()
		}
		for _, a := range d.Payoff {
			if !anchor(a) {
				return bad()
			}
		}
		switch d.Disposition {
		case "tracking":
		case "open", "cancelled":
			if !storyStateText(d.Reason, 1000, true) {
				return bad()
			}
		case "completed":
			if len(d.Payoff) == 0 || !storyStateText(d.Reason, 1000, true) {
				return bad()
			}
		default:
			return bad()
		}
	}
	return nil
}

// Projection uses only explicitly registered identity/knowledge links. It never
// infers equality from names, narrative order, or the wording of two claims.
func ProjectStorySeries(s StorySeries, sources []StorySeriesSource) StorySeriesProjection {
	p := StorySeriesProjection{Members: []StoryStateRecordStatus{}, Knowledge: []StoryStateRecordStatus{}, Debts: []StoryStateRecordStatus{}, Issues: []StorySeriesIssue{}, Ready: true}
	issue := func(code, id, member, block, message string) {
		p.Ready = false
		p.Issues = append(p.Issues, StorySeriesIssue{code, id, member, block, message})
	}
	byID, current, characters := map[string]StorySeriesSource{}, map[string]bool{}, map[string]map[string]bool{}
	for _, src := range sources {
		byID[src.MemberID] = src
	}
	for _, m := range s.Members {
		src := byID[m.ID]
		ok := src.Available && src.Document != nil && StorySeriesMemberCurrent(m, src.Pin)
		current[m.ID] = ok
		characters[m.ID] = map[string]bool{}
		for _, c := range src.Characters {
			characters[m.ID][c.ID] = true
		}
		state := "current"
		if !ok {
			state = "needs_review"
			code := src.Code
			if code == "" {
				code = "story_series_source_changed"
			}
			issue(code, m.ID, m.ID, "", "原稿不可用或已换版；保留原固定来源，不自动重绑")
		}
		p.Members = append(p.Members, StoryStateRecordStatus{ID: m.ID, State: state})
	}
	anchor := func(id string, a StorySeriesAnchor) bool {
		src := byID[a.MemberID]
		if !current[a.MemberID] || src.Document == nil || a.Anchor.ScriptRevision > src.Pin.Revision || !a.Anchor.Current(*src.Document, src.Pin.ScriptID, src.Pin.BranchID) {
			issue("story_series_anchor_stale", id, a.MemberID, a.Anchor.BlockID, "跨稿依据已变化或移除，需要按原来源复核")
			return false
		}
		return true
	}
	subjects := map[string]StorySeriesSubject{}
	for _, v := range s.Subjects {
		subjects[v.ID] = v
	}
	subject := func(id, sub, member string) bool {
		for _, b := range subjects[sub].Bindings {
			if b.MemberID == member && characters[member][b.EntityID] {
				return true
			}
		}
		issue("story_series_subject_unavailable", id, member, "", "明确映射的人物已不可用，不能按同名替换")
		return false
	}
	fact := func(id string, r StorySeriesRecordRef) bool {
		src := byID[r.MemberID]
		if !current[r.MemberID] || src.Document == nil || src.Document.StoryState == nil {
			issue("story_series_fact_unavailable", id, r.MemberID, "", "引用的原事实当前不可用")
			return false
		}
		for _, f := range src.Document.StoryState.Facts {
			if f.ID == r.RecordID {
				ok := true
				for _, a := range f.Evidence {
					ok = anchor(id, StorySeriesAnchor{r.MemberID, StorySeriesPinAnchor(a)}) && ok
				}
				return ok
			}
		}
		issue("story_series_fact_unavailable", id, r.MemberID, "", "引用的原事实已移除，不能用新事实偷换原编号")
		return false
	}
	for _, k := range s.Knowledge {
		ok := fact(k.ID, k.Fact)
		ok = anchor(k.ID, k.Acquired) && ok
		if k.SubjectKind == "character" {
			ok = subject(k.ID, k.SubjectID, k.Acquired.MemberID) && ok
		}
		for _, u := range k.Uses {
			ok = anchor(k.ID, StorySeriesAnchor{u.MemberID, u.Anchor}) && ok
			if k.SubjectKind == "character" {
				ok = subject(k.ID, k.SubjectID, u.MemberID) && ok
			}
			if k.State == "known" {
				if k.AcquiredOrder == nil || u.Order == nil {
					ok = false
					issue("story_series_time_unknown", k.ID, u.MemberID, u.Anchor.BlockID, "未完整登记共享故事时点；分集编号和叙述先后不能证明知情顺序")
				} else if *u.Order < *k.AcquiredOrder {
					ok = false
					issue("story_series_knowledge_before_learning", k.ID, u.MemberID, u.Anchor.BlockID, "这里已使用跨集信息，却早于明确登记的知情时点")
				}
			}
		}
		state := "current"
		if !ok {
			state = "needs_review"
		}
		p.Knowledge = append(p.Knowledge, StoryStateRecordStatus{ID: k.ID, State: state})
	}
	for _, d := range s.Debts {
		ok := true
		src := byID[d.Obligation.MemberID]
		var original *StoryObligation
		if current[d.Obligation.MemberID] && src.Document != nil && src.Document.StoryState != nil {
			for i := range src.Document.StoryState.Obligations {
				if src.Document.StoryState.Obligations[i].ID == d.Obligation.RecordID {
					original = &src.Document.StoryState.Obligations[i]
					break
				}
			}
		}
		if original == nil {
			ok = false
			issue("story_series_obligation_unavailable", d.ID, d.Obligation.MemberID, "", "原伏笔登记不可用，不能把计划当成已埋设")
		} else {
			for _, a := range original.Setup {
				ok = anchor(d.ID, StorySeriesAnchor{d.Obligation.MemberID, StorySeriesPinAnchor(a)}) && ok
			}
			if (original.Disposition == "open" || original.Disposition == "cancelled") && d.Disposition == "completed" {
				ok = false
				issue("story_series_disposition_conflict", d.ID, d.Obligation.MemberID, "", "原伏笔已明确开放或取消，与本次完成处置冲突")
			}
		}
		for _, a := range d.Payoff {
			ok = anchor(d.ID, a) && ok
		}
		state := d.Disposition
		if !ok {
			state = "needs_review"
		} else if state == "tracking" && len(d.Payoff) == 0 {
			state = "awaiting_payoff"
		}
		p.Debts = append(p.Debts, StoryStateRecordStatus{ID: d.ID, State: state})
	}
	// Identical global subject/fact/time cannot simultaneously be known and
	// unknown. Other belief differences remain authored, reviewable declarations.
	seen := map[string]map[string][]string{}
	for _, k := range s.Knowledge {
		if k.AcquiredOrder == nil {
			continue
		}
		key := k.SubjectKind + ":" + k.SubjectID + ":" + k.Fact.MemberID + ":" + k.Fact.RecordID + ":" + strconv.Itoa(*k.AcquiredOrder)
		if seen[key] == nil {
			seen[key] = map[string][]string{}
		}
		seen[key][k.State] = append(seen[key][k.State], k.ID)
		if len(seen[key]["known"]) > 0 && len(seen[key]["unknown"]) > 0 {
			issue("story_series_knowledge_conflict", k.ID, k.Acquired.MemberID, k.Acquired.Anchor.BlockID, "同一主体、事实与共享故事时点同时登记为已知和未知，需人工裁决")
			for i := range p.Knowledge {
				for _, state := range []string{"known", "unknown"} {
					for _, id := range seen[key][state] {
						if p.Knowledge[i].ID == id {
							p.Knowledge[i].State = "needs_review"
						}
					}
				}
			}
		}
	}
	sort.SliceStable(p.Issues, func(i, j int) bool {
		if p.Issues[i].RecordID != p.Issues[j].RecordID {
			return p.Issues[i].RecordID < p.Issues[j].RecordID
		}
		return p.Issues[i].Code < p.Issues[j].Code
	})
	return p
}
