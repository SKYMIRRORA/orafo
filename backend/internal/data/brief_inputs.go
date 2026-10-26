package data

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"sort"
	"strings"
	"unicode/utf8"

	"orafo/internal/domain"
)

func fromAPI(r domain.Row) domain.Row {
	out := domain.Row{}
	for k, v := range r {
		out[snake(k)] = v
	}
	return out
}
func validReference(spec domain.ReferenceSpec) error {
	if spec.DetailPin != nil {
		if e := domain.ValidateDetailPinShape(*spec.DetailPin); e != nil {
			return e
		}
		if spec.VersionPolicy != "fixed" {
			return domain.E("invalid_argument", "实体资料引用需要固定版本策略")
		}
	}
	if !domain.ValidID(spec.SourceEntityID) || (spec.TargetEntityID != "" && !domain.ValidID(spec.TargetEntityID)) || strings.TrimSpace(spec.Name) == "" || len(spec.Name) > 300 || len(spec.Explanation) > 5000 || !in(spec.Role, "identity", "product", "object", "scene", "style", "composition", "color", "lighting", "firstFrame", "lastFrame", "motion", "audio", "text", "mask") || !in(spec.VersionPolicy, "fixed", "current") || !in(spec.Polarity, "include", "exclude") || !in(spec.Origin, "manual", "suggestion") || !in(spec.Status, "proposed", "confirmed", "rejected", "removed") || spec.Priority < 0 || spec.Priority > 100 || spec.SourceRevision < 1 {
		return domain.E("invalid_argument", "参考需要有效对象、用途、版本策略、来源与状态")
	}
	if spec.TakeID != "" && !domain.ValidID(spec.TakeID) {
		return domain.E("invalid_argument", "参考素材版本不正确")
	}
	if spec.VersionPolicy == "current" && spec.TakeID != "" {
		return domain.E("invalid_argument", "动态参考不能同时指定固定素材")
	}
	r := spec.Range
	if !in(r.Kind, "whole", "region", "time", "text") {
		return domain.E("invalid_argument", "参考范围类型不正确")
	}
	if r.Kind == "region" && (r.X < 0 || r.Y < 0 || r.Width <= 0 || r.Height <= 0 || r.X+r.Width > 1 || r.Y+r.Height > 1) {
		return domain.E("invalid_argument", "图片区域必须在0–1归一化原图范围内")
	}
	if r.Kind == "time" && (r.Start < 0 || r.End <= r.Start || r.Timebase < 1 || r.Timebase > 1000000) {
		return domain.E("invalid_argument", "时间范围需要正时基和有序起止点")
	}
	if r.Kind == "text" && (r.Start < 0 || r.End <= r.Start || r.Quote == "") {
		return domain.E("invalid_argument", "原文锚点需要字符起止和引文")
	}
	return nil
}
func referenceSource(ctx context.Context, q querier, projectID, branchID string, spec domain.ReferenceSpec) (domain.Row, error) {
	return resolveReferenceSource(ctx, q, projectID, branchID, spec, false)
}
func resolveReferenceSource(ctx context.Context, q querier, projectID, branchID string, spec domain.ReferenceSpec, lockOrigin bool) (domain.Row, error) {
	rr, e := rows(ctx, q, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1 AND project_id=$2 AND branch_id=$3`, spec.SourceEntityID, projectID, branchID)
	if e != nil {
		return nil, e
	}
	if len(rr) == 0 {
		return nil, domain.E("source_unavailable", "参考源对象已删除或不在当前分支")
	}
	entity := rr[0]
	source := domain.Row{"entityId": entity["id"], "entityRevision": entity["revision"], "title": entity["title"], "type": entity["type"], "content": entity["content"], "properties": entity["properties"]}
	query := `SELECT to_jsonb(t) FROM takes t WHERE entity_id=$1 AND selected`
	args := []any{spec.SourceEntityID}
	if spec.TakeID != "" {
		query = `SELECT to_jsonb(t) FROM takes t WHERE entity_id=$1 AND id=$2`
		args = append(args, spec.TakeID)
	}
	takes, e := rows(ctx, q, query, args...)
	if e != nil {
		return nil, e
	}
	if len(takes) > 0 {
		take := takes[0]
		assets, e := rows(ctx, q, `SELECT to_jsonb(a)-'storage_key' FROM assets a WHERE id=$1 AND project_id=$2`, take["asset_id"], projectID)
		if e != nil {
			return nil, e
		}
		if len(assets) == 0 {
			if domain.String(entity, "type") != "prop" {
				return nil, domain.E("source_unavailable", "参考素材不存在")
			}
			if spec.TargetEntityID == "" || spec.Role != "object" || spec.VersionPolicy != "fixed" || spec.Range.Kind != "whole" || spec.Polarity != "include" || spec.TakeID == "" {
				return nil, domain.E("control_unsupported", "原著道具仅支持固定到当前镜头的完整对象参考")
			}
			targets, err := rows(ctx, q, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1 AND project_id=$2 AND branch_id=$3 AND type='shot'`, spec.TargetEntityID, projectID, branchID)
			if err != nil {
				return nil, err
			}
			if len(targets) != 1 {
				return nil, domain.E("control_unsupported", "原著道具参考需要当前分支的真实镜头")
			}
			verified, err := VerifyPropAssetOrigin(ctx, q, Principal{WorkspaceID: domain.String(entity, "workspace_id")}, projectID, branchID, spec.SourceEntityID, domain.String(take, "id"), domain.String(take, "asset_id"), lockOrigin)
			if err != nil || verified.Origin == nil {
				return nil, domain.E("source_unavailable", "原著道具来源不可用，请核对原工程与固定引用")
			}
			assets = []domain.Row{verified.Asset}
			source["propAssetOrigin"] = domain.DecodeRow(verified.Origin)
			source["propSourceDigest"] = verified.SourceDigest
		}
		asset := API(assets[0])
		asset["url"] = "/api/v1/assets/" + domain.String(assets[0], "id") + "/file"
		source["takeId"], source["takeRevision"], source["asset"] = take["id"], take["revision"], asset
	} else if spec.TakeID != "" {
		return nil, domain.E("source_unavailable", "指定素材版本不存在或不属于源对象")
	}
	asset, _ := source["asset"].(domain.Row)
	mime := domain.String(asset, "mimeType")
	typ := domain.String(entity, "type")
	if in(spec.Role, "identity", "product", "object", "scene", "style", "composition", "color", "lighting", "firstFrame", "lastFrame", "mask") && !strings.HasPrefix(mime, "image/") {
		return nil, domain.E("port_type_mismatch", "该参考用途需要已选定的真实图片素材")
	}
	if spec.Role == "motion" && !strings.HasPrefix(mime, "video/") {
		return nil, domain.E("port_type_mismatch", "运动参考需要真实视频素材")
	}
	if spec.Role == "audio" && !strings.HasPrefix(mime, "audio/") {
		return nil, domain.E("port_type_mismatch", "声音参考需要真实音频素材")
	}
	if spec.Role == "text" && (!in(typ, "note", "text", "script", "character", "location", "prop", "product", "reference", "shot") || domain.String(entity, "content") == "") {
		return nil, domain.E("port_type_mismatch", "文本参考需要可读取的对象正文")
	}
	if spec.Role == "mask" {
		return nil, domain.E("control_unsupported", "蒙版需要局部编辑器的原图与像素校验，请在蒙版编辑器绑定；普通参考不能冒充蒙版")
	}
	r := spec.Range
	if r.Kind == "region" && !strings.HasPrefix(mime, "image/") {
		return nil, domain.E("port_type_mismatch", "图片区域不能用于非图片素材")
	}
	if r.Kind == "time" {
		duration := domain.Number(asset, "durationMs")
		if duration <= 0 || float64(r.End)*1000/float64(r.Timebase) > duration {
			return nil, domain.E("range_invalid", "参考区间超出媒体时长")
		}
		if !strings.HasPrefix(mime, "audio/") && !strings.HasPrefix(mime, "video/") {
			return nil, domain.E("port_type_mismatch", "时间范围需要音视频素材")
		}
	}
	if r.Kind == "text" {
		text := []rune(domain.String(entity, "content"))
		if r.End > int64(len(text)) || r.Start >= int64(len(text)) || string(text[r.Start:r.End]) != r.Quote {
			return nil, domain.E("anchor_changed", "原文锚点已不匹配，请重新选择原文")
		}
		source["content"] = r.Quote
	}
	return source, nil
}
func (x *commandTx) bindReference(update bool) error {
	r, e := payload(x.c, "id", "spec")
	if e != nil {
		return e
	}
	var spec domain.ReferenceSpec
	if e = strictValue(r["spec"], &spec); e != nil {
		return e
	}
	if e = validReference(spec); e != nil {
		return e
	}
	var before domain.Row
	if update {
		before, e = x.load("referenceBinding", domain.String(r, "id"), true)
		if e != nil {
			return e
		}
	}
	if spec.Origin == "suggestion" && spec.Status == "confirmed" {
		return domain.E("confirmation_required", "自动建议请先保存为建议，再明确确认")
	}
	if spec.Status == "removed" {
		return domain.E("invalid_argument", "解除引用请使用 reference.delete")
	}
	for _, id := range []string{spec.SourceEntityID, spec.TargetEntityID} {
		if id == "" {
			continue
		}
		if e = x.scoped(id); e != nil {
			return e
		}
		if _, e = x.load("entity", id, false); e != nil {
			return e
		}
	}
	source, e := resolveReferenceSource(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, spec, true)
	if e != nil {
		return e
	}
	if int64(domain.Number(source, "entityRevision")) != spec.SourceRevision {
		return domain.E("source_changed", "源对象已更新，请查看新版本后绑定")
	}
	if _, e = x.load("entity", spec.SourceEntityID, true); e != nil {
		return e
	}
	if spec.VersionPolicy == "fixed" && spec.TakeID == "" {
		spec.TakeID = domain.String(source, "takeId")
	}
	if resolved, err := validateDetailBinding(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, spec); err != nil {
		return err
	} else if resolved != nil {
		source["entityDetails"] = asRow(*resolved)
	}
	var target any
	var confirmed any
	if spec.TargetEntityID != "" {
		target = spec.TargetEntityID
	}
	if spec.Status == "confirmed" {
		confirmed = x.p.UserID
	}
	patch := domain.Row{"source_entity_id": spec.SourceEntityID, "target_entity_id": target, "spec": asRow(spec), "source_snapshot": source, "confirmed_by": confirmed}
	if update {
		return x.update("referenceBinding", before, patch)
	}
	patch["id"] = r["id"]
	return x.insert("referenceBinding", patch)
}
func (x *commandTx) referenceDecision(remove bool) error {
	r, e := payload(x.c, "id", "decision")
	if e != nil {
		return e
	}
	b, e := x.load("referenceBinding", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	var spec domain.ReferenceSpec
	strictValue(b["spec"], &spec)
	if e = x.scoped(spec.TargetEntityID); e != nil {
		return e
	}
	decision := domain.String(r, "decision")
	if remove {
		decision = "removed"
	}
	if !in(decision, "confirmed", "rejected", "removed") {
		return domain.E("invalid_argument", "请选择确认、否认或解除")
	}
	spec.Status = decision
	patch := domain.Row{"spec": asRow(spec)}
	if decision == "confirmed" {
		source, e := resolveReferenceSource(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, spec, true)
		if e != nil {
			return e
		}
		if int64(domain.Number(source, "entityRevision")) != spec.SourceRevision {
			return domain.E("source_changed", "建议来源已变更，请修正绑定后再确认")
		}
		if _, e = x.load("entity", spec.SourceEntityID, true); e != nil {
			return e
		}
		patch["source_snapshot"] = source
		if resolved, err := validateDetailBinding(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, spec); err != nil {
			return err
		} else if resolved != nil {
			source["entityDetails"] = asRow(*resolved)
		}
		patch["confirmed_by"] = x.p.UserID
	}
	return x.update("referenceBinding", b, patch)
}
func relevant(ids, targets []string) bool {
	if len(ids) == 0 || len(targets) == 0 {
		return true
	}
	for _, id := range ids {
		for _, target := range targets {
			if id == target {
				return true
			}
		}
	}
	return false
}
func resolveBrief(ctx context.Context, q querier, snap domain.Snapshot, targets []string) (domain.BriefInputSnapshot, error) {
	d := briefDocument(fromAPI(snap.Brief))
	out := domain.BriefInputSnapshot{BriefID: domain.String(snap.Brief, "id"), Revision: int64(domain.Number(snap.Brief, "revision")), BranchID: snap.Project.BranchID, Document: d, References: []domain.Row{}, Revisions: map[string]int64{}, Diagnostics: []domain.BriefDiagnostic{}, Ready: true}
	out.Revisions[out.BriefID] = out.Revision
	add := func(code, severity, msg, id, field string, entityIDs []string) {
		out.Diagnostics = append(out.Diagnostics, domain.BriefDiagnostic{Code: code, Severity: severity, Message: msg, ItemID: id, Field: field, EntityIDs: entityIDs})
		if severity == "blocking" && relevant(entityIDs, targets) {
			out.Ready = false
		}
	}
	if strings.TrimSpace(d.Goal) == "" {
		add("goal_required", "warning", "请填写本次创作目标", out.BriefID, "goal", nil)
	}
	if strings.TrimSpace(d.Audience) == "" {
		add("audience_missing", "warning", "目标受众尚未明确", out.BriefID, "audience", nil)
	}
	lines := []string{"【项目简报 / 权威来源】", fmt.Sprintf("Brief %s @ revision %d", out.BriefID, out.Revision), "目标：" + d.Goal, "受众：" + d.Audience, "核心信息：" + d.KeyMessage, fmt.Sprintf("交付目标：%s，%d秒（0为待定）", d.AspectRatio, d.DurationSeconds)}
	for _, line := range lines {
		out.TextSections = append(out.TextSections, domain.BriefTextSection{Kind: "brief", Text: line})
	}
	appendSection := func(kind, bindingID, text, summary string) {
		lines = append(lines, text)
		out.TextSections = append(out.TextSections, domain.BriefTextSection{Kind: kind, BindingID: bindingID, Text: text, ReferenceSummary: summary})
	}
	bindings, e := rows(ctx, q, `SELECT to_jsonb(b) FROM reference_bindings b WHERE project_id=$1 AND branch_id=$2 ORDER BY (spec->>'priority')::int,id`, snap.Project.ID, snap.Project.BranchID)
	if e != nil {
		return out, e
	}
	bindingStatus := map[string]string{}
	requiredEvidence := map[string]bool{}
	for _, f := range d.Facts {
		ids := []string{}
		if f.SubjectEntityID != "" {
			ids = []string{f.SubjectEntityID}
		}
		if f.Status == "confirmed" && f.Source.Kind == "binding" && relevant(ids, targets) {
			requiredEvidence[f.Source.BindingID] = true
		}
	}
	for _, c := range d.Constraints {
		if c.Status == "active" && c.Source.Kind == "binding" && relevant(c.EntityIDs, targets) {
			requiredEvidence[c.Source.BindingID] = true
		}
	}
	for _, b := range bindings {
		var spec domain.ReferenceSpec
		strictValue(b["spec"], &spec)
		id := domain.String(b, "id")
		bindingStatus[id] = spec.Status
		if spec.Status != "confirmed" {
			continue
		}
		if spec.TargetEntityID != "" && !relevant([]string{spec.TargetEntityID}, targets) && !requiredEvidence[id] {
			continue
		}
		out.Revisions[id] = int64(domain.Number(b, "revision"))
		ids := []string{}
		if spec.TargetEntityID != "" {
			ids = append(ids, spec.TargetEntityID)
		}
		probe := spec
		// A fixed text anchor belongs to the frozen text, not today's edited paragraph.
		if spec.VersionPolicy == "fixed" {
			probe.Range = domain.ReferenceRange{Kind: "whole"}
			if probe.Role == "text" {
				probe.Role = ""
			}
		}
		source, err := referenceSource(ctx, q, snap.Project.ID, snap.Project.BranchID, probe)
		resolved := domain.Row{"bindingId": id, "name": spec.Name, "spec": asRow(spec), "revision": b["revision"], "status": "valid"}
		if err != nil {
			bindingStatus[id] = "missing"
			resolved["status"] = "missing"
			resolved["message"] = err.Error()
			add("source_unavailable", "blocking", spec.Name+"："+err.Error(), id, "reference", ids)
		} else {
			out.Revisions[spec.SourceEntityID] = int64(domain.Number(source, "entityRevision"))
			if spec.VersionPolicy == "fixed" {
				var frozen domain.Row
				strictValue(b["source_snapshot"], &frozen)
				source = frozen
				if spec.SourceRevision != out.Revisions[spec.SourceEntityID] {
					resolved["status"] = "fixed_older"
				}
			} else if spec.SourceRevision != int64(domain.Number(source, "entityRevision")) {
				resolved["status"] = "current_changed"
			}
			resolved["source"] = source
			if spec.DetailPin != nil {
				details, err := validateDetailBinding(ctx, q, snap.Project.ID, snap.Project.BranchID, spec)
				if err != nil {
					resolved["status"] = "detail_invalid"
					resolved["message"] = err.Error()
					add("entity_details_invalid", "blocking", spec.Name+"："+err.Error(), id, "detailPin", ids)
				} else {
					resolved["entityDetails"] = asRow(*details)
					source["entityDetails"] = asRow(*details)
					appendSection("reference", id, details.Text, "")
					for _, versionID := range detailVersionIDs(*spec.DetailPin) {
						out.Revisions[versionID] = 1
					}
				}
			}
			summary := ""
			if spec.Role == "firstFrame" {
				summary = fmt.Sprintf("参考[%s] %s；用途=%s；意义=%s；版本策略=%s；输入=固定图像；来源=%s@%d", id, spec.Name, spec.Role, spec.Polarity, spec.VersionPolicy, spec.SourceEntityID, spec.SourceRevision)
			}
			appendSection("reference", id, fmt.Sprintf("参考[%s] %s；用途=%s；意义=%s；版本策略=%s；正文=%s", id, spec.Name, spec.Role, spec.Polarity, spec.VersionPolicy, domain.String(source, "content")), summary)
		}
		out.References = append(out.References, resolved)
	}
	entities := map[string]domain.Row{}
	for _, e := range snap.Entities {
		entities[domain.String(e, "id")] = e
	}
	sourceValid := func(s domain.BriefSource, id string, ids []string) bool {
		if s.Kind == "entity" {
			e, exists := entities[s.EntityID]
			if !exists {
				add("evidence_missing", "blocking", "资料来源已删除，请替换证据", id, "source", ids)
				return false
			}
			if int64(domain.Number(e, "revision")) != s.Revision {
				add("evidence_stale", "blocking", "资料来源已改版，请重新核验解释", id, "source", ids)
				return false
			}
			out.Revisions[s.EntityID] = s.Revision
		}
		if s.Kind == "binding" && bindingStatus[s.BindingID] != "confirmed" {
			add("evidence_missing", "blocking", "引用证据未确认、已解除或已失效", id, "source", ids)
			return false
		}
		return true
	}
	facts := map[string]string{}
	for _, f := range d.Facts {
		if f.Status != "confirmed" {
			continue
		}
		ids := []string{}
		if f.SubjectEntityID != "" {
			ids = []string{f.SubjectEntityID}
		}
		if !relevant(ids, targets) {
			continue
		}
		if !sourceValid(f.Source, f.ID, ids) {
			continue
		}
		key := f.SubjectEntityID + ":" + f.Field
		if prior, ok := facts[key]; ok && prior != f.Value {
			add("fact_conflict", "blocking", "同一字段有不同已确认解释，需明确更正或否认其中一条", f.ID, f.Field, ids)
		}
		facts[key] = f.Value
		appendSection("fact", "", "已确认"+f.Kind+"："+f.Field+"="+f.Value+"；来源："+f.Source.Label, "")
	}
	hard := map[string]string{}
	for _, c := range d.Constraints {
		if c.Status != "active" || !relevant(c.EntityIDs, targets) {
			continue
		}
		if !sourceValid(c.Source, c.ID, c.EntityIDs) {
			continue
		}
		if c.Level == "hard" {
			ids := append([]string{}, c.EntityIDs...)
			sort.Strings(ids)
			key := strings.Join(ids, ",") + ":" + c.Field
			if prior, ok := hard[key]; ok && prior != c.Value {
				add("constraint_conflict", "blocking", "同一字段存在互斥硬约束，请查看来源后明确修改", c.ID, c.Field, c.EntityIDs)
			}
			hard[key] = c.Value
		}
		appendSection("constraint", "", c.Level+"约束："+c.Field+"="+c.Value+"；来源："+c.Source.Label, "")
	}
	for _, question := range d.Questions {
		if question.Status == "answered" {
			appendSection("question", "", "已回答待决项："+question.Question+" → "+question.Answer, "")
			continue
		}
		severity := "warning"
		if question.Severity == "blocking" {
			severity = "blocking"
		}
		add("question_open", severity, question.Question, question.ID, "question", question.EntityIDs)
	}
	for _, v := range d.Deliverables {
		if v.Required && len(v.AssetIDs) < v.Quantity {
			add("deliverable_missing", "warning", v.Title+"：必交文件尚缺，不能表示交付完成", v.ID, "deliverable", nil)
		}
		if v.Required && v.ApproverID == "" {
			add("approver_missing", "warning", v.Title+"：批准人尚未指定", v.ID, "deliverable", nil)
		}
	}
	for _, issue := range out.Diagnostics {
		if issue.Severity == "blocking" {
			appendSection("diagnostic", "", "禁止绕过的未解决项："+issue.Message, "")
		}
	}
	out.Text = strings.Join(lines, "\n")
	return out, nil
}
func (s *Store) ResolveBriefInputs(ctx context.Context, p Principal, projectID, branchID string, targetEntityIDs []string) (domain.BriefInputSnapshot, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return domain.BriefInputSnapshot{}, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return domain.BriefInputSnapshot{}, e
	}
	defer tx.Rollback(ctx)
	return ResolveBriefInputsTx(ctx, tx, projectID, branchID, targetEntityIDs)
}

