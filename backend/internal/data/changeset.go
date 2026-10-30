package data

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"

	"orafo/internal/domain"
)

func hasChangeSetPayload(raw json.RawMessage) bool {
	var body map[string]json.RawMessage
	return json.Unmarshal(raw, &body) == nil && body["changeSet"] != nil
}
func changeSetConflict(message string) error { return domain.E("revision_conflict", message) }
func changeSetProjection(kind, selector string, row domain.Row) (domain.Row, error) {
	out := filmSemanticRow(row)
	switch selector {
	case "resource":
		return out, nil
	case "clip.placement_and_audio":
		if kind != "clip" {
			break
		}
		delete(out, "take_id")
		delete(out, "source_in_tick")
		delete(out, "playback_rate")
		delete(out, "revision")
		return out, nil
	case "caption.content_timing_and_source":
		if kind != "caption" {
			break
		}
		delete(out, "revision")
		anchor := domain.DecodeRow(out["source_anchor"])
		if anchor != nil {
			copy := domain.Row{}
			for k, v := range anchor {
				if k != "needsReview" {
					copy[k] = v
				}
			}
			out["source_anchor"] = copy
		}
		return out, nil
	}
	return nil, domain.E("invalid_argument", "此局部变更选择器尚未适配")
}
func changeSetRef(kind, id, selector string, row domain.Row) domain.ChangeSetRefV1 {
	value, _ := changeSetProjection(kind, selector, row)
	return domain.ChangeSetRefV1{ResourceType: kind, ResourceID: id, Revision: int64(domain.Number(row, "revision")), Selector: selector, Digest: domain.ChangeSetDigest(value)}
}
func changeSetTakeFields(row domain.Row) domain.Row {
	return domain.Row{"takeId": row["take_id"], "sourceInTick": row["source_in_tick"], "playbackRate": row["playback_rate"]}
}
func changeSetMedia(take, asset domain.Row) domain.ChangeSetMediaV1 {
	return domain.ChangeSetMediaV1{TakeID: domain.String(take, "id"), AssetID: domain.String(asset, "id"), SourceRunID: domain.String(domain.DecodeRow(take["provenance"]), "runId"), SHA256: domain.String(asset, "sha256"), MIMEType: domain.String(asset, "mime_type")}
}

