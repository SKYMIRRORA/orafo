package data

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const emotionRelationRole = "emotion-design"

// The source is resolved inside the original command transaction. A canonical
// document is authoritative even when it contains just one raw-text block.
func (x *commandTx) emotionSource(entity domain.Row) (*domain.EmotionSource, domain.ScriptDocument, string, error) {
	id := domain.String(entity, "id")
	var raw []byte
	err := x.tx.QueryRow(x.ctx, `SELECT to_jsonb(s) FROM script_documents s WHERE entity_id=$1 AND project_id=$2 AND branch_id=$3 FOR UPDATE`, id, x.c.ProjectID, x.c.BranchID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		text := domain.EmotionEntityText(domain.String(entity, "content"))
		return &domain.EmotionSource{Kind: "entity", ID: id, Revision: int64(domain.Number(entity, "revision")), SHA256: domain.ScriptHash(text)}, domain.ScriptDocument{}, text, nil
	}
	if err != nil {
		return nil, domain.ScriptDocument{}, "", err
	}
	var row domain.Row
	if err = json.Unmarshal(raw, &row); err != nil {
		return nil, domain.ScriptDocument{}, "", err
	}
	row, err = x.load("scriptDocument", domain.String(row, "id"), true)
	if err != nil {
		return nil, domain.ScriptDocument{}, "", err
	}
	doc, err := decodeScript(row)
	if err != nil || domain.ValidateScript(doc) != nil {
		return nil, domain.ScriptDocument{}, "", domain.E("emotion_source_invalid", "结构化原稿无法完整读取，请先核对原稿")
	}
	text := domain.ScriptText(doc)
	return &domain.EmotionSource{Kind: "script", ID: domain.String(row, "id"), Revision: int64(domain.Number(row, "revision")), SHA256: domain.ScriptHash(text)}, doc, text, nil
}

func emotionAnchorCurrent(a domain.EmotionAnchor, source *domain.EmotionSource, doc domain.ScriptDocument, text string) bool {
	if source == nil || a.SourceKind != source.Kind || a.SourceID != source.ID || a.SourceRevision != source.Revision {
		return false
	}
	if source.Kind == "script" {
		found := false
		for _, block := range doc.Blocks {
			if block.ID == a.BlockID {
				if block.ContentRevision != a.BlockRevision || domain.ScriptHash(block.Text) != a.BlockSHA256 {
					return false
				}
				text, found = block.Text, true
				break
			}
		}
		if !found {
			return false
		}
	}
	runes := []rune(text)
	return a.Start >= 0 && a.End > a.Start && a.End <= len(runes) && string(runes[a.Start:a.End]) == a.Quote && domain.ScriptHash(a.Quote) == a.SHA256
}

// An attachment relation is branch-local and remapped by the existing branch
// and archive systems; the JSON keeps the original owner as provenance.
func (x *commandTx) emotionAttachment(entityID, recordID string) (domain.Row, domain.EmotionDesignRecord, error) {
	rr, err := rows(x.ctx, x.tx, `SELECT to_jsonb(r) FROM relations r WHERE project_id=$1 AND branch_id=$2 AND target_id=$3 AND role=$4`, x.c.ProjectID, x.c.BranchID, entityID, emotionRelationRole)
	if err != nil {
		return nil, domain.EmotionDesignRecord{}, err
	}
	if len(rr) > 1 {
		return nil, domain.EmotionDesignRecord{}, domain.E("emotion_attachment_conflict", "此原稿有多个情绪设计附件，请先核对来源")
	}
	if len(rr) == 0 {
		var exists bool
		if err = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, recordID).Scan(&exists); err != nil {
			return nil, domain.EmotionDesignRecord{}, err
		}
		if exists {
			return nil, domain.EmotionDesignRecord{}, domain.E("emotion_attachment_conflict", "附件身份已被使用，请重新读取当前原稿")
		}
		return nil, domain.EmotionDesignRecord{}, nil
	}
	if domain.String(rr[0], "type") != "annotation" || domain.String(rr[0], "source_id") != recordID {
		return nil, domain.EmotionDesignRecord{}, domain.E("emotion_attachment_conflict", "情绪设计附件已存在，请读取原附件后重试")
	}
	row, err := x.load("entity", recordID, true)
	if err != nil {
		return nil, domain.EmotionDesignRecord{}, err
	}
	if domain.String(row, "type") != "note" {
		return nil, domain.EmotionDesignRecord{}, domain.E("emotion_design_invalid", "情绪设计附件类型无效")
	}
	record, err := domain.DecodeEmotionDesignRecord(domain.String(row, "content"))
	return row, record, err
}

