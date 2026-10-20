package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

// Only an in-process adapter can provide verified media rows and this verifier.
// Neither capability nor storage path is accepted in a public JSON request.
type ReferenceVideoAdoptionMediaV1 struct {
	Assets map[string]domain.Row
	Verify func(context.Context, pgx.Tx, domain.ReferenceVideoReviewDocumentV1) error
}

func referenceAdoptionHash(v any) string { return Hash(string(marshalJSON(v))) }
func referenceAdoptionPlanHash(v domain.ReferenceVideoAdoptionPlanV1) string {
	v.Digest = ""
	return referenceAdoptionHash(v)
}
func referenceAdoptionSemantic(changes []domain.Change) []domain.Change {
	out := normalizedFilmChanges(changes)
	for i := range out {
		if out[i].ResourceType == "asset" {
			delete(out[i].Before, "storage_key")
			delete(out[i].After, "storage_key")
			fields := []string{}
			for _, f := range out[i].Fields {
				if f != "storage_key" {
					fields = append(fields, f)
				}
			}
			out[i].Fields = fields
		}
	}
	return out
}
func referenceAdoptionResult(r domain.Result) domain.Result {
	r.Changes = referenceAdoptionSemantic(r.Changes)
	r.Replayed = false
	return r
}
func referenceAdoptionCommand(p Principal, project string, r domain.ReferenceVideoAdoptionRequestV1) domain.Command {
	typ := domain.ReferenceVideoAdoptCommand
	if r.Kind == "undo" {
		typ = domain.ReferenceVideoUndoCommand
	}
	return domain.Command{SchemaVersion: 1, CommandID: r.CommandID, Type: typ, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, CorrelationID: r.CommandID, Payload: marshalJSON(r)}
}
func compileReferenceAdoption(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, id string, r domain.ReferenceVideoAdoptionRequestV1, media ReferenceVideoAdoptionMediaV1) (out domain.ReferenceVideoAdoptionPlanV1, returned error) {
	if e := r.Validate(); e != nil {
		return out, e
	}
	if e := ReferenceVideoReviewAuthorityTx(ctx, tx, p, domain.String(project, "id"), r.BranchID, id, true); e != nil {
		return out, e
	}
	doc, e := ReferenceVideoReviewTx(ctx, tx, id)
	if e != nil {
		return out, e
	}
	if doc.Revision != r.ExpectedReviewRevision || doc.Digest != r.ExpectedReviewDigest {
		return out, domain.ReferenceVideoConflict("原分析版本已变化，采用预览已失效")
	}
	if e = ValidateReferenceVideoSourceTx(ctx, tx, p, doc.Source, true); e != nil {
		return out, e
	}
	if media.Verify == nil {
		return out, domain.E("dependency_unavailable", "原帧核验暂不可用")
	}
	if e = media.Verify(ctx, tx, doc); e != nil {
		return out, e
	}
	out = domain.ReferenceVideoAdoptionPlanV1{SchemaVersion: 1, Kind: "reference-video-adoption-plan", AnalysisID: id, Request: r, Source: doc.Source, Items: []domain.ReferenceVideoAdoptionItemV1{}, Changes: []domain.Change{}, VolatileFields: []string{"created_at", "updated_at"}, PrivateFields: []string{"asset.storage_key"}}
	if r.Kind == "adopt" {
		indices := map[string]int{}
		for i, s := range doc.Segments {
			indices[s.ID] = i
		}
		last := -1
		for _, pick := range r.Shots {
			i, ok := indices[pick.SegmentID]
			if !ok || i <= last {
				return out, domain.ReferenceVideoConflict("采用列表必须按当前原片顺序且不能重复")
			}
			last = i
			s := doc.Segments[i]
			if s.Observation == nil || s.Draft == nil {
				return out, domain.ReferenceVideoConflict("选中段尚未分别保存人工观察与自己的镜头稿")
			}
			row, ok := media.Assets[s.ID]
			if !ok || domain.String(row, "sha256") != s.Evidence.PNGSHA256 || int64(domain.Number(row, "size")) != s.Evidence.PNGBytes || domain.String(row, "mime_type") != "image/png" || domain.Number(row, "width") <= 0 || domain.Number(row, "height") <= 0 {
				return out, referenceReviewCorrupt()
			}
			out.Items = append(out.Items, domain.ReferenceVideoAdoptionItemV1{Segment: s, EntityID: domain.ReferenceVideoReviewID(r.CommandID, "shot:"+s.ID), TakeID: domain.ReferenceVideoReviewID(r.CommandID, "take:"+s.ID), AssetID: domain.ReferenceVideoReviewID(r.CommandID, "asset:"+s.ID)})
		}
	} else {
		original, e := readReferenceAdoptionReceipt(ctx, tx, referenceReviewScope(p, domain.String(project, "id"), r.BranchID), id, r.OriginalCommandID)
		if e != nil {
			return out, e
		}
		if original.State != "accepted" || original.Plan == nil || original.Request == nil || original.Request.Request.Kind != "adopt" {
			return out, domain.ReferenceVideoConflict("只能撤回自己在此分析的一次原镜头采用")
		}
		out.Items = original.Plan.Items
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT reference_adoption_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT reference_adoption_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT reference_adoption_preview")
	}()
	c := referenceAdoptionCommand(p, domain.String(project, "id"), r)
	bridge := &referenceVideoAdoptionBridge{analysis: id, plan: out, media: media}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("reference-video-shot-adopt"), referenceVideoAdoption: bridge}
	if e = x.applyReferenceVideoAdoption(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	out.Changes = referenceAdoptionSemantic(x.changes)
	out.CommandScope = normalizedFilmScope(x.c.Scope)
	out.ExpectedRevisions = x.c.ExpectedRevisions
	out.RequiredEditLeases, e = x.requiredEditLeases()
	if e != nil {
		return out, e
	}
	out.Digest = referenceAdoptionPlanHash(out)
	return out, nil
}
func (x *commandTx) applyReferenceVideoAdoption() error {
	b := x.referenceVideoAdoption
	r := b.plan.Request
	if r.Kind == "undo" {
		return x.undoReferenceVideoAdoption()
	}
	firstNumber, e := referenceAdoptionFirstShotNumber(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, len(b.plan.Items))
	if e != nil {
		return e
	}
	outer := x.c
	defer func() { outer.Scope = x.c.Scope; outer.ExpectedRevisions = x.c.ExpectedRevisions; x.c = outer }()
	for i, item := range b.plan.Items {
		s := item.Segment
		d := s.Draft
		if d == nil {
			return referenceReviewCorrupt()
		}
		x.c.Type = "entity.create"
		x.c.Payload = marshalJSON(domain.Row{"id": item.EntityID, "type": "shot", "title": d.Title, "content": d.Content, "properties": domain.Row{"schemaVersion": 1, "durationSeconds": d.DurationSeconds, "shotNumber": firstNumber + int64(i)}, "x": r.Shots[i].X, "y": r.Shots[i].Y})
		if e := x.apply(); e != nil {
			return e
		}
		asset := domain.Row{}
		for k, v := range b.media.Assets[s.ID] {
			asset[k] = v
		}
		asset["id"] = item.AssetID
		asset["metadata"] = domain.Row{"format": "png", "purpose": "reference-video-frame", "source": s.Evidence, "analysisId": b.analysis, "reviewRevision": r.ExpectedReviewRevision, "reviewDigest": r.ExpectedReviewDigest, "segmentId": s.ID, "sourceStartPTS": s.StartPTS, "sourceEndPTS": s.EndPTS}
		take := domain.Row{"id": item.TakeID, "entity_id": item.EntityID, "asset_id": item.AssetID, "label": "参考视频原帧", "status": "candidate", "selected": false, "provenance": domain.Row{"kind": "reference-video-frame", "analysisId": b.analysis, "reviewRevision": r.ExpectedReviewRevision, "segmentId": s.ID, "source": s.Evidence, "generated": false}}
		x.c.Type = "asset.import"
		x.c.Payload = marshalJSON(domain.Row{"asset": asset, "take": take})
		if e := x.apply(); e != nil {
			return e
		}
		// Migration 038 creates this unknown use record in the asset INSERT
		// transaction. Give this new companion a deterministic identity and
		// record it in the exact group; it is not an author use permission.
		var raw []byte
		useID := domain.ReferenceVideoReviewID(r.CommandID, "asset-use:"+s.ID)
		if e := x.tx.QueryRow(x.ctx, `UPDATE asset_use_records SET id=$2 WHERE asset_id=$1 AND revision=1 AND registered_by IS NULL AND registered_at IS NULL RETURNING to_jsonb(asset_use_records)`, item.AssetID, useID).Scan(&raw); e != nil {
			return e
		}
		var use domain.Row
		if json.Unmarshal(raw, &use) != nil {
			return referenceReviewCorrupt()
		}
		fields := []string{}
		for key := range use {
			fields = append(fields, key)
		}
		sort.Strings(fields)
		x.c.ExpectedRevisions[useID] = 0
		if e := x.record("assetUseRecord", nil, use, fields); e != nil {
			return e
		}
	}
	for _, ch := range x.changes {
		switch ch.ResourceType {
		case "entity":
			if !containsFilmID(x.c.Scope.EntityIDs, ch.ResourceID) {
				x.c.Scope.EntityIDs = append(x.c.Scope.EntityIDs, ch.ResourceID)
			}
		case "asset":
			x.c.Scope.AssetIDs = append(x.c.Scope.AssetIDs, ch.ResourceID)
		case "boardItem":
			x.c.Scope.BoardItemIDs = append(x.c.Scope.BoardItemIDs, ch.ResourceID)
		}
	}
	return nil
}
func (x *commandTx) undoReferenceVideoAdoption() error {
	b := x.referenceVideoAdoption
	r := b.plan.Request
	receipt, e := readReferenceAdoptionReceipt(x.ctx, x.tx, referenceReviewScope(x.p, x.c.ProjectID, x.c.BranchID), b.analysis, r.OriginalCommandID)
	if e != nil {
		return e
	}
	var changes []byte
	var undone *string
	if e = x.tx.QueryRow(x.ctx, `SELECT changes,undone_by::text FROM commands WHERE id=$1 AND type=$2 FOR UPDATE`, r.OriginalCommandID, domain.ReferenceVideoAdoptCommand).Scan(&changes, &undone); e != nil {
		return e
	}
	var group []domain.Change
	if undone != nil || receipt.State != "accepted" || receipt.Plan == nil || json.Unmarshal(changes, &group) != nil || len(group) != len(receipt.Plan.Items)*6 || !sameTextRevisionJSON(marshalJSON(referenceAdoptionSemantic(group)), marshalJSON(receipt.Plan.Changes)) {
		return domain.ReferenceVideoConflict("原完整采用已撤回或不能核对")
	}
	ids := map[string]bool{}
	allowed := map[string]bool{"entity": true, "boardItem": true, "asset": true, "assetMetadata": true, "assetUseRecord": true, "take": true}
	for _, ch := range group {
		if !allowed[ch.ResourceType] || ch.Before != nil || ch.After == nil {
			return referenceReviewCorrupt()
		}
		ids[ch.ResourceID] = true
		current, e := x.load(ch.ResourceType, ch.ResourceID, false)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(filmSemanticRow(current), filmSemanticRow(ch.After)) {
			return domain.ReferenceVideoConflict("新镜头、原帧或画布位置已有后续修改，不能覆盖撤回")
		}
	}
	// Check actual live resources, including JSON links, before any delete. Audit
	// revisions and original receipts remain immutable history and are not edits.
	keys := []string{}
	for kind := range tableNames {
		if kind != "project" {
			keys = append(keys, kind)
		}
	}
	sort.Strings(keys)
	for _, kind := range keys {
		table := tableNames[kind]
		rs, e := rows(x.ctx, x.tx, `SELECT to_jsonb(r) FROM `+pgx.Identifier{table}.Sanitize()+` r WHERE project_id=$1`, x.c.ProjectID)
		if e != nil {
			return e
		}
		for _, row := range rs {
			if ids[domain.String(row, "id")] {
				continue
			}
			if referenceAdoptionContainsID(row, ids) {
				return &domain.Error{Code: "reference_video_conflict", Message: "新镜头或原帧已有后续引用，请保留原采用", Details: domain.Row{"resourceType": kind, "resourceId": domain.String(row, "id")}}
			}
		}
	}
	x.undo = true
	for i := len(group) - 1; i >= 0; i-- {
		ch := group[i]
		current, e := x.load(ch.ResourceType, ch.ResourceID, false)
		if e != nil {
			return e
		}
		if e = x.remove(ch.ResourceType, current); e != nil {
			return e
		}
		switch ch.ResourceType {
		case "entity":
			x.c.Scope.EntityIDs = append(x.c.Scope.EntityIDs, ch.ResourceID)
		case "asset":
			x.c.Scope.AssetIDs = append(x.c.Scope.AssetIDs, ch.ResourceID)
		case "boardItem":
			x.c.Scope.BoardItemIDs = append(x.c.Scope.BoardItemIDs, ch.ResourceID)
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1`, r.OriginalCommandID, r.CommandID)
	return e
}
func referenceAdoptionContainsID(v any, ids map[string]bool) bool {
	switch n := v.(type) {
	case string:
		return ids[n]
	case domain.Row:
		for _, x := range n {
			if referenceAdoptionContainsID(x, ids) {
				return true
			}
		}
	case map[string]any:
		for _, x := range n {
			if referenceAdoptionContainsID(x, ids) {
				return true
			}
		}
	case []any:
		for _, x := range n {
			if referenceAdoptionContainsID(x, ids) {
				return true
			}
		}
	}
	return false
}
func (s *Store) PreviewReferenceVideoAdoption(ctx context.Context, p Principal, project, id string, r domain.ReferenceVideoAdoptionRequestV1, media ReferenceVideoAdoptionMediaV1) (domain.ReferenceVideoAdoptionPlanV1, error) {
	var out domain.ReferenceVideoAdoptionPlanV1
	if !CanEdit(p) {
		return out, domain.E("forbidden", "需要编辑权限")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = LockReferenceVideoReviewTx(ctx, tx, id); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, r.BranchID)
	if e != nil {
		return out, e
	}
	return compileReferenceAdoption(ctx, tx, p, row, id, r, media)
}
func (s *Store) ApplyReferenceVideoAdoption(ctx context.Context, p Principal, project, id string, v domain.ReferenceVideoAdoptionSubmitV1, media ReferenceVideoAdoptionMediaV1) (ReferenceVideoAdoptionReceiptV1, error) {
	var out ReferenceVideoAdoptionReceiptV1
	if e := v.Validate(); e != nil {
		return out, e
	}
	// This preliminary receipt read is recovery only. The original command lock
	// repeats it inside the transaction before any new mutation.
	out, e := s.ReferenceVideoAdoptionReceipt(ctx, p, project, v.Request.BranchID, id, v.Request.CommandID)
	if e != nil {
		return out, e
	}
	canonical := referenceAdoptionCanonical(referenceReviewScope(p, project, v.Request.BranchID), id, v)
	if out.State != "not_found" {
		if out.CanonicalRequest != canonical {
			return out, domain.E("idempotency_conflict", "同一命令不能更换原采用内容")
		}
		return out, nil
	}
	c := referenceAdoptionCommand(p, project, v.Request)
	semanticSubmit := v
	semanticSubmit.EditLeases = nil
	c.Payload = marshalJSON(semanticSubmit)
	c.EditLeases = v.EditLeases
	bridge := &referenceVideoAdoptionBridge{analysis: id, submit: v, media: media}
	_, e = s.execute(ctx, p, c, bridge)
	if e != nil && !permanentReferenceAdoptionError(e) {
		return out, e
	}
	out, readErr := s.ReferenceVideoAdoptionReceipt(ctx, p, project, v.Request.BranchID, id, v.Request.CommandID)
	if readErr != nil {
		return out, readErr
	}
	if out.State != "not_found" && out.CanonicalRequest != canonical {
		return out, domain.E("idempotency_conflict", "同一命令已保存不同完整采用请求")
	}
	if out.State == "not_found" && e != nil {
		return out, e
	}
	return out, nil
}
func permanentReferenceAdoptionError(e error) bool {
	var de *domain.Error
	return errors.As(e, &de) && (de.Code == "reference_video_conflict" || de.Code == "reference_video_source_changed" || de.Code == "reference_video_plan_changed")
}
func rejectReservedReferenceVideoCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var exists bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reference_video_adoptions WHERE command_id=$1) OR EXISTS(SELECT 1 FROM reference_video_sounds WHERE command_id=$1)`, id).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("idempotency_conflict", "此命令身份属于参考视频原采用回执")
	}
	return nil
}