// Preview locks the original project for a consistent read, simulates only the
// original primitive under a rollback-only savepoint, and persists no proposal.
// On application the entire proposal is retained by the original command log.
func (s *Store) PreviewChangeSet(ctx context.Context, p Principal, projectID string, r domain.ChangeSetRequestV1) (domain.ChangeSetPlanV1, error) {
	var out domain.ChangeSetPlanV1
	if e := r.Validate(); e != nil {
		return out, e
	}
	if !editRole(p.Role) || p.TokenScope == "read" {
		return out, domain.E("forbidden", "当前身份不能准备工程修改")
	}
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT to_jsonb(p) FROM projects p WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, projectID, p.WorkspaceID).Scan(&raw); e != nil {
		return out, e
	}
	var project domain.Row
	if e = json.Unmarshal(raw, &project); e != nil {
		return out, e
	}
	if e = CheckProjectTx(ctx, tx, p, projectID); e != nil {
		return out, e
	}
	var currentRole string
	if e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&currentRole); e != nil {
		return out, e
	}
	if !editRole(currentRole) || domain.String(project, "status") == "archived" {
		return out, domain.E("forbidden", "当前工程或成员权限不允许准备修改")
	}
	x := &commandTx{ctx: ctx, tx: tx, p: p, project: project, c: domain.Command{CommandID: domain.ID(), Type: "clip.replaceTake", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}}, changes: []domain.Change{}, revisions: map[string]int64{}}
	out, e = x.compileChangeSet(r)
	if e != nil {
		return out, e
	}
	if e = CheckProjectTx(ctx, tx, p, projectID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (x *commandTx) compileChangeSet(r domain.ChangeSetRequestV1) (domain.ChangeSetPlanV1, error) {
	var out domain.ChangeSetPlanV1
	if e := r.Validate(); e != nil {
		return out, e
	}
	if r.BranchID != x.c.BranchID {
		return out, domain.E("scope_mismatch", "局部变更必须留在原分支")
	}
	usage, e := x.load("clip", r.UsageID, false)
	if e != nil {
		return out, e
	}
	rate := domain.DecodeRow(usage["playback_rate"])
	if domain.String(usage, "kind") != "media" || domain.Number(rate, "numerator") != 1 || domain.Number(rate, "denominator") != 1 || usage["visual"] != nil || usage["picture_motion"] != nil || usage["audio_fades"] != nil {
		return out, domain.E("unsupported_operation", "首批局部变更仅适配同速普通媒体片段；带变换、运动或淡变的原片段请沿原编辑入口处理")
	}
	timeline := domain.String(usage, "timeline_id")
	entityID := domain.String(usage, "entity_id")
	oldID := domain.String(usage, "take_id")
	if oldID == r.NewTakeID {
		return out, domain.E("no_change", "新旧候选相同")
	}
	var graphics bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM clips WHERE project_id=$1 AND branch_id=$2 AND kind='graphic')`, x.c.ProjectID, x.c.BranchID).Scan(&graphics); e != nil {
		return out, e
	}
	if graphics {
		return out, domain.E("unsupported_operation", "当前分支包含动态包装；包装锚的保护适配完成前不能应用此局部变更")
	}
	// The original invalidator follows a usage across its whole branch. Do not
	// claim a timeline-local protection set covers a historical/foreign-timeline
	// caption which that primitive would also mark stale.
	var crossTimelineCaption bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM captions WHERE project_id=$1 AND branch_id=$2 AND source_anchor->>'usageId'=$3 AND timeline_id<>$4)`, x.c.ProjectID, x.c.BranchID, r.UsageID, timeline).Scan(&crossTimelineCaption); e != nil {
		return out, e
	}
	if crossTimelineCaption {
		return out, domain.E("unsupported_operation", "此片段还被其他时间线的转录字幕引用；跨时间线保护适配完成前不能应用局部变更")
	}
	objects := map[string]domain.Row{}
	add := func(kind string, row domain.Row) { objects[kind+":"+domain.String(row, "id")] = row }
	for _, ref := range [][2]string{{"timeline", timeline}, {"entity", entityID}, {"take", oldID}, {"take", r.NewTakeID}} {
		row, err := x.load(ref[0], ref[1], false)
		if err != nil {
			return out, err
		}
		add(ref[0], row)
	}
	oldTake, newTake := objects["take:"+oldID], objects["take:"+r.NewTakeID]
	if domain.String(newTake, "entity_id") != entityID || domain.String(newTake, "status") == "rejected" {
		return out, domain.E("scope_mismatch", "候选必须属于当前节点且未被拒绝")
	}
	for _, take := range []domain.Row{oldTake, newTake} {
		row, err := x.load("asset", domain.String(take, "asset_id"), false)
		if err != nil {
			return out, err
		}
		add("asset", row)
		mime := domain.String(row, "mime_type")
		if !strings.HasPrefix(mime, "image/") && !strings.HasPrefix(mime, "video/") {
			return out, domain.E("unsupported_operation", "此首适配器只替换已有图片或视频原件")
		}
	}
	members := []string{}
	for _, item := range [][2]string{{"clip", "clips"}, {"track", "tracks"}, {"caption", "captions"}} {
		list, err := rows(x.ctx, x.tx, "SELECT to_jsonb(v) FROM "+item[1]+" v WHERE project_id=$1 AND branch_id=$2 AND timeline_id=$3 ORDER BY id", x.c.ProjectID, x.c.BranchID, timeline)
		if err != nil {
			return out, err
		}
		for _, row := range list {
			add(item[0], row)
			members = append(members, item[0]+":"+domain.String(row, "id"))
		}
	}
	if len(objects) > 256 {
		return out, domain.E("unsupported_operation", "首批局部变更仅适配256个以内固定依赖；未截断保护范围")
	}
	sort.Strings(members)
	start, duration := int64(domain.Number(usage, "source_in_tick")), int64(domain.Number(usage, "duration_tick"))
	if start < 0 || duration < 1 || start > 9007199254740991-duration {
		return out, domain.E("invalid_argument", "原片段源范围无法精确核对")
	}
	mapping := domain.FilmSourceMapV1{OldStartTick: 0, OldEndTick: start + duration, NewStartTick: 0, NewEndTick: start + duration, Evidence: r.Evidence}
	keys := make([]string, 0, len(objects))
	for key := range objects {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out = domain.ChangeSetPlanV1{SchemaVersion: 1, Kind: "change-set-proposal", Scope: domain.ChangeSetScopeV1{WorkspaceID: x.p.WorkspaceID, ActorID: x.p.UserID, ProjectID: x.c.ProjectID, BranchID: x.c.BranchID}, Request: r, TimelineID: timeline, EntityID: entityID, ReadSet: []domain.ChangeSetRefV1{}, WriteSet: []domain.ChangeSetEditV1{}, ProtectSet: []domain.ChangeSetRefV1{}, Membership: members, Impacts: []domain.ChangeSetImpactV1{}, ExpectedRevisions: map[string]int64{}, OldMedia: changeSetMedia(oldTake, objects["asset:"+domain.String(oldTake, "asset_id")]), NewMedia: changeSetMedia(newTake, objects["asset:"+domain.String(newTake, "asset_id")]), SourceMap: mapping}
	for _, key := range keys {
		row := objects[key]
		kind, _, _ := strings.Cut(key, ":")
		id := domain.String(row, "id")
		out.ReadSet = append(out.ReadSet, changeSetRef(kind, id, "resource", row))
		if rev := int64(domain.Number(row, "revision")); rev > 0 {
			out.ExpectedRevisions[id] = rev
		}
		selector := "resource"
		if kind == "clip" && id == r.UsageID {
			selector = "clip.placement_and_audio"
		}
		if kind == "caption" {
			selector = "caption.content_timing_and_source"
		}
		out.ProtectSet = append(out.ProtectSet, changeSetRef(kind, id, selector, row))
		if kind == "clip" {
			state, reason := "reusable", "保护这处独立使用的原候选、位置、声音参数与时长"
			if id == r.UsageID {
				state, reason = "must_review", "这处画面与候选内含声音需要实际复核；不声称像素或听感已通过"
			}
			out.Impacts = append(out.Impacts, domain.ChangeSetImpactV1{ResourceType: kind, ResourceID: id, State: state, Reason: reason, Path: []string{"usage:" + r.UsageID, key}})
		}
		if kind == "caption" && domain.String(domain.DecodeRow(row["source_anchor"]), "usageId") == r.UsageID {
			out.Impacts = append(out.Impacts, domain.ChangeSetImpactV1{ResourceType: kind, ResourceID: id, State: "must_review", Reason: "原转录字幕将沿原失效机制标待复核，正文与时码保持", Path: []string{"usage:" + r.UsageID, key}})
		}
	}
	if _, e = x.tx.Exec(x.ctx, "SAVEPOINT change_set_compile"); e != nil {
		return out, e
	}
	sim := &commandTx{ctx: x.ctx, tx: x.tx, p: x.p, project: x.project, c: x.c, changes: []domain.Change{}, revisions: map[string]int64{}}
	sim.c.Scope = domain.Scope{EntityIDs: []string{entityID}, UsageIDs: []string{r.UsageID}}
	sim.c.ExpectedRevisions = out.ExpectedRevisions
	sim.c.Payload = marshalJSON(domain.Row{"usageId": r.UsageID, "oldTakeId": oldID, "newTakeId": r.NewTakeID, "sourceMap": mapping})
	e = sim.replaceTake()
	_, rollbackErr := x.tx.Exec(x.ctx, "ROLLBACK TO SAVEPOINT change_set_compile")
	_, releaseErr := x.tx.Exec(x.ctx, "RELEASE SAVEPOINT change_set_compile")
	if e != nil {
		return out, e
	}
	if rollbackErr != nil {
		return out, rollbackErr
	}
	if releaseErr != nil {
		return out, releaseErr
	}
	for _, change := range sim.changes {
		if change.ResourceType == "clip" && change.ResourceID == r.UsageID {
			out.WriteSet = append(out.WriteSet, domain.ChangeSetEditV1{ResourceType: "clip", ResourceID: r.UsageID, Selector: "clip.take_and_source", Before: changeSetTakeFields(change.Before), After: changeSetTakeFields(change.After)})
		}
	}
	if len(out.WriteSet) != 1 {
		return out, domain.E("invalid_argument", "局部变更没有形成唯一的原片段修改")
	}
	out.Digest = domain.ChangeSetDigest(out)
	return out, nil
}