func (x *commandTx) emotionTarget(entityID, recordID string) (domain.Row, error) {
	if err := x.scoped(entityID); err != nil {
		return nil, err
	}
	if err := x.scoped(recordID); err != nil {
		return nil, err
	}
	entity, err := x.load("entity", entityID, true)
	if err != nil {
		return nil, err
	}
	if domain.EmotionNoteReserved(entity) {
		return nil, domain.E("emotion_design_invalid", "情绪设计不能附着到另一个情绪附件")
	}
	switch domain.String(entity, "type") {
	case "script", "text", "note":
	default:
		return nil, domain.E("emotion_design_invalid", "首批情绪设计仅附着到真实文字原稿")
	}
	return entity, nil
}

func (x *commandTx) saveEmotionDesign() error {
	in, err := domain.DecodeEmotionDesignSave(x.c.Payload)
	if err != nil {
		return err
	}
	entity, err := x.emotionTarget(in.EntityID, in.RecordID)
	if err != nil {
		return err
	}
	oldRow, old, err := x.emotionAttachment(in.EntityID, in.RecordID)
	if err != nil {
		return err
	}
	provenance := oldRow != nil && (old.OwnerProjectID != x.c.ProjectID || old.OwnerBranchID != x.c.BranchID || old.OwnerEntityID != in.EntityID)
	if provenance && !in.Rebind {
		return domain.E("emotion_rebind_required", "这是其他分支或归档的来源记录，请明确重新绑定当前原稿")
	}
	current, doc, text, err := x.emotionSource(entity)
	if err != nil {
		return err
	}
	if in.Source != nil && !reflect.DeepEqual(in.Source, current) {
		return domain.E("emotion_source_changed", "原稿已经变化，请读取当前原稿后重新核对")
	}
	previous := map[string]domain.EmotionAnchor{}
	for _, beat := range old.Beats {
		previous[beat.ID] = beat.Anchor
	}
	for _, beat := range in.Beats {
		if !emotionAnchorCurrent(beat.Anchor, current, doc, text) && (in.Rebind || oldRow == nil || !reflect.DeepEqual(previous[beat.ID], beat.Anchor)) {
			return domain.E("emotion_anchor_stale", "新增或修改的节拍引用已变化，请重新选择当前原文")
		}
	}
	record := domain.EmotionDesignRecord{Format: domain.EmotionDesignFormat, SchemaVersion: 1, OwnerProjectID: x.c.ProjectID, OwnerBranchID: x.c.BranchID, OwnerEntityID: in.EntityID, Source: in.Source, Intent: in.Intent, Beats: in.Beats, Reveals: in.Reveals}
	content, _ := json.Marshal(record)
	if len(content) > domain.EmotionDesignMaxBytes {
		return domain.E("emotion_design_invalid", "情绪设计记录超过256 KiB，请减少节拍或引用范围")
	}
	x.emotionDesignWrite = true
	defer func() { x.emotionDesignWrite = false }()
	if oldRow != nil {
		return x.update("entity", oldRow, domain.Row{"content": string(content)})
	}
	if err = x.insert("entity", domain.Row{"id": in.RecordID, "type": "note", "title": "创作意图与关键节拍", "content": string(content), "properties": domain.Row{"tags": []any{domain.EmotionDesignFormat}}}); err != nil {
		return err
	}
	return x.insert("relation", domain.Row{"id": domain.ID(), "source_id": in.RecordID, "target_id": in.EntityID, "type": "annotation", "role": emotionRelationRole})
}