// ResolveBriefInputsTx uses only the caller's transaction/connection. The caller
// must hold current project/author/source authority for its own write boundary.
func ResolveBriefInputsTx(ctx context.Context, tx pgx.Tx, projectID, branchID string, targetEntityIDs []string) (domain.BriefInputSnapshot, error) {
	snap, e := snapshot(ctx, tx, projectID, branchID)
	if e != nil {
		return domain.BriefInputSnapshot{}, e
	}
	for _, id := range targetEntityIDs {
		exists := false
		for _, entity := range snap.Entities {
			if domain.String(entity, "id") == id {
				exists = true
			}
		}
		if !exists {
			return domain.BriefInputSnapshot{}, domain.E("scope_mismatch", "输入目标不在当前项目分支")
		}
	}
	return resolveBrief(ctx, tx, snap, targetEntityIDs)
}
func briefContextQuery(ctx context.Context, q querier, snap domain.Snapshot) (domain.Row, error) {
	input, e := resolveBrief(ctx, q, snap, nil)
	if e != nil {
		return nil, e
	}
	out := domain.Row{"brief": snap.Brief, "document": input.Document, "input": input}
	for _, table := range []struct{ key, table string }{{"revisions", "brief_revisions"}, {"changes", "requirement_changes"}, {"bindings", "reference_bindings"}} {
		rs, e := rows(ctx, q, "SELECT to_jsonb(t) FROM "+table.table+" t WHERE project_id=$1 AND branch_id=$2 ORDER BY created_at DESC LIMIT 1001", snap.Project.ID, snap.Project.BranchID)
		if e != nil {
			return nil, e
		}
		if len(rs) > 1000 {
			return nil, domain.E("context_limit", "简报历史或引用超过单次读取1000项，请通过导出读取完整历史")
		}
		items := []domain.Row{}
		for _, r := range rs {
			items = append(items, API(r))
		}
		out[table.key] = items
	}
	return out, nil
}

// A digest includes source revisions and the resolved immutable payload, not only the Brief row.
func BriefInputDigest(v domain.BriefInputSnapshot) string {
	b, _ := json.Marshal(v)
	return Hash(string(b))
}
func textLength(v string) int { return utf8.RuneCountInString(v) }