func decodeChangeSetPayload(raw json.RawMessage) (domain.Row, domain.ChangeSetPlanV1, error) {
	var plan domain.ChangeSetPlanV1
	var body domain.Row
	var wire struct {
		UsageID   string                 `json:"usageId"`
		OldTakeID string                 `json:"oldTakeId"`
		NewTakeID string                 `json:"newTakeId"`
		SourceMap domain.FilmSourceMapV1 `json:"sourceMap"`
		ChangeSet domain.ChangeSetPlanV1 `json:"changeSet"`
	}
	if e := domain.StrictFilmJSON(raw, &wire, []string{"usageId", "oldTakeId", "newTakeId", "sourceMap", "changeSet"}); e != nil {
		return body, plan, e
	}
	if e := json.Unmarshal(raw, &body); e != nil {
		return body, plan, e
	}
	for key := range body {
		if key != "usageId" && key != "oldTakeId" && key != "newTakeId" && key != "sourceMap" && key != "changeSet" {
			return body, plan, domain.E("invalid_argument", "局部变更包含未适配的写入字段")
		}
	}
	if e := domain.StrictFilmJSON(marshalJSON(body["changeSet"]), &plan, []string{"schemaVersion", "kind", "scope", "request", "timelineId", "entityId", "readSet", "writeSet", "protectSet", "membership", "impacts", "oldMedia", "newMedia", "sourceMap", "expectedRevisions", "digest"}); e != nil {
		return body, plan, e
	}
	if plan.SchemaVersion != 1 || plan.Kind != "change-set-proposal" || !plan.ValidDigest() {
		return body, plan, domain.E("invalid_argument", "局部变更提案摘要无法核对")
	}
	return body, plan, plan.Request.Validate()
}
func (x *commandTx) applyChangeSet() error {
	body, plan, e := decodeChangeSetPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if plan.Scope != (domain.ChangeSetScopeV1{WorkspaceID: x.p.WorkspaceID, ActorID: x.p.UserID, ProjectID: x.c.ProjectID, BranchID: x.c.BranchID}) || len(plan.ReadSet) < 1 || len(plan.ReadSet) > 256 {
		return domain.E("scope_mismatch", "变更提案不属于当前作者及原工程分支")
	}
	// Hold every original dependency lock through the real commit, in stable
	// type/ID order; the rollback-only compiler must not release those locks.
	previous := ""
	for _, ref := range plan.ReadSet {
		key := ref.ResourceType + ":" + ref.ResourceID
		if key <= previous || ref.Selector != "resource" {
			return domain.E("invalid_argument", "读取集必须为完整、排序且不重复的固定资源")
		}
		previous = key
		switch ref.ResourceType {
		case "entity", "take", "asset", "timeline", "clip", "track", "caption":
		default:
			return domain.E("invalid_argument", "读取资源类型尚未适配")
		}
		row, err := x.load(ref.ResourceType, ref.ResourceID, false)
		if err != nil {
			return err
		}
		if domain.ChangeSetDigest(filmSemanticRow(row)) != ref.Digest {
			return changeSetConflict("原读取或保护对象已换版，请保留提案重新核对")
		}
	}
	fresh, e := x.compileChangeSet(plan.Request)
	if e != nil {
		return e
	}
	if !sameTextRevisionJSON(marshalJSON(plan), marshalJSON(fresh)) {
		return changeSetConflict("读取、允许写入或保护范围已变化，请保留两边版本并明确重新预览")
	}
	if x.c.Scope.EntityIDs == nil || !reflect.DeepEqual(x.c.Scope, domain.Scope{EntityIDs: []string{plan.EntityID}, UsageIDs: []string{plan.Request.UsageID}}) || !reflect.DeepEqual(x.c.ExpectedRevisions, plan.ExpectedRevisions) {
		return domain.E("invalid_argument", "提交须保留完整局部变更范围与预期修订")
	}
	expected := domain.Row{"usageId": plan.Request.UsageID, "oldTakeId": plan.OldMedia.TakeID, "newTakeId": plan.NewMedia.TakeID, "sourceMap": plan.SourceMap}
	delete(body, "changeSet")
	if !sameTextRevisionJSON(marshalJSON(body), marshalJSON(expected)) {
		return domain.E("invalid_argument", "实际替换请求越过已预览的允许写集")
	}
	original := x.c.Payload
	x.c.Payload = marshalJSON(expected)
	defer func() { x.c.Payload = original }()
	return x.replaceTake()
}