func (x *commandTx) reviewEmotionDesign() error {
	in, err := domain.DecodeEmotionDesignReview(x.c.Payload)
	if err != nil {
		return err
	}
	entity, err := x.emotionTarget(in.EntityID, in.RecordID)
	if err != nil {
		return err
	}
	row, record, err := x.emotionAttachment(in.EntityID, in.RecordID)
	if err != nil {
		return err
	}
	if row == nil {
		return domain.E("emotion_design_missing", "请先保存创作意图与关键节拍")
	}
	if record.OwnerProjectID != x.c.ProjectID || record.OwnerBranchID != x.c.BranchID || record.OwnerEntityID != in.EntityID {
		return domain.E("emotion_rebind_required", "来源附件需明确重新绑定后才能审校")
	}
	current, doc, text, err := x.emotionSource(entity)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(in.Source, current) {
		return domain.E("emotion_source_changed", "原稿已变化，请读取当前原稿后审校")
	}
	selected, order := map[string]bool{}, map[string]int{}
	for _, id := range in.BeatIDs {
		selected[id] = true
	}
	for i, b := range record.Beats {
		order[b.ID] = i
	}
	for id := range selected {
		if _, ok := order[id]; !ok {
			return domain.E("emotion_review_invalid", "局部审校包含不存在的节拍，请读取已保存记录")
		}
	}
	findings := []domain.EmotionFinding{}
	add := func(beatID, revealID, code, message, severity string, anchor *domain.EmotionAnchor) {
		findings = append(findings, domain.EmotionFinding{ID: domain.ID(), BeatID: beatID, RevealID: revealID, Code: code, Message: message, Severity: severity, Status: "open", Anchor: anchor})
	}
	for _, b := range record.Beats {
		if !selected[b.ID] {
			continue
		}
		a := b.Anchor
		if !emotionAnchorCurrent(a, current, doc, text) {
			add(b.ID, "", "anchor_stale", "此节拍引用的原文或版本已变化，需要重新选择核对。", "warning", &a)
		}
		for _, field := range []struct{ value, code, message string }{{b.Event, "event_missing", "请写明这一拍实际发生的事件。"}, {b.Choice, "choice_missing", "尚未记录人物在这一拍作出的选择。"}, {b.Cost, "cost_missing", "尚未记录这一选择的代价或阻力。"}, {b.Feeling, "feeling_missing", "尚未记录希望观众在这一拍感到什么。"}} {
			if strings.TrimSpace(field.value) == "" {
				add(b.ID, "", field.code, field.message, "suggestion", &a)
			}
		}
	}
	for _, r := range record.Reveals {
		relevant := selected[r.RevealBeatID]
		for _, id := range append(append([]string{}, r.SetupBeatIDs...), r.PayoffBeatIDs...) {
			relevant = relevant || selected[id]
		}
		if !relevant {
			continue
		}
		if len(r.SetupBeatIDs) == 0 {
			add(r.RevealBeatID, r.ID, "setup_missing", "此揭示尚未关联铺垫节拍，请核对是否需要前置线索。", "suggestion", nil)
		}
		if len(r.PayoffBeatIDs) == 0 {
			add(r.RevealBeatID, r.ID, "payoff_missing", "此揭示尚未关联回收节拍，请核对后续行动或情绪落点。", "suggestion", nil)
		}
		for _, id := range r.SetupBeatIDs {
			if order[id] >= order[r.RevealBeatID] {
				add(id, r.ID, "setup_order", "铺垫位于揭示同拍或之后，请核对关键节拍顺序。", "warning", nil)
			}
		}
		for _, id := range r.PayoffBeatIDs {
			if order[id] <= order[r.RevealBeatID] {
				add(id, r.ID, "payoff_order", "回收位于揭示同拍或之前，请核对关键节拍顺序。", "warning", nil)
			}
		}
		if strings.TrimSpace(r.AudienceBefore) == "" || strings.TrimSpace(r.AudienceAfter) == "" {
			add(r.RevealBeatID, r.ID, "audience_knowledge_missing", "请补上揭示前后观众分别知道什么。", "suggestion", nil)
		} else if strings.TrimSpace(r.AudienceBefore) == strings.TrimSpace(r.AudienceAfter) {
			add(r.RevealBeatID, r.ID, "audience_knowledge_unchanged", "记录中的观众信息前后相同，请核对这次揭示带来的变化。", "suggestion", nil)
		}
	}
	record.Review = &domain.EmotionReview{Method: "deterministic", NoteRevision: int64(domain.Number(row, "revision")) + 1, Source: current, DesignDigest: domain.EmotionDesignDigest(record), BeatIDs: in.BeatIDs, Findings: findings}
	if len(findings) > 512 {
		return domain.E("emotion_review_too_large", "本次审校问题超过512条，请缩小选择范围后再审校；原记录保持不变")
	}
	if err = record.Validate(); err != nil {
		return err
	}
	content, _ := json.Marshal(record)
	if len(content) > domain.EmotionDesignMaxBytes {
		return domain.E("emotion_design_invalid", "审校记录超过256 KiB，请缩小本次选择范围")
	}
	x.emotionDesignWrite = true
	defer func() { x.emotionDesignWrite = false }()
	return x.update("entity", row, domain.Row{"content": string(content)})
}

