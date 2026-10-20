package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func decodeScript(row domain.Row) (domain.ScriptDocument, error) {
	var d domain.ScriptDocument
	e := strictValue(row["document"], &d)
	return d, e
}
func (x *commandTx) scriptRow(id string) (domain.Row, domain.ScriptDocument, error) {
	r, e := x.load("scriptDocument", id, true)
	if e != nil {
		return nil, domain.ScriptDocument{}, e
	}
	if e = x.scoped(domain.String(r, "entity_id")); e != nil {
		return nil, domain.ScriptDocument{}, e
	}
	d, e := decodeScript(r)
	return r, d, e
}
func (x *commandTx) saveScriptRow(row domain.Row, d domain.ScriptDocument) error {
	if e := domain.ValidateScript(d); e != nil {
		return e
	}
	return x.update("scriptDocument", row, domain.Row{"document": asRow(d)})
}
func (x *commandTx) scriptRefs(d domain.ScriptDocument) error {
	for _, subject := range d.SubjectReferences {
		r, e := x.load("entity", subject.EntityID, false)
		if e != nil {
			return e
		}
		if r["type"] != subject.Kind {
			return domain.E("invalid_argument", "主体关联须匹配真实对象类型")
		}
	}
	for _, b := range d.Blocks {
		if b.SpeakerEntityID != "" {
			r, e := x.load("entity", b.SpeakerEntityID, false)
			if e != nil {
				return e
			}
			if r["type"] != "character" {
				return domain.E("invalid_argument", "人物绑定须引用人物对象")
			}
		}
	}
	for _, s := range d.Scenes {
		if s.LocationEntityID != "" {
			r, e := x.load("entity", s.LocationEntityID, false)
			if e != nil {
				return e
			}
			if r["type"] != "location" {
				return domain.E("invalid_argument", "场次地点须引用地点对象")
			}
		}
	}
	return nil
}
func (x *commandTx) initializeScript() error {
	if proof, _ := x.ctx.Value(researchTextInitKey{}).(*researchTextInitCapability); proof != nil {
		return x.initializeResearchMethodText(proof)
	}
	r, e := payload(x.c, "id", "entityId", "blocks", "scenes")
	if e != nil {
		return e
	}
	id, entityID := domain.String(r, "id"), domain.String(r, "entityId")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "剧本身份无效")
	}
	if e = x.scoped(entityID); e != nil {
		return e
	}
	entity, e := x.load("entity", entityID, true)
	if e != nil {
		return e
	}
	if entity["type"] != "script" {
		return domain.E("invalid_argument", "仅剧本对象可开启结构化稿")
	}
	var exists bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM script_documents WHERE entity_id=$1)`, entityID).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("already_exists", "此剧本已有结构化稿，请读取当前修订")
	}
	d := domain.ParseScript("", false)
	if e = strictValue(r["blocks"], &d.Blocks); e != nil {
		return e
	}
	if e = strictValue(r["scenes"], &d.Scenes); e != nil {
		return e
	}
	for i := range d.Blocks {
		d.Blocks[i].ContentRevision = 1
	}
	if e = domain.ValidateScript(d); e != nil {
		return e
	}
	if e = x.scriptRefs(d); e != nil {
		return e
	}
	original := domain.ScriptOriginal{EntityRevision: int64(domain.Number(entity, "revision")), Content: domain.String(entity, "content"), RichText: asRow(entity["properties"])["richText"], SHA256: domain.ScriptHash(domain.String(entity, "content"))}
	if e = x.insert("scriptDocument", domain.Row{"id": id, "entity_id": entityID, "original_document": asRow(original), "document": asRow(d)}); e != nil {
		return e
	}
	return x.update("entity", entity, domain.Row{"content": domain.ScriptText(d)})
}
func (x *commandTx) saveScript() error {
	r, e := payload(x.c, "id", "blocks", "scenes", "storySubject", "storySubjectUpdate", "storySubjectRemove")
	if e != nil {
		return e
	}
	row, d, e := x.scriptRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	entity, e := x.load("entity", domain.String(row, "entity_id"), true)
	if e != nil {
		return e
	}
	var blocks []domain.ScriptBlock
	var scenes []domain.ScriptScene
	if e = strictValue(r["blocks"], &blocks); e != nil {
		return e
	}
	if e = strictValue(r["scenes"], &scenes); e != nil {
		return e
	}
	old := map[string]domain.ScriptBlock{}
	for _, b := range d.Blocks {
		old[b.ID] = b
	}
	sceneChanges := map[string]bool{}
	for _, before := range d.Scenes {
		for _, after := range scenes {
			if before.ID != after.ID {
				continue
			}
			if before.LocationEntityID != after.LocationEntityID {
				sceneChanges[before.ID] = true
			}
			for _, heading := range blocks {
				if heading.ID == after.HeadingBlockID {
					previous, ok := old[before.HeadingBlockID]
					if !ok || previous.Text != heading.Text {
						sceneChanges[before.ID] = true
					}
				}
			}
		}
	}

	retired := map[string]bool{}
	for _, id := range d.RetiredBlockIDs {
		retired[id] = true
	}
	retained := map[string]bool{}
	for _, b := range blocks {
		if retired[b.ID] {
			return domain.E("invalid_argument", "删除的块身份不能复用，请建立新块")
		}
		retained[b.ID] = true
	}
	for _, b := range d.Blocks {
		if !retained[b.ID] {
			d.RetiredBlockIDs = append(d.RetiredBlockIDs, b.ID)
		}
	}
	for i := range blocks {
		b := &blocks[i]
		if before, ok := old[b.ID]; ok {
			b.ContentRevision = before.ContentRevision
			if !domain.ScriptBlockEqual(before, *b) || sceneChanges[b.SceneID] {
				b.ContentRevision++
			}
		} else {
			b.ContentRevision = 1
		}
	}
	d.Blocks, d.Scenes = blocks, scenes
	subjectOperations := 0
	for _, key := range []string{"storySubject", "storySubjectUpdate", "storySubjectRemove"} {
		if _, ok := r[key]; ok {
			subjectOperations++
		}
	}
	if subjectOperations > 1 {
		return domain.E("story_method_action_invalid", "每次只能明确修改一个主体关联")
	}
	for _, key := range []string{"storySubjectUpdate", "storySubjectRemove"} {
		if raw, ok := r[key]; ok {
			if e = x.applyStoryScriptSubjectLifecycle(&d, int64(domain.Number(row, "revision")), key, raw); e != nil {
				return e
			}
		}
	}
	if raw, ok := r["storySubject"]; ok {
		if e = x.applyStoryScriptSubject(&d, raw); e != nil {
			return e
		}
	}
	if e = x.scriptRefs(d); e != nil {
		return e
	}
	if e = x.saveScriptRow(row, d); e != nil {
		return e
	}
	return x.update("entity", entity, domain.Row{"content": domain.ScriptText(d)})
}
func (x *commandTx) upsertScriptRequirement() error {
	r, e := payload(x.c, "id", "requirementId", "text", "blockId", "start", "end", "disposition", "reason")
	if e != nil {
		return e
	}
	row, d, e := x.scriptRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	id := domain.String(r, "requirementId")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "覆盖要求身份无效")
	}
	start, end := domain.Number(r, "start"), domain.Number(r, "end")
	if start != float64(int(start)) || end != float64(int(end)) {
		return domain.E("invalid_argument", "原文区间需用整数 Unicode 字符位置")
	}
	var a domain.ScriptAnchor
	for _, b := range d.Blocks {
		if b.ID == domain.String(r, "blockId") {
			text := []rune(b.Text)
			if start < 0 || end <= start || end > float64(len(text)) {
				return domain.E("range_invalid", "原文区间不在当前块内")
			}
			q := string(text[int(start):int(end)])
			a = domain.ScriptAnchor{SourceScriptID: domain.String(row, "id"), SourceBranchID: x.c.BranchID, BlockSHA256: domain.ScriptHash(b.Text), BlockID: b.ID, BlockContentRevision: b.ContentRevision, ScriptRevision: int64(domain.Number(row, "revision")), Start: int(start), End: int(end), OffsetUnit: "unicode_scalar", Quote: q, SHA256: domain.ScriptHash(q)}
		}
	}
	if a.BlockID == "" {
		return domain.E("not_found", "原文块不存在，请保留旧引用并明确选择当前原文")
	}
	next := domain.ScriptRequirement{ID: id, Revision: 1, Text: domain.String(r, "text"), Anchor: a, Disposition: domain.String(r, "disposition"), Reason: domain.String(r, "reason")}
	if next.Disposition == "" {
		next.Disposition = "active"
	}
	found := false
	for i, old := range d.Requirements {
		if old.ID == id {
			next.Revision = old.Revision + 1
			d.Requirements[i] = next
			found = true
			break
		}
	}
	if !found {
		d.Requirements = append(d.Requirements, next)
	}
	return x.saveScriptRow(row, d)
}
func scriptRequirement(d domain.ScriptDocument, id string) (domain.ScriptRequirement, error) {
	for _, r := range d.Requirements {
		if r.ID == id {
			return r, nil
		}
	}
	return domain.ScriptRequirement{}, domain.E("not_found", "覆盖要求不存在")
}
func (x *commandTx) linkScript() error {
	r, e := payload(x.c, "id", "linkId", "requirementId", "targetEntityId", "takeId", "remove")
	if e != nil {
		return e
	}
	row, d, e := x.scriptRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	id := domain.String(r, "linkId")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "关联身份无效")
	}
	found := -1
	for i, l := range d.Links {
		if l.ID == id {
			found = i
		}
	}
	if r["remove"] == true {
		if found < 0 {
			return domain.E("not_found", "关联不存在")
		}
		d.Links[found].Deleted = true
		d.Links[found].Revision++
		return x.saveScriptRow(row, d)
	}
	req, e := scriptRequirement(d, domain.String(r, "requirementId"))
	if e != nil {
		return e
	}
	if req.Disposition != "active" {
		return domain.E("invalid_argument", "已省略或退役的要求不能新增关联")
	}
	target, e := x.load("entity", domain.String(r, "targetEntityId"), false)
	if e != nil {
		return e
	}
	if target["type"] != "shot" && target["type"] != "panel" {
		return domain.E("invalid_argument", "覆盖对象需为镜头或画格")
	}
	takeID := domain.String(r, "takeId")
	if takeID != "" {
		take, e := x.load("take", takeID, false)
		if e != nil {
			return e
		}
		if take["entity_id"] != target["id"] {
			return domain.E("scope_mismatch", "固定版本不属于此镜头")
		}
	}
	next := domain.ScriptLink{ID: id, Revision: 1, RequirementID: req.ID, TargetEntityID: domain.String(target, "id"), TargetTitle: domain.String(target, "title"), TakeID: takeID}
	if found >= 0 {
		if d.Links[found].RequirementID != req.ID {
			return domain.E("invalid_argument", "关联不能改属其他要求")
		}
		next.Revision = d.Links[found].Revision + 1
		d.Links[found] = next
	} else {
		for _, l := range d.Links {
			if !l.Deleted && l.RequirementID == req.ID && l.TargetEntityID == next.TargetEntityID && l.TakeID == next.TakeID {
				return domain.E("already_exists", "此镜头版本已关联该要求")
			}
		}
		d.Links = append(d.Links, next)
	}
	return x.saveScriptRow(row, d)
}
func (x *commandTx) confirmScriptCoverage() error {
	r, e := payload(x.c, "id", "linkId", "reason", "takeId")
	if e != nil {
		return e
	}
	row, d, e := x.scriptRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	var link domain.ScriptLink
	for i, l := range d.Links {
		if l.ID == domain.String(r, "linkId") && !l.Deleted {
			link = l
			if chosen := domain.String(r, "takeId"); chosen != "" {
				if x.film == nil || !in(x.film.kind, "coverage-confirm", "story-coverage-confirm") {
					return domain.E("invalid_argument", "固定素材须通过明确的制作覆盖确认")
				}
				if !domain.ValidProjectRecipeID(chosen) {
					return filmInvalid("覆盖确认需要真实候选身份")
				}
				if link.TakeID != chosen {
					link.TakeID = chosen
					link.Revision++
					d.Links[i] = link
				}
			}
		}
	}
	if link.ID == "" || link.TakeID == "" {
		return domain.E("evidence_required", "人工确认必须关联具体素材版本")
	}
	req, e := scriptRequirement(d, link.RequirementID)
	if e != nil {
		return e
	}
	if !domain.ScriptAnchorCurrent(d, req.Anchor) || req.Disposition != "active" {
		return domain.E("source_changed", "原文已变化，请先核对并更新覆盖依据")
	}
	target, e := x.load("entity", link.TargetEntityID, true)
	if e != nil {
		return e
	}
	if e = x.scoped(link.TargetEntityID); e != nil {
		return e
	}
	_ = target
	take, e := x.load("take", link.TakeID, true)
	if e != nil {
		return e
	}
	if take["entity_id"] != link.TargetEntityID {
		return domain.E("scope_mismatch", "素材版本已不属于目标")
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	if domain.String(asset, "sha256") == "" || domain.Number(asset, "size") <= 0 {
		return domain.E("evidence_required", "原件未形成可验证的素材")
	}
	var adopted string
	if e = x.tx.QueryRow(x.ctx, `SELECT COALESCE((SELECT id::text FROM takes WHERE entity_id=$1 AND selected LIMIT 1),'')`, link.TargetEntityID).Scan(&adopted); e != nil {
		return e
	}
	c := domain.ScriptConfirmation{ID: domain.ID(), RequirementID: req.ID, RequirementRevision: req.Revision, LinkID: link.ID, LinkRevision: link.Revision, Anchor: req.Anchor, TakeID: link.TakeID, AssetID: domain.String(asset, "id"), SHA256: domain.String(asset, "sha256"), AdoptedTakeID: adopted, ActorID: x.p.UserID, Reason: strings.TrimSpace(domain.String(r, "reason"))}
	if x.film != nil && in(x.film.kind, "coverage-confirm", "story-coverage-confirm") {
		c.ID = domain.FilmDerivedID(x.c.CommandID, x.film.kind, "confirmation/"+link.ID)
	}
	d.Confirmations = append(d.Confirmations, c)
	return x.saveScriptRow(row, d)
}
func (x *commandTx) proposeScriptShot() error {
	r, e := payload(x.c, "id", "proposalId", "requirementId", "title", "description", "durationSeconds")
	if e != nil {
		return e
	}
	row, d, e := x.scriptRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	req, e := scriptRequirement(d, domain.String(r, "requirementId"))
	if e != nil {
		return e
	}
	if !domain.ScriptAnchorCurrent(d, req.Anchor) || req.Disposition != "active" {
		return domain.E("source_changed", "先核对当前原文，再建立补镜提案")
	}
	p := domain.ScriptProposal{ID: domain.String(r, "proposalId"), RequirementID: req.ID, RequirementRevision: req.Revision, Anchor: req.Anchor, Title: domain.String(r, "title"), Description: domain.String(r, "description"), DurationSeconds: domain.Number(r, "durationSeconds"), State: "proposed", TargetEntityID: domain.ID(), LinkID: domain.ID()}
	if x.film != nil && x.film.kind == "story-shot-propose" {
		p.TargetEntityID = domain.StoryMethodDerivedID(x.c.CommandID, "shot", p.ID)
		p.LinkID = domain.StoryMethodDerivedID(x.c.CommandID, "link", p.ID)
	}
	if x.film != nil && x.film.kind == "research-shot-propose" {
		p.TargetEntityID = domain.ResearchMethodDerivedID(x.c.CommandID, "shot", p.ID)
		p.LinkID = domain.ResearchMethodDerivedID(x.c.CommandID, "link", p.ID)
	}
	d.Proposals = append(d.Proposals, p)
	return x.saveScriptRow(row, d)
}
func (x *commandTx) applyScriptShot() error {
	r, e := payload(x.c, "id", "proposalId", "confirmed")
	if e != nil {
		return e
	}
	if r["confirmed"] != true {
		return domain.E("confirmation_required", "请核对提案内容，再明确新增镜头与关联")
	}
	row, d, e := x.scriptRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	for i := range d.Proposals {
		p := &d.Proposals[i]
		if p.ID != domain.String(r, "proposalId") {
			continue
		}
		if p.State != "proposed" {
			return domain.E("already_applied", "提案已应用，请查看原镜头")
		}
		req, e := scriptRequirement(d, p.RequirementID)
		if e != nil {
			return e
		}
		if req.Revision != p.RequirementRevision || !domain.ScriptAnchorCurrent(d, p.Anchor) {
			return domain.E("source_changed", "补镜原文或要求已变化，请建立新提案")
		}
		properties, e := x.researchShotProperties(domain.String(row, "id"), *p)
		if e != nil {
			return e
		}
		if e = x.insert("entity", domain.Row{"id": p.TargetEntityID, "type": "shot", "title": p.Title, "content": p.Description, "properties": properties}); e != nil {
			return e
		}
		if proof, _ := x.ctx.Value(researchShotNumberKey{}).(*researchShotNumberCapability); proof != nil {
			// researchShotProperties above has verified this server-only capability.
			// Reuse the project's current-board append policy; the complete preview
			// and apply both run under the same project lock and include this position.
			e = x.placeImportedEntity(p.TargetEntityID)
		} else {
			// Preserve ordinary Script/Story command placement and all old receipts.
			e = x.insert("boardItem", domain.Row{"id": domain.ID(), "board_id": x.project["board_id"], "entity_id": p.TargetEntityID, "x": 0, "y": 0})
		}
		if e != nil {
			return e
		}
		d.Links = append(d.Links, domain.ScriptLink{ID: p.LinkID, Revision: 1, RequirementID: p.RequirementID, TargetEntityID: p.TargetEntityID, TargetTitle: p.Title})
		p.State = "applied"
		p.AppliedCommandID = x.c.CommandID
		return x.saveScriptRow(row, d)
	}
	return domain.E("not_found", "补镜提案不存在")
}
func (x *commandTx) guardScriptEntity(before, patch domain.Row) error {
	if before["type"] != "script" {
		return nil
	}
	changed := false
	if v, ok := patch["content"]; ok && !reflect.DeepEqual(v, before["content"]) {
		changed = true
	}
	if p, ok := patch["properties"]; ok {
		a, b := asRow(before["properties"]), asRow(p)
		if !reflect.DeepEqual(a["richText"], b["richText"]) || !reflect.DeepEqual(a["scriptBlocks"], b["scriptBlocks"]) {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	var exists bool
	if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM script_documents WHERE entity_id=$1)`, before["id"]).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("structured_script_required", "此剧本已开启结构化稿，请在剧本编辑器中保存正文；旧富文本原件已保留")
	}
	return nil
}
func (x *commandTx) captureScriptRevisions() error {
	for _, c := range x.changes {
		if c.ResourceType != "scriptDocument" || c.After == nil {
			continue
		}
		raw, e := json.Marshal(c.After)
		if e != nil {
			return e
		}
		id := domain.ID()
		if x.film != nil && strings.HasPrefix(x.film.kind, "story-") {
			id = domain.StoryMethodDerivedID(x.c.CommandID, "script-revision", c.ResourceID)
		}
		if _, e = x.tx.Exec(x.ctx, `INSERT INTO script_revisions(id,workspace_id,project_id,branch_id,script_id,revision,command_id,actor_id,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, x.p.WorkspaceID, x.c.ProjectID, c.After["branch_id"], c.ResourceID, c.After["revision"], x.c.CommandID, x.p.UserID, raw); e != nil {
			return e
		}
	}
	return nil
}
func (x *commandTx) guardScriptProjection() error {
	for _, c := range x.changes {
		if c.ResourceType != "entity" || c.After == nil || c.After["type"] != "script" {
			continue
		}
		var raw []byte
		e := x.tx.QueryRow(x.ctx, `SELECT document FROM script_documents WHERE entity_id=$1`, c.ResourceID).Scan(&raw)
		if e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				continue
			}
			return e
		}
		var d domain.ScriptDocument
		if e = json.Unmarshal(raw, &d); e != nil {
			return e
		}
		if domain.String(c.After, "content") != domain.ScriptText(d) {
			return domain.E("structured_script_required", "修改会使剧本结构与正文不一致，请在结构化编辑器提交")
		}
	}
	return nil
}
func (s *Store) ScriptRevision(ctx context.Context, p Principal, project, branch, id string, revision int64) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw []byte
	if e := s.Pool.QueryRow(ctx, `SELECT snapshot FROM script_revisions WHERE project_id=$1 AND branch_id=$2 AND script_id=$3 AND revision=$4`, project, branch, id, revision).Scan(&raw); e != nil {
		return nil, domain.E("not_found", "此剧本历史修订不可用")
	}
	row := domain.Row{}
	if e := json.Unmarshal(raw, &row); e != nil {
		return nil, e
	}
	// The immutable revision is still read from its original snapshot. Supplying
	// the server's structured digest avoids clients emulating Go JSON encoding.
	document, e := json.Marshal(row["document"])
	if e != nil {
		return nil, e
	}
	var doc domain.ScriptDocument
	if e = json.Unmarshal(document, &doc); e != nil {
		return nil, e
	}
	if e = domain.ValidateScript(doc); e != nil {
		return nil, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	row["document_sha256"] = domain.ScriptDocumentSHA256(doc)
	return API(row), nil
}

func (s *Store) ScriptCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT result FROM commands WHERE id=$1 AND project_id=$2 AND branch_id=$3 AND (type LIKE 'script.%' OR type LIKE 'coverage.%')`, id, project, branch).Scan(&raw)
	if e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, domain.E("not_found", "服务器尚无此提交的已完成回执；这不表示请求一定未到达")
		}
		return nil, e
	}
	out := domain.Row{}
	e = json.Unmarshal(raw, &out)
	return out, e
}