// Called after the original invalidation guards and before lease/commit. This
// checks actual rows, rather than trusting the proposed path or preview label.
func (x *commandTx) verifyChangeSetProtection() error {
	_, plan, e := decodeChangeSetPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if e = verifyChangeSetChanges(plan, x.c.CommandID, x.changes); e != nil {
		return e
	}
	for _, ref := range plan.ProtectSet {
		row, err := x.load(ref.ResourceType, ref.ResourceID, false)
		if err != nil {
			return err
		}
		value, err := changeSetProjection(ref.ResourceType, ref.Selector, row)
		if err != nil {
			return err
		}
		if domain.ChangeSetDigest(value) != ref.Digest {
			return domain.E("constraint_violation", "实际修改触及保护范围，全部变更已回滚")
		}
	}
	return nil
}

func changeSetDeclaresCaption(plan domain.ChangeSetPlanV1, id string) bool {
	read, protect := false, false
	for _, ref := range plan.ReadSet {
		if ref.ResourceType == "caption" && ref.ResourceID == id && ref.Selector == "resource" {
			read = true
		}
	}
	for _, ref := range plan.ProtectSet {
		if ref.ResourceType == "caption" && ref.ResourceID == id && ref.Selector == "caption.content_timing_and_source" {
			protect = true
		}
	}
	return read && protect
}

func verifyChangeSetChanges(plan domain.ChangeSetPlanV1, commandID string, changes []domain.Change) error {
	for _, change := range changes {
		switch {
		case change.ResourceType == "clip" && change.ResourceID == plan.Request.UsageID:
			if !sameTextRevisionJSON(marshalJSON(changeSetTakeFields(change.After)), marshalJSON(plan.WriteSet[0].After)) {
				return domain.E("constraint_violation", "实际候选或源映射越过允许写集")
			}
		case change.ResourceType == "clipReplacement" && change.Before == nil && domain.String(change.After, "clip_id") == plan.Request.UsageID && domain.String(change.After, "command_id") == commandID:
		case change.ResourceType == "caption" && changeSetDeclaresCaption(plan, change.ResourceID) && transcriptCaptionInvalidation(change) && domain.String(domain.DecodeRow(change.Before["source_anchor"]), "usageId") == plan.Request.UsageID:
		default:
			return domain.E("constraint_violation", "实际修改包含未声明对象，全部变更已回滚")
		}
	}
	return nil
}

// Stable route/command discovery can expose this read-only preview; application
// and recovery deliberately remain the original command and receipt endpoints.