// Every generic writer passes these three hooks, including undo and specialized
// commands. Only dedicated saves/reviews can author a current attachment.
func (x *commandTx) guardEmotionWrite(kind string, before, after domain.Row) error {
	if x.emotionDesignWrite {
		return nil
	}
	clone := x.emotionProvenanceImport || x.c.Type == "project.import" || x.c.Type == "branch.create" || x.c.Type == "branch.merge"
	reserved := kind == "entity" && (domain.EmotionNoteReserved(before) || domain.EmotionNoteReserved(after))
	if reserved {
		if !clone {
			return domain.E("emotion_reserved", "情绪设计附件只能通过创作意图入口保存或审校")
		}
		if after != nil {
			r, err := domain.DecodeEmotionDesignRecord(domain.String(after, "content"))
			if err != nil {
				return err
			}
			if domain.String(after, "type") != "note" {
				return domain.E("emotion_reserved", "来源情绪附件必须是注释记录")
			}
			if r.OwnerProjectID == x.c.ProjectID && r.OwnerBranchID == x.c.BranchID && r.OwnerEntityID != "" {
				return domain.E("emotion_reserved", "复制或导入不能伪造当前原稿的情绪设计归属")
			}
		}
	}
	if kind == "relation" {
		isReserved := func(r domain.Row) bool { return r != nil && domain.String(r, "role") == emotionRelationRole }
		for _, r := range []domain.Row{before, after} {
			if r == nil {
				continue
			}
			for _, key := range []string{"source_id", "target_id"} {
				id := domain.String(r, key)
				if id == "" {
					continue
				}
				entity, err := one(x.ctx, x.tx, "creative_entities", id, x.c.ProjectID, false)
				if err == nil && domain.EmotionNoteReserved(entity) {
					reserved = true
				}
			}
		}
		if reserved || isReserved(before) || isReserved(after) {
			if !clone {
				return domain.E("emotion_reserved", "情绪设计关联只能由专用入口维护")
			}
			if after != nil && (domain.String(after, "type") != "annotation" || domain.String(after, "role") != emotionRelationRole) {
				return domain.E("emotion_reserved", "来源情绪附件关联格式无效")
			}
			if after != nil {
				source, err := one(x.ctx, x.tx, "creative_entities", domain.String(after, "source_id"), x.c.ProjectID, false)
				if err != nil {
					return err
				}
				target, err := one(x.ctx, x.tx, "creative_entities", domain.String(after, "target_id"), x.c.ProjectID, false)
				if err != nil {
					return err
				}
				if !domain.EmotionNoteReserved(source) || domain.EmotionNoteReserved(target) || domain.String(source, "branch_id") != x.c.BranchID || domain.String(target, "branch_id") != x.c.BranchID {
					return domain.E("emotion_reserved", "来源情绪设计关联必须连接同分支的真实附件与原稿")
				}
			}
		}
	}
	if kind == "boardItem" && after != nil {
		entity, err := one(x.ctx, x.tx, "creative_entities", domain.String(after, "entity_id"), x.c.ProjectID, false)
		if err == nil && domain.EmotionNoteReserved(entity) {
			return domain.E("emotion_reserved", "情绪设计附件不作为画布正文节点展示")
		}
	}
	return nil
}

