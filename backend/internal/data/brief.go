package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"

	"orafo/internal/domain"
)

func strictValue(v any, out any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(out); e != nil {
		return domain.E("invalid_argument", "字段类型或结构不正确："+e.Error())
	}
	if d.Decode(new(any)) != io.EOF {
		return domain.E("invalid_argument", "只接受一个JSON对象")
	}
	return nil
}
func asRow(v any) domain.Row {
	b, _ := json.Marshal(v)
	r := domain.Row{}
	json.Unmarshal(b, &r)
	return r
}
func in(v string, values ...string) bool {
	for _, s := range values {
		if v == s {
			return true
		}
	}
	return false
}
func briefDocument(r domain.Row) domain.BriefDocument {
	var d domain.BriefDocument
	if r["document"] != nil {
		strictValue(r["document"], &d)
		if d.SchemaVersion == 1 {
			return d
		}
	}
	d = domain.BriefDocument{SchemaVersion: 1, OriginalStatement: domain.String(r, "goal"), Goal: domain.String(r, "goal"), Audience: domain.String(r, "audience"), Channel: domain.String(r, "channel"), AspectRatio: domain.String(r, "aspect_ratio"), DurationSeconds: int(domain.Number(r, "duration_seconds")), Style: domain.String(r, "style"), Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
	return d
}
func validateBrief(d *domain.BriefDocument) error {
	bad := func(s string) error { return domain.E("invalid_argument", s) }
	if d.SchemaVersion != 1 {
		return bad("简报 schemaVersion 必须为1")
	}
	for _, v := range []string{d.OriginalStatement, d.Goal, d.Audience, d.KeyMessage, d.Channel, d.Style} {
		if utf8.RuneCountInString(v) > 20000 {
			return bad("简报文本单字段最多20000字符")
		}
	}
	if !in(d.AspectRatio, "16:9", "9:16", "1:1", "4:5", "4:3", "3:4", "2.35:1", "", "free") || d.DurationSeconds < 0 || d.DurationSeconds > 36000 {
		return bad("画幅或目标时长不正确（0表示待定）")
	}
	if len(d.Facts) > 200 || len(d.Constraints) > 200 || len(d.Questions) > 200 || len(d.Deliverables) > 100 {
		return bad("简报条目超过上限，请拆分需求")
	}
	ids := map[string]bool{}
	idOK := func(id string) bool { ok := domain.ValidID(id) && !ids[id]; ids[id] = true; return ok }
	sourceOK := func(s domain.BriefSource) bool {
		return in(s.Kind, "user", "entity", "binding") && len(s.Label) > 0 && len(s.Label) <= 2000 && len(s.Quote) <= 20000 && (s.Kind != "entity" || (domain.ValidID(s.EntityID) && s.Revision > 0)) && (s.Kind != "binding" || domain.ValidID(s.BindingID))
	}
	for _, f := range d.Facts {
		if !idOK(f.ID) || strings.TrimSpace(f.Field) == "" || strings.TrimSpace(f.Value) == "" || len(f.Field) > 200 || len(f.Value) > 10000 || !in(f.Kind, "research", "setting", "interpretation") || !in(f.Status, "assumed", "confirmed", "rejected") || !sourceOK(f.Source) || (f.SubjectEntityID != "" && !domain.ValidID(f.SubjectEntityID)) {
			return bad("事实需要唯一ID、字段、内容、状态和可追溯来源")
		}
	}
	for _, c := range d.Constraints {
		if !idOK(c.ID) || strings.TrimSpace(c.Field) == "" || strings.TrimSpace(c.Value) == "" || len(c.Field) > 200 || len(c.Value) > 10000 || !in(c.Level, "hard", "preference", "tradeable") || !in(c.Status, "active", "retired") || !sourceOK(c.Source) {
			return bad("约束需要唯一ID、内容、强度、状态及来源")
		}
		for _, id := range c.EntityIDs {
			if !domain.ValidID(id) {
				return bad("约束作用对象不正确")
			}
		}
	}
	for _, q := range d.Questions {
		if !idOK(q.ID) || strings.TrimSpace(q.Question) == "" || len(q.Question) > 2000 || len(q.Answer) > 10000 || !in(q.Severity, "blocking", "quality", "assumable") || !in(q.Status, "open", "answered", "deferred") || (q.Status == "answered" && strings.TrimSpace(q.Answer) == "") || (q.Severity == "blocking" && q.Status == "deferred") {
			return bad("待决问题无效：阻止执行的问题必须回答，不能跳过")
		}
		for _, id := range q.EntityIDs {
			if !domain.ValidID(id) {
				return bad("问题作用对象不正确")
			}
		}
	}
	for _, v := range d.Deliverables {
		if !idOK(v.ID) || strings.TrimSpace(v.Title) == "" || len(v.Title) > 500 || v.Quantity < 1 || v.Quantity > 10000 || len(v.Quality) > 10000 || !in(strings.ToLower(v.Format), "mp4", "webm", "png", "jpg", "svg", "wav", "mp3", "srt", "vtt", "txt", "md", "pdf", "zip", "other") || v.DurationSeconds < 0 || v.DurationSeconds > 36000 {
			return bad("交付项需要名称、真实格式、正数量与有效时长")
		}
		if !in(v.Role, "", "video", "audio", "cover", "subtitles", "source-project", "notes", "other") || v.Width < 0 || v.Height < 0 || v.Width > 30000 || v.Height > 30000 || (v.Width == 0) != (v.Height == 0) {
			return bad("交付文件角色无效；尺寸应留空或同时填写有效宽高")
		}
		if v.Role == "source-project" && v.Format != "zip" || v.Role == "notes" && !in(v.Format, "txt", "md") {
			return bad("可编辑工程需要 ZIP 格式；说明文件需要 TXT 或 Markdown 格式")
		}
		if v.Role == "audio" && (v.Format != "wav" || v.Width != 0 || v.Height != 0 || v.AspectRatio != "") {
			return bad("独立音频使用 WAV 格式，不接受视频画幅或像素尺寸")
		}
		if v.AudioTargets != nil {
			if v.Role != "audio" || v.Format != "wav" {
				return bad("音频目标只能绑定独立 WAV 音频要求")
			}
			if e := ValidateAudioDeliveryTargets(briefAudioTargets(v)); e != nil {
				return e
			}
		}

		for _, id := range v.AssetIDs {
			if !domain.ValidID(id) {
				return bad("交付素材ID不正确")
			}
		}
	}
	if d.Facts == nil {
		d.Facts = []domain.BriefFact{}
	}
	if d.Constraints == nil {
		d.Constraints = []domain.GoalConstraint{}
	}
	if d.Questions == nil {
		d.Questions = []domain.OpenQuestion{}
	}
	if d.Deliverables == nil {
		d.Deliverables = []domain.DeliverableRequirement{}
	}
	return nil
}
func (x *commandTx) validateBriefSources(d *domain.BriefDocument, before domain.BriefDocument) error {
	member := func(id string) error {
		if id == "" {
			return nil
		}
		var exists bool
		e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL)`, id, x.p.WorkspaceID).Scan(&exists)
		if e != nil {
			return e
		}
		if !exists {
			return domain.E("invalid_reference", "负责人必须是当前工作区的有效成员")
		}
		return nil
	}
	entity := func(id string) error {
		if id == "" {
			return nil
		}
		_, e := x.load("entity", id, false)
		return e
	}
	source := func(s domain.BriefSource) error {
		if s.Kind == "entity" {
			r, e := x.load("entity", s.EntityID, false)
			if e != nil {
				return e
			}
			if int64(domain.Number(r, "revision")) != s.Revision {
				return domain.E("source_changed", "来源已改版，请重新查看原文后确认")
			}
			if s.Quote != "" && !strings.Contains(domain.String(r, "content"), s.Quote) {
				return domain.E("source_mismatch", "引文不在对应来源正文中")
			}
		}
		if s.Kind == "binding" {
			r, e := x.load("referenceBinding", s.BindingID, false)
			if e != nil {
				return e
			}
			var spec domain.ReferenceSpec
			strictValue(r["spec"], &spec)
			if spec.Status != "confirmed" {
				return domain.E("source_unconfirmed", "来源绑定尚未确认或已解除")
			}
		}
		return nil
	}
	old := map[string]domain.BriefFact{}
	for _, f := range before.Facts {
		old[f.ID] = f
	}
	for i := range d.Facts {
		f := &d.Facts[i]
		prev, exists := old[f.ID]
		if e := entity(f.SubjectEntityID); e != nil {
			return e
		}
		if !exists || !reflect.DeepEqual(prev.Source, f.Source) || prev.Value != f.Value || prev.Status != f.Status {
			if e := source(f.Source); e != nil {
				return e
			}
			if f.Status == "confirmed" {
				f.ConfirmedBy = x.p.UserID
			} else {
				f.ConfirmedBy = ""
			}
		} else {
			f.ConfirmedBy = prev.ConfirmedBy
		}
	}
	oldConstraints := map[string]domain.GoalConstraint{}
	for _, c := range before.Constraints {
		oldConstraints[c.ID] = c
	}
	for _, c := range d.Constraints {
		for _, id := range c.EntityIDs {
			if e := entity(id); e != nil {
				return e
			}
		}
		if prev, ok := oldConstraints[c.ID]; !ok || !reflect.DeepEqual(prev, c) {
			if e := source(c.Source); e != nil {
				return e
			}
		}
	}
	for _, q := range d.Questions {
		if e := member(q.AssigneeID); e != nil {
			return e
		}
		for _, id := range q.EntityIDs {
			if e := entity(id); e != nil {
				return e
			}
		}
	}
	for _, v := range d.Deliverables {
		if e := member(v.ApproverID); e != nil {
			return e
		}
		for _, id := range v.AssetIDs {
			if _, e := x.load("asset", id, false); e != nil {
				return e
			}
		}
	}
	return nil
}
func (x *commandTx) writeBrief(b domain.Row, d domain.BriefDocument) error {
	if e := validateBrief(&d); e != nil {
		return e
	}
	if e := x.validateBriefSources(&d, briefDocument(b)); e != nil {
		return e
	}
	// The compatibility columns remain projections of the same document.
	return x.update("brief", b, domain.Row{"document": asRow(d), "goal": d.Goal, "audience": d.Audience, "channel": d.Channel, "aspect_ratio": d.AspectRatio, "duration_seconds": d.DurationSeconds, "style": d.Style, "deliverables": asRow(d)["deliverables"]})
}
func (x *commandTx) updateBriefDocument() error {
	r, e := payload(x.c, "id", "document", "source")
	if e != nil {
		return e
	}
	if strings.TrimSpace(domain.String(r, "source")) == "" {
		return domain.E("invalid_argument", "请填写本次修订来源或原因")
	}
	b, e := x.load("brief", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	var d domain.BriefDocument
	if e = strictValue(r["document"], &d); e != nil {
		return e
	}
	return x.writeBrief(b, d)
}

// Called once after apply, including undo and legacy brief.revise, to retain immutable revisions.
func (x *commandTx) captureBriefRevisions() error {
	for _, c := range x.changes {
		if c.ResourceType != "brief" {
			continue
		}
		for _, r := range []domain.Row{c.Before, c.After} {
			if r == nil {
				continue
			}
			d := briefDocument(r)
			source := x.c.Type
			var p domain.Row
			json.Unmarshal(x.c.Payload, &p)
			if v := domain.String(p, "source"); v != "" {
				source = v
			}
			_, e := x.tx.Exec(x.ctx, `INSERT INTO brief_revisions(id,workspace_id,project_id,branch_id,brief_id,brief_revision,document,source,actor_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(brief_id,brief_revision) DO NOTHING`, domain.ID(), x.p.WorkspaceID, x.c.ProjectID, r["branch_id"], r["id"], r["revision"], asRow(d), source, x.p.UserID)
			if e != nil {
				return e
			}
		}
	}
	return nil
}
func (x *commandTx) reviseBriefLegacy() error {
	r, e := payload(x.c, "id", "goal", "audience", "channel", "aspectRatio", "durationSeconds", "style", "deliverables")
	if e != nil {
		return e
	}
	b, e := x.load("brief", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	d := briefDocument(b)
	m := asRow(d)
	for k, v := range r {
		if k != "id" {
			m[k] = v
		}
	}
	if e = strictValue(m, &d); e != nil {
		return e
	}
	return x.writeBrief(b, d)
}
func briefAtoms(d domain.BriefDocument) map[string]any {
	m := asRow(d)
	out := map[string]any{}
	for k, v := range m {
		if in(k, "facts", "constraints", "questions", "deliverables") {
			for _, v := range v.([]any) {
				r := v.(map[string]any)
				out[k+":"+fmt.Sprint(r["id"])] = r
			}
		} else if k != "schemaVersion" {
			out[k] = v
		}
	}
	return out
}
func changedAtoms(a, b domain.BriefDocument) []string {
	aa, bb := briefAtoms(a), briefAtoms(b)
	keys := map[string]bool{}
	for k := range aa {
		keys[k] = true
	}
	for k := range bb {
		keys[k] = true
	}
	out := []string{}
	for k := range keys {
		if !reflect.DeepEqual(aa[k], bb[k]) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
func applyBriefAtoms(current, proposed domain.BriefDocument, selected []string) domain.BriefDocument {
	m := asRow(current)
	p := briefAtoms(proposed)
	for _, key := range selected {
		parts := strings.SplitN(key, ":", 2)
		if len(parts) == 1 {
			m[key] = p[key]
			continue
		}
		list := m[parts[0]].([]any)
		next := []any{}
		found := false
		for _, item := range list {
			if fmt.Sprint(item.(map[string]any)["id"]) == parts[1] {
				found = true
				if v, ok := p[key]; ok {
					next = append(next, v)
				}
			} else {
				next = append(next, item)
			}
		}
		if !found {
			if v, ok := p[key]; ok {
				next = append(next, v)
			}
		}
		m[parts[0]] = next
	}
	var out domain.BriefDocument
	strictValue(m, &out)
	return out
}
func briefImpact(a, b domain.BriefDocument, snap domain.Snapshot) []domain.Row {
	result := []domain.Row{}
	for _, key := range changedAtoms(a, b) {
		areas := []string{"后续输入"}
		ids := []string{}
		if key == "durationSeconds" {
			areas = []string{"叙事结构", "时间线长度", "旁白节奏", "字幕时间", "输出规格"}
			for _, e := range snap.Entities {
				if in(domain.String(e, "type"), "shot", "script", "audio", "video") {
					ids = append(ids, domain.String(e, "id"))
				}
			}
		}
		if key == "aspectRatio" {
			areas = []string{"画面构图", "字幕安全区", "设计稿尺寸", "输出规格"}
			for _, e := range snap.Entities {
				if in(domain.String(e, "type"), "shot", "design", "image", "video") {
					ids = append(ids, domain.String(e, "id"))
				}
			}
		}
		result = append(result, domain.Row{"path": key, "areas": areas, "entityIds": ids, "existingWork": "现有素材、采用和剪辑不自动更改", "cost": "需按制作路线重新估算", "schedule": "需负责人确认"})
	}
	return result
}
func (x *commandTx) proposeBriefChange() error {
	r, e := payload(x.c, "id", "briefId", "document", "source")
	if e != nil {
		return e
	}
	b, e := x.load("brief", domain.String(r, "briefId"), true)
	if e != nil {
		return e
	}
	var d domain.BriefDocument
	if e = strictValue(r["document"], &d); e != nil {
		return e
	}
	if e = validateBrief(&d); e != nil {
		return e
	}
	source := strings.TrimSpace(domain.String(r, "source"))
	if source == "" || len(source) > 2000 {
		return domain.E("invalid_argument", "需求变更需要来源（最多2000字符）")
	}
	snap, e := snapshot(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	impact := briefImpact(briefDocument(b), d, snap)
	if len(impact) == 0 {
		return domain.E("no_change", "提案没有需求差异")
	}
	return x.insert("requirementChange", domain.Row{"id": r["id"], "brief_id": b["id"], "base_revision": b["revision"], "base_document": asRow(briefDocument(b)), "proposed_document": asRow(d), "source": source, "impact": impact, "actor_id": x.p.UserID})
}
func (x *commandTx) decideBriefChange() error {
	r, e := payload(x.c, "id", "decisions")
	if e != nil {
		return e
	}
	change, e := x.load("requirementChange", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	b, e := x.load("brief", domain.String(change, "brief_id"), true)
	if e != nil {
		return e
	}
	var decisions map[string]string
	if e = strictValue(r["decisions"], &decisions); e != nil {
		return e
	}
	if len(decisions) == 0 {
		return domain.E("invalid_argument", "请至少选择一项接受或拒绝")
	}
	var base, proposed domain.BriefDocument
	strictValue(change["base_document"], &base)
	strictValue(change["proposed_document"], &proposed)
	valid := map[string]bool{}
	for _, key := range changedAtoms(base, proposed) {
		valid[key] = true
	}
	prior := map[string]string{}
	strictValue(change["decisions"], &prior)
	accept := []string{}
	a, c := briefAtoms(base), briefAtoms(briefDocument(b))
	for key, v := range decisions {
		if !valid[key] || prior[key] != "" || !in(v, "accepted", "rejected") {
			return domain.E("invalid_argument", "只能决定尚未处理的实际变更项")
		}
		if v == "accepted" {
			if !reflect.DeepEqual(a[key], c[key]) {
				return domain.E("revision_conflict", "此变更字段已被其他修订更改，请以当前简报重新提出变更")
			}
			accept = append(accept, key)
		}
		prior[key] = v
	}
	if len(accept) > 0 {
		if e = x.writeBrief(b, applyBriefAtoms(briefDocument(b), proposed, accept)); e != nil {
			return e
		}
	}
	status := "partial"
	if len(prior) == len(valid) {
		status = "decided"
	}
	return x.update("requirementChange", change, domain.Row{"decisions": asRow(prior), "status": status})
}
func (x *commandTx) restoreBrief() error {
	r, e := payload(x.c, "id", "revisionId", "source")
	if e != nil {
		return e
	}
	b, e := x.load("brief", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	rev, e := x.load("briefRevision", domain.String(r, "revisionId"), false)
	if e != nil {
		return e
	}
	if rev["brief_id"] != b["id"] {
		return domain.E("scope_mismatch", "该修订不属于当前简报")
	}
	var d domain.BriefDocument
	if e = strictValue(rev["document"], &d); e != nil {
		return e
	}
	return x.writeBrief(b, d)
}

func (s *Store) BriefContext(ctx context.Context, p Principal, projectID, branchID string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return nil, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	snap, e := snapshot(ctx, tx, projectID, branchID)
	if e != nil {
		return nil, e
	}
	branchID = snap.Project.BranchID
	return briefContextQuery(ctx, tx, snap)
}
