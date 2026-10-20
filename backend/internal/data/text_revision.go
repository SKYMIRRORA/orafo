package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type TextRevisionPreview struct {
	Plan              domain.TextRevisionPlanV1 `json:"plan"`
	CommandScope      domain.Scope              `json:"commandScope"`
	ExpectedRevisions map[string]int64          `json:"expectedRevisions"`
}
type TextRevisionUndoPreview struct {
	CommandID         string                        `json:"commandId"`
	Plan              domain.TextRevisionUndoPlanV1 `json:"plan"`
	CommandScope      domain.Scope                  `json:"commandScope"`
	ExpectedRevisions map[string]int64              `json:"expectedRevisions"`
}
type textRevisionReads struct {
	ctx             context.Context
	q               querier
	p               Principal
	project, branch string
	cache           map[string]domain.Row
	entities        map[string]bool
	revisions       map[string]int64
}

func newTextRevisionReads(ctx context.Context, q querier, p Principal, project, branch string) *textRevisionReads {
	return &textRevisionReads{ctx: ctx, q: q, p: p, project: project, branch: branch, cache: map[string]domain.Row{}, entities: map[string]bool{}, revisions: map[string]int64{}}
}
func (r *textRevisionReads) row(kind, id string) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "文字资源身份无效")
	}
	key := kind + ":" + id
	if v, ok := r.cache[key]; ok {
		return v, nil
	}
	table, ok := tableNames[kind]
	if !ok {
		return nil, domain.E("invalid_argument", "不支持的文字资源")
	}
	v, e := one(r.ctx, r.q, table, id, r.project, false)
	if e != nil {
		return nil, e
	}
	if domain.String(v, "workspace_id") != r.p.WorkspaceID || domain.String(v, "branch_id") != r.branch {
		return nil, domain.E("scope_mismatch", "文字资源不在指定工作区或分支")
	}
	r.cache[key] = v
	return v, nil
}
func (r *textRevisionReads) writing(kind string, v domain.Row) {
	r.revisions[domain.String(v, "id")] = int64(domain.Number(v, "revision"))
	if kind == "entity" {
		r.entities[domain.String(v, "id")] = true
	}
}
func (r *textRevisionReads) commandScope() domain.Scope {
	ids := []string{}
	for id := range r.entities {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return domain.Scope{EntityIDs: ids}
}
func (r *textRevisionReads) identity() domain.TextRevisionIdentity {
	return domain.TextRevisionIdentity{WorkspaceID: r.p.WorkspaceID, ProjectID: r.project, BranchID: r.branch, ActorID: r.p.UserID}
}
func (r *textRevisionReads) source(t domain.TextRevisionTarget) (domain.TextRevisionSource, error) {
	s := domain.TextRevisionSource{Scope: r.identity(), Target: t}
	kind := "entity"
	if t.Kind == "script-block" {
		kind = "scriptDocument"
	}
	if t.Kind == "caption-text" {
		kind = "caption"
	}
	row, e := r.row(kind, t.ResourceID)
	if e != nil {
		return s, e
	}
	r.writing(kind, row)
	s.Revision = int64(domain.Number(row, "revision"))
	switch t.Kind {
	case "entity-content":
		typ := domain.String(row, "type")
		if typ != "text" && typ != "note" && typ != "script" {
			return s, domain.E("invalid_argument", "仅普通文稿支持此文字目标")
		}
		props := asRow(row["properties"])
		if props["richText"] != nil || props["scriptBlocks"] != nil {
			s.BlockedCode = "rich_text_projection_required"
		}
		var structured bool
		e = r.q.QueryRow(r.ctx, `SELECT EXISTS(SELECT 1 FROM script_documents WHERE entity_id=$1 AND project_id=$2 AND branch_id=$3)`, t.ResourceID, r.project, r.branch).Scan(&structured)
		if e != nil {
			return s, e
		}
		if structured {
			s.BlockedCode = "structured_script_required"
		}
		s.OwnerEntityID = t.ResourceID
		s.Text = domain.String(row, "content")
		s.Label = domain.String(row, "title")
		s.Location = "文稿正文"
	case "script-block":
		doc, e := decodeScript(row)
		if e != nil {
			return s, e
		}
		ent, e := r.row("entity", domain.String(row, "entity_id"))
		if e != nil {
			return s, e
		}
		if ent["type"] != "script" {
			return s, domain.E("invalid_argument", "剧本所属对象无效")
		}
		r.writing("entity", ent)
		found := false
		for i, b := range doc.Blocks {
			if b.ID == t.PartID {
				if found {
					return s, domain.E("invalid_argument", "剧本块身份重复")
				}
				found = true
				s.Text = b.Text
				s.ContentRevision = b.ContentRevision
				s.Location = fmt.Sprintf("剧本第 %d 块", i+1)
			}
		}
		if !found {
			return s, domain.E("not_found", "剧本块已不存在")
		}
		s.OwnerEntityID = domain.String(ent, "id")
		s.Label = domain.String(ent, "title")
	case "caption-text":
		s.Text = domain.String(row, "text")
		s.Label = "时间线字幕"
		s.Location = fmt.Sprintf("%.3f–%.3f 秒", domain.Number(row, "start_tick")/1000, domain.Number(row, "end_tick")/1000)
	case "design-layer":
		if row["type"] != "design" && row["type"] != "panel" {
			return s, domain.E("invalid_argument", "只支持现有设计文字层")
		}
		props := asRow(row["properties"])
		raw, ok := props["elements"].([]any)
		if !ok {
			return s, domain.E("not_found", "文字层已不存在")
		}
		found := false
		for i, item := range raw {
			el := asRow(item)
			if domain.String(el, "id") == t.PartID {
				if found {
					return s, domain.E("invalid_argument", "文字层身份重复")
				}
				found = true
				if el["type"] != "text" {
					return s, domain.E("invalid_argument", "目标不是可编辑文字层")
				}
				var ok bool
				s.Text, ok = el["text"].(string)
				if !ok {
					return s, domain.E("invalid_argument", "文字层正文无效")
				}
				s.Location = fmt.Sprintf("第 %d 个文字层", i+1)
			}
		}
		if !found {
			return s, domain.E("not_found", "文字层已不存在")
		}
		s.OwnerEntityID = t.ResourceID
		s.Label = domain.String(row, "title")
	default:
		return s, domain.E("invalid_argument", "未知文字目标类型")
	}
	if s.Label == "" {
		s.Label = "未命名文稿"
	}
	if s.OwnerEntityID != "" {
		field := "content"
		if t.Kind == "design-layer" {
			field = "properties"
		}
		var locked bool
		e = r.q.QueryRow(r.ctx, `SELECT EXISTS(SELECT 1 FROM constraints WHERE entity_id=$1 AND project_id=$2 AND branch_id=$3 AND enabled AND field=$4)`, s.OwnerEntityID, r.project, r.branch, field).Scan(&locked)
		if e != nil {
			return s, e
		}
		if locked {
			s.BlockedCode = "constraint_violation"
		}
	}
	return s, nil
}
func (r *textRevisionReads) read(scope domain.TextRevisionScope) ([]domain.TextRevisionSource, []domain.TextRevisionSpeechSource, error) {
	sources := []domain.TextRevisionSource{}
	for _, t := range scope.Targets {
		s, e := r.source(t)
		if e != nil {
			return nil, nil, e
		}
		sources = append(sources, s)
	}
	// Only persisted caption->source take->speech segment provenance supplies a
	// relationship in this generation. Matching prose never creates a link.
	bySpeech := map[domain.SpeechRevisionTarget]domain.TextRevisionSpeechSource{}
	for _, t := range scope.Targets {
		if t.Kind != "caption-text" {
			continue
		}
		caption := r.cache["caption:"+t.ResourceID]
		a := asRow(caption["source_anchor"])
		if len(a) == 0 || a["needsReview"] == true {
			continue
		}
		take, e := r.row("take", domain.String(a, "takeId"))
		if e != nil {
			continue
		}
		prov := asRow(take["provenance"])
		if prov["kind"] != "speech_segment" {
			continue
		}
		target := domain.SpeechRevisionTarget{DocumentID: domain.String(prov, "speechDocumentId"), SegmentID: domain.String(prov, "speechSegmentId")}
		docrow, e := r.row("speechDocument", target.DocumentID)
		if e != nil {
			continue
		}
		doc, e := decodeSpeech(docrow)
		if e != nil {
			return nil, nil, e
		}
		clip, e := r.row("clip", domain.String(a, "usageId"))
		if e != nil {
			continue
		}
		trans, e := r.row("transcript", domain.String(a, "transcriptId"))
		if e != nil {
			continue
		}
		if ValidateCaptionSources(domain.Snapshot{Captions: []domain.Row{API(caption)}, Clips: []domain.Row{API(clip)}, Transcripts: []domain.Row{API(trans)}}) != nil {
			continue
		}
		for _, segment := range doc.Segments {
			if segment.ID != target.SegmentID || segment.SelectedTakeID != domain.String(take, "id") || segment.SelectedDigest != domain.String(prov, "speechDigest") {
				continue
			}
			voice, ok := domain.SpeechVoice(doc, segment.VoiceVersionID)
			if !ok || domain.SpeechSegmentDigest(segment, voice) != segment.SelectedDigest {
				continue
			}
			source := bySpeech[target]
			source.Scope = r.identity()
			source.Target = target
			source.Revision = int64(domain.Number(docrow, "revision"))
			source.ContentRevision = segment.ContentRevision
			source.Text = segment.Text
			source.SelectedTakeID = segment.SelectedTakeID
			source.SelectedDigest = segment.SelectedDigest
			source.NeedsReview = segment.SelectionNeedsReview
			source.LinkedTargets = append(source.LinkedTargets, t)
			// Current caption text is intentionally absent: changing it does not rewrite
			// original fixed speech provenance. Source/take identities remain part of proof.
			source.LinkProofSHA256 = Hash(target.DocumentID + ":" + target.SegmentID + ":" + segment.SelectedTakeID + ":" + segment.SelectedDigest)
			bySpeech[target] = source
		}
	}
	speech := []domain.TextRevisionSpeechSource{}
	keys := []domain.SpeechRevisionTarget{}
	for t := range bySpeech {
		keys = append(keys, t)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].DocumentID+keys[i].SegmentID < keys[j].DocumentID+keys[j].SegmentID
	})
	for _, target := range keys {
		speech = append(speech, bySpeech[target])
	}
	for _, target := range scope.SpeechSegments {
		if _, ok := bySpeech[target]; !ok {
			continue
		}
		row := r.cache["speechDocument:"+target.DocumentID]
		r.writing("speechDocument", row)
		ent, e := r.row("entity", domain.String(row, "entity_id"))
		if e != nil {
			return nil, nil, e
		}
		r.entities[domain.String(ent, "id")] = true
	}
	return sources, speech, nil
}
func textRevisionScope(p Principal, project string, in domain.TextRevisionRequestV1) domain.TextRevisionScope {
	out := domain.TextRevisionScope{TextRevisionIdentity: domain.TextRevisionIdentity{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.BranchID, ActorID: p.UserID}, Targets: []domain.TextRevisionTarget{}, SpeechSegments: []domain.SpeechRevisionTarget{}}
	for _, v := range in.Changes {
		out.Targets = append(out.Targets, v.Target)
	}
	for _, v := range in.SpeechMarks {
		out.SpeechSegments = append(out.SpeechSegments, v.SpeechRevisionTarget)
	}
	return out
}
func (s *Store) textRevisionRead(ctx context.Context, p Principal, project, branch string, fn func(*textRevisionReads) error) error {
	if !domain.ValidID(project) || !domain.ValidID(branch) {
		return domain.E("invalid_argument", "需要明确项目与分支")
	}
	if !CanEdit(p) {
		return domain.E("forbidden", "当前身份不能编辑文字")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return e
	}
	var status string
	if e = tx.QueryRow(ctx, `SELECT status FROM projects WHERE id=$1 AND workspace_id=$2`, project, p.WorkspaceID).Scan(&status); e != nil {
		return e
	}
	if status == "archived" {
		return domain.E("project_archived", "归档项目不能采纳文字修订")
	}
	if e = fn(newTextRevisionReads(ctx, tx, p, project, branch)); e != nil {
		return e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return e
	}
	var currentRole string
	if e = s.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&currentRole); e != nil || !editRole(currentRole) {
		return domain.E("forbidden", "当前成员编辑权限已变化")
	}
	return tx.Commit(ctx)
}
func (s *Store) PreviewTextRevision(ctx context.Context, p Principal, project string, in domain.TextRevisionRequestV1) (TextRevisionPreview, error) {
	var out TextRevisionPreview
	e := s.textRevisionRead(ctx, p, project, in.BranchID, func(reads *textRevisionReads) error {
		scope := textRevisionScope(p, project, in)
		sources, speech, e := reads.read(scope)
		if e != nil {
			return e
		}
		for _, edit := range in.Changes {
			if edit.Target.Kind == "caption-text" {
				row := reads.cache["caption:"+edit.Target.ResourceID]
				style, err := domain.CaptionStyleFrom(row["style"])
				if err != nil {
					return err
				}
				if style != nil {
					if err = domain.ValidateStyledCaption(edit.After, int64(domain.Number(row, "start_tick")), int64(domain.Number(row, "end_tick"))); err != nil {
						return err
					}
				}
			}
		}
		plan, e := domain.CompileTextRevisionPlanV1(scope, in, sources, speech)
		if e != nil {
			return e
		}
		out = TextRevisionPreview{Plan: plan, CommandScope: reads.commandScope(), ExpectedRevisions: reads.revisions}
		return nil
	})
	return out, e
}
func (x *commandTx) checkTextRevisionCommandScope(reads *textRevisionReads) error {
	if !reflect.DeepEqual(x.c.Scope, reads.commandScope()) {
		return domain.E("scope_mismatch", "文字命令必须精确使用预览的对象范围")
	}
	if !reflect.DeepEqual(x.c.ExpectedRevisions, reads.revisions) {
		return domain.E("revision_conflict", "文字命令版本不再等于全部实际修改资源")
	}
	return nil
}
func (x *commandTx) applyTextRevision() error {
	plan, e := domain.DecodeTextRevisionApplyPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if plan.Scope.TextRevisionIdentity != (domain.TextRevisionIdentity{WorkspaceID: x.p.WorkspaceID, ProjectID: x.c.ProjectID, BranchID: x.c.BranchID, ActorID: x.p.UserID}) {
		return domain.E("scope_mismatch", "修订提案不属于当前命令身份")
	}
	reads := newTextRevisionReads(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID)
	sources, speech, e := reads.read(plan.Scope)
	if e != nil {
		return e
	}
	if e = domain.ValidateTextRevisionApplyV1(plan, plan.Scope, sources, speech); e != nil {
		return e
	}
	if e = x.checkTextRevisionCommandScope(reads); e != nil {
		return e
	}
	return x.writeTextRevision(reads, plan.Changes, plan.SpeechUpdates)
}
func cloneTextRevisionRow(v domain.Row) domain.Row {
	b, _ := json.Marshal(v)
	out := domain.Row{}
	_ = json.Unmarshal(b, &out)
	return out
}
func (x *commandTx) writeTextRevision(reads *textRevisionReads, changes []domain.TextRevisionChange, speech []domain.TextRevisionSpeechUpdate) error {
	// Collect narrow patches first so each containing resource receives one revision.
	docs := map[string]domain.ScriptDocument{}
	designs := map[string]domain.Row{}
	plain := map[string]string{}
	captions := map[string]string{}
	for _, change := range changes {
		t := change.Target
		switch t.Kind {
		case "entity-content":
			plain[t.ResourceID] = change.After
		case "caption-text":
			captions[t.ResourceID] = change.After
		case "script-block":
			doc, ok := docs[t.ResourceID]
			if !ok {
				var e error
				doc, e = decodeScript(reads.cache["scriptDocument:"+t.ResourceID])
				if e != nil {
					return e
				}
			}
			for i := range doc.Blocks {
				if doc.Blocks[i].ID == t.PartID {
					doc.Blocks[i].Text = change.After
					// saveScript assigns monotonic semantic revisions using the existing rules.
				}
			}
			docs[t.ResourceID] = doc
		case "design-layer":
			props, ok := designs[t.ResourceID]
			if !ok {
				props = cloneTextRevisionRow(asRow(reads.cache["entity:"+t.ResourceID]["properties"]))
			}
			for i, v := range props["elements"].([]any) {
				el := asRow(v)
				if domain.String(el, "id") == t.PartID {
					el["text"] = change.After
					props["elements"].([]any)[i] = map[string]any(el)
				}
			}
			designs[t.ResourceID] = props
		default:
			return domain.E("invalid_argument", "未知文字修改类型")
		}
	}
	keys := func(m map[string]string) []string {
		ids := []string{}
		for k := range m {
			ids = append(ids, k)
		}
		sort.Strings(ids)
		return ids
	}
	for _, id := range keys(plain) {
		row := reads.cache["entity:"+id]
		patch := domain.Row{"content": plain[id]}
		if e := x.guardScriptEntity(row, patch); e != nil {
			return e
		}
		if e := x.update("entity", row, patch); e != nil {
			return e
		}
	}
	for _, id := range keys(captions) {
		if e := x.update("caption", reads.cache["caption:"+id], domain.Row{"text": captions[id]}); e != nil {
			return e
		}
	}
	docIDs := []string{}
	for id := range docs {
		docIDs = append(docIDs, id)
	}
	sort.Strings(docIDs)
	for _, id := range docIDs {
		doc := docs[id]
		originalCommand := x.c
		x.c.Payload, _ = json.Marshal(domain.Row{"id": id, "blocks": doc.Blocks, "scenes": doc.Scenes})
		err := x.saveScript()
		x.c = originalCommand
		if err != nil {
			return err
		}
	}
	designIDs := []string{}
	for id := range designs {
		designIDs = append(designIDs, id)
	}
	sort.Strings(designIDs)
	for _, id := range designIDs {
		row := reads.cache["entity:"+id]
		props := designs[id]
		if e := domain.ValidateEntityProperties(domain.String(row, "type"), props); e != nil {
			return e
		}
		if e := x.propertyRefs(id, props); e != nil {
			return e
		}
		if e := x.update("entity", row, domain.Row{"properties": props}); e != nil {
			return e
		}
	}
	speechDocs := map[string]domain.SpeechDocument{}
	for _, mark := range speech {
		if mark.BeforeNeedsReview == mark.AfterNeedsReview {
			continue
		}
		doc, ok := speechDocs[mark.Target.DocumentID]
		if !ok {
			var e error
			doc, e = decodeSpeech(reads.cache["speechDocument:"+mark.Target.DocumentID])
			if e != nil {
				return e
			}
		}
		for i := range doc.Segments {
			if doc.Segments[i].ID == mark.Target.SegmentID {
				doc.Segments[i].SelectionNeedsReview = mark.AfterNeedsReview
			}
		}
		speechDocs[mark.Target.DocumentID] = doc
	}
	speechIDs := []string{}
	for id := range speechDocs {
		speechIDs = append(speechIDs, id)
	}
	sort.Strings(speechIDs)
	for _, id := range speechIDs {
		if e := x.saveSpeechRow(reads.cache["speechDocument:"+id], speechDocs[id]); e != nil {
			return e
		}
	}
	return nil
}
func originalTextRevision(ctx context.Context, q querier, p Principal, project, branch, id string, lock bool) (domain.TextRevisionPlanV1, error) {
	var plan domain.TextRevisionPlanV1
	var raw []byte
	var actor, kind string
	var undone *string
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	e := q.QueryRow(ctx, `SELECT actor_id::text,type,payload,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`+suffix, id, p.WorkspaceID, project, branch).Scan(&actor, &kind, &raw, &undone)
	if errors.Is(e, pgx.ErrNoRows) {
		return plan, domain.E("not_found", "未找到当前范围中的原文字采纳命令")
	}
	if e != nil {
		return plan, e
	}
	if actor != p.UserID {
		return plan, domain.E("forbidden", "只能撤销本人采纳的文字修订")
	}
	if kind != "content.revision.apply" || undone != nil {
		return plan, domain.E("not_undoable", "原命令不是可撤销的文字采纳或已经撤销")
	}
	var payload struct {
		Plan domain.TextRevisionPlanV1 `json:"plan"`
	}
	if e = strictValue(json.RawMessage(raw), &payload); e != nil {
		return plan, e
	}
	return payload.Plan, nil
}
func (s *Store) PreviewTextRevisionUndo(ctx context.Context, p Principal, project, branch, id string) (TextRevisionUndoPreview, error) {
	var out TextRevisionUndoPreview
	e := s.textRevisionRead(ctx, p, project, branch, func(reads *textRevisionReads) error {
		original, e := originalTextRevision(ctx, reads.q, p, project, branch, id, false)
		if e != nil {
			return e
		}
		if e = textRevisionUndoHistory(ctx, reads.q, p, project, branch, id, original); e != nil {
			return e
		}
		sources, speech, e := reads.read(original.Scope)
		if e != nil {
			return e
		}
		plan, e := domain.PlanTextRevisionUndoV1(original, original.Scope, sources, speech)
		if e != nil {
			return e
		}
		out = TextRevisionUndoPreview{CommandID: id, Plan: plan, CommandScope: reads.commandScope(), ExpectedRevisions: reads.revisions}
		return nil
	})
	return out, e
}
func (x *commandTx) undoTextRevision() error {
	raw, e := domain.DecodeTextRevisionUndoPayload(x.c.Payload)
	if e != nil {
		return e
	}
	id := raw.CommandID
	original, e := originalTextRevision(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, id, true)
	if e != nil {
		return e
	}
	reads := newTextRevisionReads(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID)
	if e = textRevisionUndoHistory(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, id, original); e != nil {
		return e
	}
	sources, speech, e := reads.read(original.Scope)
	if e != nil {
		return e
	}
	plan, e := domain.PlanTextRevisionUndoV1(original, original.Scope, sources, speech)
	if e != nil {
		return e
	}
	if plan.Digest != raw.ExpectedUndoDigest {
		return domain.E("undo_conflict", "撤销预览已变化，整组未撤销")
	}
	if e = x.checkTextRevisionCommandScope(reads); e != nil {
		return e
	}
	if e = x.writeTextRevision(reads, plan.Changes, plan.SpeechRestores); e != nil {
		return e
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1`, id, x.c.CommandID)
	return e
}