// Deleting the actual source also removes its hidden annotations atomically.
// Other real references still veto the ordinary deletion and roll this back.
func (x *commandTx) removeEmotionAttachments(entity domain.Row) error {
	if domain.EmotionNoteReserved(entity) {
		return domain.E("emotion_reserved", "请从原稿入口修订情绪设计附件")
	}
	rr, err := rows(x.ctx, x.tx, `SELECT to_jsonb(r) FROM relations r WHERE project_id=$1 AND branch_id=$2 AND target_id=$3 AND type='annotation' AND role=$4`, x.c.ProjectID, x.c.BranchID, entity["id"], emotionRelationRole)
	if err != nil {
		return err
	}
	for _, relation := range rr {
		note, err := x.load("entity", domain.String(relation, "source_id"), false)
		if err != nil {
			return err
		}
		if _, err = domain.DecodeEmotionDesignRecord(domain.String(note, "content")); err != nil {
			return err
		}
		var other int
		if err = x.tx.QueryRow(x.ctx, `SELECT count(*) FROM relations WHERE (source_id=$1 OR target_id=$1) AND id<>$2`, note["id"], relation["id"]).Scan(&other); err != nil {
			return err
		}
		if other > 0 {
			return domain.E("resource_in_use", "情绪设计附件还有其他引用，原稿尚未删除")
		}
		x.emotionDesignWrite = true
		err = x.remove("relation", relation)
		if err == nil {
			err = x.remove("entity", note)
		}
		x.emotionDesignWrite = false
		if err != nil {
			return err
		}
		x.emotionChangesAuthorized = true
	}
	return nil
}

// Only original, server-recorded source deletion changes may restore an
// attachment through generic undo; callers cannot supply the change list.
func emotionDeletionUndo(kind string, changes []domain.Change) bool {
	if kind != "entity.delete" {
		return false
	}
	targets, notes := map[string]bool{}, map[string]bool{}
	for _, c := range changes {
		if c.ResourceType == "entity" && c.Before != nil && c.After == nil {
			if domain.EmotionNoteReserved(c.Before) {
				notes[c.ResourceID] = true
			} else {
				targets[c.ResourceID] = true
			}
		}
	}
	if len(notes) == 0 || len(targets) != 1 {
		return false
	}
	linked := map[string]bool{}
	for _, c := range changes {
		if c.ResourceType == "relation" && c.Before != nil && c.After == nil && domain.String(c.Before, "type") == "annotation" && domain.String(c.Before, "role") == emotionRelationRole && notes[domain.String(c.Before, "source_id")] && targets[domain.String(c.Before, "target_id")] {
			linked[domain.String(c.Before, "source_id")] = true
		}
	}
	return len(linked) == len(notes)
}

// Adjacent domain commands can record their own SQL writes. Check the actual
// transaction too, so bypassing entity.update cannot author an attachment.
func (x *commandTx) guardEmotionChanges() error {
	if x.c.Type == domain.EmotionDesignSave || x.c.Type == domain.EmotionDesignReviewCommand || x.emotionChangesAuthorized || x.c.Type == "branch.create" || x.c.Type == "branch.merge" {
		return nil
	}
	for _, c := range x.changes {
		if err := x.guardEmotionWrite(c.ResourceType, c.Before, c.After); err != nil {
			return err
		}
	}
	return nil
}
