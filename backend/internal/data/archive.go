package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"math"
	"orafo/internal/domain"
	"strings"
)

type ImportResult struct {
	Project  domain.Project    `json:"project"`
	IDMap    map[string]string `json:"idMap"`
	Warnings []string          `json:"warnings"`
	Replayed bool              `json:"replayed"`
}

type ArchivePlan struct {
	IDs   map[string]string
	Kinds map[string]string
}

// ValidateArchiveGraph validates the complete editable graph before staging bytes.
// Imported row identity is never used as SQL identity in the destination workspace.
func ValidateArchiveGraph(v domain.Snapshot) (*ArchivePlan, error) {
	bad := func(message string) (*ArchivePlan, error) { return nil, domain.E("invalid_archive", message) }
	if v.Project.Kind != "blank" && v.Project.Kind != "visual" && v.Project.Kind != "narrative" && v.Project.Kind != "audio" {
		return bad("项目类型不受支持")
	}
	if v.Project.Revision < 1 || len(v.Project.Description) > 10000 || len(v.Project.Tags) > 30 {
		return bad("项目元数据无效")
	}
	if !domain.ValidID(v.Project.WorkspaceID) {
		return bad("来源工作区 ID 无效")
	}
	for _, tag := range v.Project.Tags {
		if strings.TrimSpace(tag) == "" || len(tag) > 80 {
			return bad("项目标签无效")
		}
	}
	plan := &ArchivePlan{IDs: map[string]string{}, Kinds: map[string]string{}}
	add := func(id, kind string) error {
		if !domain.ValidID(id) || plan.Kinds[id] != "" {
			return domain.E("invalid_archive", "对象 ID 重复或无效："+id)
		}
		plan.Kinds[id] = kind
		return nil
	}
	for _, p := range []struct{ id, kind string }{{v.Project.ID, "project"}, {v.Project.BranchID, "branch"}, {v.Project.BoardID, "board"}, {v.Project.TimelineID, "timeline"}} {
		if e := add(p.id, p.kind); e != nil {
			return nil, e
		}
	}
	sets := []struct {
		kind string
		rows []domain.Row
	}{{"brandKitPin", v.BrandKitPins}, {"brief", []domain.Row{v.Brief}}, {"entity", v.Entities}, {"boardItem", v.BoardItems}, {"relation", v.Relations}, {"referenceBinding", v.ReferenceBindings}, {"paperEdit", v.PaperEdits}, {"transcript", v.Transcripts}, {"scriptDocument", v.Scripts}, {"asset", v.Assets}, {"take", v.Takes}, {"track", v.Tracks}, {"clip", v.Clips}, {"caption", v.Captions}, {"constraint", v.Constraints}}
	sets = append(sets, struct {
		kind string
		rows []domain.Row
	}{"assetMetadata", v.AssetMetadata})
	sets = append(sets, struct {
		kind string
		rows []domain.Row
	}{"assetUseRecord", assetUseArchiveRows(v.AssetUseRecords)})
	total := 0
	sets = append(sets, struct {
		kind string
		rows []domain.Row
	}{"brandKit", v.BrandKits}, struct {
		kind string
		rows []domain.Row
	}{"brandKitRevision", v.BrandKitRevisions})
	sets = append(sets, struct {
		kind string
		rows []domain.Row
	}{"speechDocument", v.SpeechDocuments})
	sets = append(sets, struct {
		kind string
		rows []domain.Row
	}{"pronunciationDictionary", v.PronunciationDictionaries})
	sets = append(sets, struct {
		kind string
		rows []domain.Row
	}{"creativeCollection", v.Collections})
	sets = append(sets, struct {
		kind string
		rows []domain.Row
	}{"entityDetailDocument", v.EntityDetailDocuments}, struct {
		kind string
		rows []domain.Row
	}{"entityDetailVersion", v.EntityDetailVersions}, struct {
		kind string
		rows []domain.Row
	}{"entityDetailDecision", v.EntityDetailDecisions})
	for _, set := range sets {
		if len(set.rows) > 5000 {
			return bad("单类对象超过 5000 条导入上限")
		}
		total += len(set.rows)
		for _, r := range set.rows {
			if e := add(domain.String(r, "id"), set.kind); e != nil {
				return nil, e
			}
			if domain.String(r, "projectId") != v.Project.ID || domain.String(r, "workspaceId") != v.Project.WorkspaceID {
				return bad("项目包包含其他项目或工作区的对象")
			}
			if set.kind != "asset" && set.kind != "assetMetadata" && set.kind != "assetUseRecord" && domain.String(r, "branchId") != v.Project.BranchID {
				return bad("项目包包含其他分支的对象")
			}
			if set.kind != "asset" && (domain.Number(r, "revision") < 1 || math.Trunc(domain.Number(r, "revision")) != domain.Number(r, "revision")) {
				return bad("对象版本无效")
			}
		}
	}
	if total > 20000 {
		return bad("项目包对象总数超过 20000")
	}
	ref := func(r domain.Row, key, kind string) error {
		if plan.Kinds[domain.String(r, key)] != kind {
			return domain.E("invalid_archive", key+" 引用缺失或类型不符")
		}
		return nil
	}
	if domain.String(v.Timeline, "id") != v.Project.TimelineID || domain.String(v.Timeline, "projectId") != v.Project.ID || domain.String(v.Timeline, "workspaceId") != v.Project.WorkspaceID || domain.String(v.Timeline, "branchId") != v.Project.BranchID || domain.Number(v.Timeline, "timebase") != 1000 {
		return bad("时间线范围或时间基准无效")
	}
	if _, e := rateRat(domain.DecodeRow(v.Timeline["frameRate"])); e != nil {
		return bad("时间线帧率无效")
	}
	if e := ValidateBrandPins(v.BrandKitPins, v.Assets); e != nil {
		return nil, e
	}
	if e := ValidateBrandArchive(v); e != nil {
		return nil, e
	}
	for _, ent := range v.Entities {
		if strings.TrimSpace(domain.String(ent, "title")) == "" || len(domain.String(ent, "title")) > 10000 || len(domain.String(ent, "content")) > 1024*1024 {
			return bad("创作对象标题或正文无效")
		}
		if e := domain.ValidateEntityProperties(domain.String(ent, "type"), ent["properties"]); e != nil {
			return nil, e
		}
	}
	if e := validateArchiveFilmImageReviews(v); e != nil {
		return nil, e
	}
	filmEntities := map[string]domain.Row{}
	for _, ent := range v.Entities {
		filmEntities[domain.String(ent, "id")] = ent
	}
	for _, ent := range v.Entities {
		continuity, present := domain.DecodeRow(ent["properties"])["filmContinuity"]
		if !present {
			continue
		}
		var scene domain.Row
		for id, kind := range domain.FilmContinuityEntityReferences(continuity) {
			target := filmEntities[id]
			if target == nil || domain.String(target, "type") != kind {
				return bad("连续性引用缺失或对象类型不符")
			}
			if kind == "location" {
				scene = target
			}
		}
		if domain.String(domain.DecodeRow(continuity), "kind") == "shot" {
			if e := domain.ValidateFilmContinuityScene(continuity, domain.DecodeRow(scene["properties"])["filmContinuity"]); e != nil {
				return nil, e
			}
		}
	}
	for _, r := range v.BoardItems {
		for k, kind := range map[string]string{"entityId": "entity", "boardId": "board"} {
			if e := ref(r, k, kind); e != nil {
				return nil, e
			}
		}
		if domain.Number(r, "width") < 80 || domain.Number(r, "height") < 60 {
			return bad("画布对象尺寸无效")
		}
	}
	for _, r := range v.Relations {
		for _, k := range []string{"sourceId", "targetId"} {
			if e := ref(r, k, "entity"); e != nil {
				return nil, e
			}
		}
		if strings.TrimSpace(domain.String(r, "type")) == "" {
			return bad("关系类型缺失")
		}
	}
	selected := map[string]bool{}
	for _, asset := range v.Assets {
		meta := domain.DecodeRow(asset["metadata"])
		if meta["purpose"] == "mask" {
			if e := ref(meta, "sourceAssetId", "asset"); e != nil {
				return nil, e
			}
			if asset["mimeType"] != "image/png" {
				return bad("原件蒙版必须为 PNG")
			}
			for _, source := range v.Assets {
				if source["id"] == meta["sourceAssetId"] && (domain.Number(source, "width") != domain.Number(asset, "width") || domain.Number(source, "height") != domain.Number(asset, "height") || domain.DecodeRow(source["metadata"])["purpose"] == "mask") {
					return bad("蒙版来源或像素尺寸不符")
				}
			}
		}
	}
	for _, r := range v.Takes {
		for k, kind := range map[string]string{"entityId": "entity", "assetId": "asset"} {
			if e := ref(r, k, kind); e != nil {
				return nil, e
			}
		}
		chosen, ok := r["selected"].(bool)
		if !ok {
			return bad("Take selected 必须为布尔值")
		}
		status := domain.String(r, "status")
		if status != "candidate" && status != "accepted" && status != "rejected" {
			return bad("Take 状态无效")
		}
		if chosen {
			id := domain.String(r, "entityId")
			if selected[id] || status != "accepted" {
				return bad("同一对象不能选用多个 Take，且所选 Take 必须已接受")
			}
			selected[id] = true
		}
	}
	for _, r := range v.Tracks {
		if e := ref(r, "timelineId", "timeline"); e != nil {
			return nil, e
		}
		if r["kind"] != "video" && r["kind"] != "audio" && r["kind"] != "caption" {
			return bad("轨道类型无效")
		}
	}
	for _, r := range v.Clips {
		for k, kind := range map[string]string{"entityId": "entity", "timelineId": "timeline", "trackId": "track"} {
			if e := ref(r, k, kind); e != nil {
				return nil, e
			}
		}
		if r["kind"] == "media" {
			if e := ref(r, "takeId", "take"); e != nil {
				return nil, e
			}
		} else if (r["kind"] != "placeholder" && r["kind"] != "graphic") || r["takeId"] != nil {
			return bad("片段媒体引用与种类不匹配")
		}
		for _, k := range []string{"startTick", "sourceInTick", "durationTick"} {
			if _, e := exactTick(r, k); e != nil {
				return nil, e
			}
		}
		if domain.Number(r, "timebase") != 1000 || domain.Number(r, "sourceTimebase") != 1000 {
			return bad("片段时间基准不受支持")
		}
	}
	if e := validateArchiveGraphics(v); e != nil {
		return nil, e
	}
	if e := validateArchiveClipVisuals(v); e != nil {
		return nil, e
	}
	if e := validateArchiveClipPictureMotion(v); e != nil {
		return nil, e
	}
	if e := validateArchiveClipAudioFades(v); e != nil {
		return nil, e
	}
	for _, r := range v.Captions {
		st, e := domain.CaptionStyleFrom(r["style"])
		if e != nil {
			return nil, e
		}
		if st != nil {
			if e = domain.ValidateStyledCaption(domain.String(r, "text"), int64(domain.Number(r, "startTick")), int64(domain.Number(r, "endTick"))); e != nil {
				return nil, e
			}
		}
		if e := ref(r, "timelineId", "timeline"); e != nil {
			return nil, e
		}
		for _, k := range []string{"startTick", "endTick"} {
			if _, e := exactTick(r, k); e != nil {
				return nil, e
			}
		}
		if domain.Number(r, "timebase") != 1000 || domain.Number(r, "endTick") <= domain.Number(r, "startTick") {
			return bad("字幕时间范围无效")
		}
	}
	for _, r := range v.Constraints {
		if e := ref(r, "entityId", "entity"); e != nil {
			return nil, e
		}
		if _, ok := r["enabled"].(bool); !ok {
			return bad("锁定状态无效")
		}
	}
	if e := validateEntityDetailArchive(v, plan.Kinds); e != nil {
		return nil, e
	}
	if e := ValidateBriefArchive(v.Brief, v.ReferenceBindings, plan.Kinds); e != nil {
		return nil, e
	}
	if e := validateScriptArchive(v, plan.Kinds); e != nil {
		return plan, e
	}
	if e := validateSpeechArchive(v, plan.Kinds); e != nil {
		return nil, e
	}
	if e := validatePaperEditArchive(v, plan.Kinds); e != nil {
		return nil, e
	}
	if e := validateTranscriptArchive(v, plan.Kinds); e != nil {
		return nil, e
	}
	if e := validateCollectionArchive(v, plan.Kinds); e != nil {
		return nil, e
	}
	if e := validateAssetMetadataArchive(v, plan.Kinds); e != nil {
		return nil, e
	}
	if e := validateAssetUseArchive(v, plan.Kinds); e != nil {
		return nil, e
	}
	if e := validateForeignArchiveRecords(v); e != nil {
		return nil, e
	}
	if e := domain.ValidateComicGraph(v.Entities, v.Assets, v.Takes); e != nil {
		return nil, e
	}
	return plan, nil
}

func archivePick(r domain.Row, keys ...string) domain.Row {
	out := domain.Row{}
	for _, k := range keys {
		if v, ok := r[k]; ok {
			out[k] = v
		}
	}
	return out
}
func archiveSQL(r domain.Row) domain.Row {
	out := domain.Row{}
	for k, v := range r {
		out[snake(k)] = v
	}
	return out
}
func remapArchive(v any, ids map[string]string) any {
	switch r := v.(type) {
	case map[string]any:
		if p, ok, e := domain.ComicPropertiesFrom(r); ok && e == nil {
			return remapComicArchive(p, ids).Row()
		}
		o := map[string]any{}
		for k, v := range r {
			if k == "storyState" {
				o[k] = remapStoryStateSubjects(v, ids)
				continue
			}
			if k == foreignArchiveKey {
				o[k] = v
				continue
			}
			if k == "filmContinuity" {
				o[k] = domain.RemapFilmContinuity(v, ids)
				continue
			}
			if k == "brandRef" {
				ref := domain.DecodeRow(v)
				if old := domain.String(ref, "assetId"); ids[old] != "" {
					ref["assetId"] = ids[old]
				}
				o[k] = ref
				continue
			}
			o[k] = remapArchive(v, ids)
			if text, ok := v.(string); ok {
				switch k {
				case "id", "projectId", "workspaceId", "branchId", "boardId", "timelineId", "entityId", "assetId", "takeId", "trackId", "sourceId", "targetId", "sourceAssetId", "sourceTakeId", "sequenceItemId", "sourceEntityId", "targetEntityId", "subjectEntityId", "bindingId", "transcriptId", "paperEditId", "usageId", "speakerEntityId", "dialogueSpeakerId", "bookEntityId", "shotEntityId", "locationEntityId", "adoptedTakeId", "selectedTakeId", "speechDocumentId", "dictionaryId":
					if replacement, ok := ids[text]; ok {
						o[k] = replacement
					}
				case "documentId", "versionId", "draftVersionId", "confirmedVersionId", "identityVersionId":
					if replacement, ok := ids[text]; ok {
						o[k] = replacement
					}
				case "field":
					o[k] = remapDetailField(text, ids)
				case "url", "src":
					if strings.HasPrefix(text, "/api/v1/assets/") && strings.HasSuffix(text, "/file") {
						old := strings.TrimSuffix(strings.TrimPrefix(text, "/api/v1/assets/"), "/file")
						if replacement, ok := ids[old]; ok {
							o[k] = "/api/v1/assets/" + replacement + "/file"
						}
					}
				}
			}
			if k == "pageOrder" || k == "entityIds" || k == "assetIds" || k == "usageIds" || k == "captionIds" || k == "stateVersionIds" {
				if items, ok := v.([]any); ok {
					mapped := make([]any, len(items))
					for i, item := range items {
						mapped[i] = item
						if text, ok := item.(string); ok {
							if replacement, found := ids[text]; found {
								mapped[i] = replacement
							}
						}
					}
					o[k] = mapped
				}
			}
			if k == "sourceRevision" {
				o[k] = float64(1)
			}
		}
		return o
	case domain.Row:
		return remapArchive(map[string]any(r), ids)
	case []any:
		o := make([]any, len(r))
		for i, v := range r {
			o[i] = remapArchive(v, ids)
		}
		return o
	}
	return v
}

// admitArchiveStorage uses the same workspace advisory key as upload reservation.
// Hold it before creating any workspace-scoped rows and until the import commits.
func admitArchiveStorage(ctx context.Context, tx pgx.Tx, workspace string, assets []domain.Row, prepared map[string]domain.Row) error {
	quotaExceeded := func() error {
		return domain.E("storage_quota_exceeded", "工作室可用空间不足，请减少待上传内容或联系所有者调整额度")
	}
	var incoming int64
	for _, asset := range assets {
		r, ok := prepared[domain.String(asset, "id")]
		if !ok || r["sha256"] != asset["sha256"] || domain.Number(r, "size") != domain.Number(asset, "size") {
			return domain.E("checksum_mismatch", "素材登记与已验证内容不一致")
		}
		// A prepared byte count must also fit the bigint that assets.size stores.
		raw, err := json.Marshal(r["size"])
		var size int64
		if err != nil || json.Unmarshal(raw, &size) != nil || size <= 0 {
			return domain.E("invalid_archive", "已验证素材的字节数无效")
		}
		// Every new asset row counts, including rows sharing an existing SHA.
		if size > math.MaxInt64-incoming {
			return quotaExceeded()
		}
		incoming += size
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "orafo.upload:workspace:"+workspace); err != nil {
		return err
	}
	// Authoring-only copies add no storage, just as ordinary project creation.
	if incoming == 0 {
		return nil
	}
	capacity, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	var used, reserved int64
	if err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT sum(size) FROM assets WHERE workspace_id=$1),0), COALESCE((SELECT sum(size) FROM upload_sessions WHERE workspace_id=$1 AND state IN ('uploading','checking') AND expires_at>now()),0)`, workspace).Scan(&used, &reserved); err != nil {
		return err
	}
	limit := capacity.StorageBytesEffective
	archiveReserved, err := archiveReservedTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	if archiveReserved > limit || reserved > limit-archiveReserved {
		return quotaExceeded()
	}
	reserved += archiveReserved
	if used > limit || reserved > limit-used || incoming > limit-used-reserved {
		return quotaExceeded()
	}
	return nil
}

// ImportProject establishes one new lineage atomically. Historical authors and
// approvals remain source evidence, never current workspace authorization.
func (s *Store) ImportProject(ctx context.Context, p Principal, operationID, archiveHash, name string, v domain.Snapshot, prepared map[string]domain.Row, audit json.RawMessage) (ImportResult, error) {
	return s.ImportProjectWithMediaPublisher(ctx, p, operationID, archiveHash, name, v, prepared, audit, nil)
}

// ImportProjectWithMediaPublisher admits and writes the complete graph before
// publishing staged media. The publisher runs once before commit, while the
// workspace quota lock is held; replay and earlier rejection never publish.
// A publisher error rolls back SQL. Media storage is not a PostgreSQL transaction:
// the caller retains responsibility for partial publication and commit failures.
func (s *Store) ImportProjectWithMediaPublisher(ctx context.Context, p Principal, operationID, archiveHash, name string, v domain.Snapshot, prepared map[string]domain.Row, audit json.RawMessage, publish func(context.Context) error) (ImportResult, error) {
	out := ImportResult{Warnings: []string{"已建立新的项目版本线；原作者、审核、检查点和命令记录保留在只读来源资料中，未作为新项目的批准决定。"}}
	if !CanEdit(p) {
		return out, domain.E("forbidden", "需要项目导入权限")
	}
	plan, e := ValidateArchiveGraph(v)
	if e != nil {
		return out, e
	}
	for _, asset := range v.Assets {
		if origin, _ := archiveForeignOrigin(asset); origin != nil {
			out.Warnings = append(out.Warnings, "外来源原件已作为独立便携副本保存，原许可和出处保留为历史；相关候选未采用、引用待人工重新核对，未继承原工程授权或运行。")
			break
		}
	}
	if name == "" {
		name = v.Project.Name + "（导入）"
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 300 {
		return out, domain.E("invalid_argument", "导入项目名称需要 1–300 字节")
	}
	commandID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:archive:"+p.WorkspaceID+":"+p.UserID+":"+operationID)).String()
	for old := range plan.Kinds {
		plan.IDs[old] = uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":"+old)).String()
	}
	out.IDMap = plan.IDs
	id, branch, board, timeline := plan.IDs[v.Project.ID], plan.IDs[v.Project.BranchID], plan.IDs[v.Project.BoardID], plan.IDs[v.Project.TimelineID]
	requestBytes, _ := json.Marshal(domain.Row{"archiveSha256": archiveHash, "name": name})
	fingerprint := Hash(string(requestBytes))
	tx, e := s.beginArchive(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(commandID)); e != nil {
		return out, e
	}
	var role string
	if e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role); e != nil || !editRole(role) {
		return out, domain.E("forbidden", "成员权限已撤销或只读")
	}
	if e = textRevisionIDAvailable(ctx, tx, commandID); e != nil {
		return out, e
	}
	var previous string
	e = tx.QueryRow(ctx, `SELECT request_hash FROM commands WHERE id=$1`, commandID).Scan(&previous)
	if e == nil {
		if previous != fingerprint {
			return out, domain.E("idempotency_conflict", "导入幂等键已用于其他项目包或名称")
		}
		tx.Rollback(ctx)
		if a := publicationFrom(ctx); a != nil {
			a.release()
		}
		snap, err := s.Snapshot(ctx, p, id)
		out.Project = snap.Project
		out.Replayed = true
		return out, err
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if len(prepared) != len(v.Assets) {
		return out, domain.E("invalid_archive", "项目包素材没有完成完整校验")
	}
	if e = admitArchiveStorage(ctx, tx, p.WorkspaceID, v.Assets, prepared); e != nil {
		return out, e
	}
	tags := v.Project.Tags
	if tags == nil {
		tags = []string{}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind,description,tags) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, p.WorkspaceID, branch, board, timeline, name, v.Project.Kind, v.Project.Description, tags); e != nil {
		return out, e
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{{`INSERT INTO branches(id,workspace_id,project_id,name,board_id,timeline_id) VALUES($1,$2,$3,'导入主方案',$4,$5)`, []any{branch, p.WorkspaceID, id, board, timeline}}, {`INSERT INTO boards(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'创作画布')`, []any{board, p.WorkspaceID, id, branch}}, {`INSERT INTO timelines(id,workspace_id,project_id,branch_id,name,timebase,frame_rate) VALUES($1,$2,$3,$4,$5,1000,$6)`, []any{timeline, p.WorkspaceID, id, branch, domain.String(v.Timeline, "name"), sqlValue(v.Timeline["frameRate"])}}} {
		if _, e = tx.Exec(ctx, q.sql, q.args...); e != nil {
			return out, e
		}
	}
	project, e := one(ctx, tx, "projects", id, id, false)
	if e != nil {
		return out, e
	}
	x := &commandTx{emotionProvenanceImport: true, ctx: ctx, tx: tx, p: p, c: domain.Command{Type: "project.import", CommandID: commandID, ProjectID: id, WorkspaceID: p.WorkspaceID, BranchID: branch, ExpectedRevisions: map[string]int64{}}, project: project, changes: []domain.Change{}, revisions: map[string]int64{}}
	if e = x.record("project", nil, project, []string{"*"}); e != nil {
		return out, e
	}
	for _, q := range []struct{ kind, table, id string }{{"branch", "branches", branch}, {"board", "boards", board}, {"timeline", "timelines", timeline}} {
		r, e := one(ctx, tx, q.table, q.id, id, false)
		if e != nil {
			return out, e
		}
		if e = x.record(q.kind, nil, r, []string{"*"}); e != nil {
			return out, e
		}
	}
	mapped := func(r domain.Row, keys ...string) domain.Row {
		return domain.DecodeRow(remapArchive(archivePick(r, keys...), plan.IDs))
	}
	briefRow := mapped(v.Brief, "id", "goal", "audience", "channel", "aspectRatio", "durationSeconds", "style", "deliverables")
	briefRow["document"], e = ImportBriefDocument(v.Brief, plan.IDs)
	if e != nil {
		return out, e
	}
	if e = x.insert("brief", archiveSQL(briefRow)); e != nil {
		return out, e
	}
	for _, ent := range v.Entities {
		r := mapped(ent, "id", "type", "title", "content", "properties")
		if content, ok := r["content"].(string); ok {
			r["content"] = creationImportScriptContent(content, plan.IDs)
		}
		if comic, ok, err := domain.ComicPropertiesFrom(r["properties"]); ok {
			if err != nil {
				return out, err
			}
			comic.Comic.PartRevisions = map[string]int64{}
			r["properties"] = comic.Row()
		}
		if e = x.insert("entity", archiveSQL(r)); e != nil {
			return out, e
		}
		x.c.Scope.EntityIDs = append(x.c.Scope.EntityIDs, domain.String(r, "id"))
	}
	for _, a := range v.Assets {
		old := domain.String(a, "id")
		r := prepared[old]
		r = archivePick(r, "name", "mime_type", "size", "sha256", "storage_key", "width", "height", "duration_ms", "metadata")
		r["id"] = plan.IDs[old]
		originalMeta := domain.DecodeRow(a["metadata"])
		if origin, err := archiveForeignOrigin(a); err != nil {
			return out, err
		} else if origin != nil {
			origin.Imported = true
			origin.ImportedWorkspaceID = p.WorkspaceID
			origin.ImportedProjectID = id
			origin.ImportedAssetID = plan.IDs[old]
			meta := domain.DecodeRow(r["metadata"])
			if meta == nil {
				meta = domain.Row{}
			}
			meta[foreignArchiveKey] = domain.DecodeRow(origin)
			r["metadata"] = meta
		}
		if originalMeta["purpose"] == "mask" {
			meta := domain.DecodeRow(r["metadata"])
			meta["purpose"], meta["sourceAssetId"] = "mask", plan.IDs[domain.String(originalMeta, "sourceAssetId")]
			r["metadata"] = meta
		}
		if e = x.insert("asset", r); e != nil {
			return out, e
		}
	}
	if e = x.importAssetMetadata(v, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importAssetUseRecords(v, plan.IDs, archiveHash); e != nil {
		return out, e
	}
	for _, take := range v.Takes {
		r := mapped(take, "id", "entityId", "assetId", "label", "status", "selected")
		r["provenance"] = archiveFilmTakeProvenance(take, v.Project.ID, archiveHash, plan.IDs)
		for _, asset := range v.Assets {
			if domain.String(asset, "id") == domain.String(take, "assetId") {
				if origin, _ := archiveForeignOrigin(asset); origin != nil {
					r["selected"] = false
					if domain.String(r, "status") != "rejected" {
						r["status"] = "candidate"
					}
					r["provenance"] = domain.Row{"source": "project_archive", "sourceProjectId": v.Project.ID, "sourceTakeId": take["id"], "sourceRevision": take["revision"], "archiveSha256": archiveHash, "requiresManualReview": true, "original": take["provenance"]}
				}
			}
		}
		if e = x.insert("take", archiveSQL(r)); e != nil {
			return out, e
		}
	}
	if e = x.importEntityDetails(v, plan.IDs); e != nil {
		return out, e
	}
	if len(v.EntityDetailDocuments) > 0 {
		out.Warnings = append(out.Warnings, "实体资料的原确认保留为来源历史；导入后的资料需重新确认后才能用于新制作。")
	}
	if e = x.importBriefReferences(v.ReferenceBindings, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importScripts(v.Scripts, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importSpeechDocuments(v.SpeechDocuments, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importPronunciation(v.PronunciationDictionaries, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importTranscripts(v.Transcripts, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importPaperEdits(v.PaperEdits, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importBrandPins(v.BrandKitPins, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importBrandKits(v, plan.IDs); e != nil {
		return out, e
	}
	if e = x.importCollections(v.Collections, plan.IDs); e != nil {
		return out, e
	}
	if e = x.guardBrandLayers(); e != nil {
		return out, e
	}
	for _, ent := range v.Entities {
		r := mapped(ent, "id", "properties")
		if e = x.propertyRefs(domain.String(r, "id"), r["properties"]); e != nil {
			return out, e
		}
	}
	for _, item := range v.BoardItems {
		if e = x.insert("boardItem", archiveSQL(mapped(item, "id", "boardId", "entityId", "x", "y", "width", "height", "zIndex"))); e != nil {
			return out, e
		}
	}
	for _, track := range v.Tracks {
		r := mapped(track, "id", "name", "kind", "sortOrder", "muted")
		muted, _ := r["muted"].(bool)
		if _, e = tx.Exec(ctx, `INSERT INTO tracks(id,workspace_id,project_id,branch_id,timeline_id,name,kind,sort_order,muted) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, r["id"], p.WorkspaceID, id, branch, timeline, r["name"], r["kind"], r["sortOrder"], muted); e != nil {
			return out, e
		}
	}
	apply := func(kind string, r domain.Row) error {
		x.c.Type = kind
		x.c.Payload, _ = json.Marshal(r)
		return x.apply()
	}
	for _, r := range v.Relations {
		relation := mapped(r, "id", "sourceId", "targetId", "type", "role", "order", "versionPolicy", "sourceRevision")
		if r["sourceRevision"] != nil {
			var sourceRevision float64
			for _, entity := range v.Entities {
				if entity["id"] == r["sourceId"] {
					sourceRevision = domain.Number(entity, "revision")
				}
			}
			if domain.Number(r, "sourceRevision") != sourceRevision {
				return out, domain.E("missing_pinned_revision", "关系固定的历史源版本不在当前可编辑快照中")
			}
			relation["sourceRevision"] = float64(1)
		}
		if e = apply("relation.create", relation); e != nil {
			return out, e
		}
	}
	for _, r := range v.Clips {
		if domain.String(r, "kind") == "graphic" {
			continue
		}
		if e = apply("clip.upsert", mapped(r, "id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate", "volume", "visual", "audioFades", "pictureMotion")); e != nil {
			return out, e
		}
	}
	if e = x.importGraphicClips(v, plan.IDs, &out.Warnings); e != nil {
		return out, e
	}
	for _, r := range v.Captions {
		if e = apply("caption.upsert", mapped(r, "id", "startTick", "endTick", "timebase", "text", "style")); e != nil {
			return out, e
		}
		if anchor := asRow(remapArchive(r["sourceAnchor"], plan.IDs)); len(anchor) > 0 {
			anchor["transcriptRevision"] = float64(1)
			anchor["usageRevision"] = float64(1)
			c, err := x.load("caption", plan.IDs[domain.String(r, "id")], false)
			if err != nil {
				return out, err
			}
			if e = x.update("caption", c, domain.Row{"source_anchor": anchor}); e != nil {
				return out, e
			}
		}
	}
	for _, r := range v.Constraints {
		if e = apply("constraint.set", mapped(r, "id", "entityId", "field", "reason", "enabled")); e != nil {
			return out, e
		}
	}
	// Restore locking after usages exist so importing the locked timeline does
	// not need to bypass the normal editing guard used to validate clips.
	for _, track := range v.Tracks {
		trackID := plan.IDs[domain.String(track, "id")]
		if locked, _ := track["locked"].(bool); locked {
			if _, e = tx.Exec(ctx, `UPDATE tracks SET locked=true WHERE id=$1 AND project_id=$2`, trackID, id); e != nil {
				return out, e
			}
		}
		row, err := one(ctx, tx, "tracks", trackID, id, false)
		if err != nil {
			return out, err
		}
		if e = x.record("track", nil, row, []string{"*"}); e != nil {
			return out, e
		}
	}
	// The original source is retained verbatim for attribution and historical review.
	sourceBytes, _ := json.Marshal(v)
	mapBytes, _ := json.Marshal(plan.IDs)
	warningsBytes, _ := json.Marshal(out.Warnings)
	if len(audit) == 0 {
		audit = json.RawMessage(`{}`)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO project_imports(id,workspace_id,project_id,source_project_id,source_revision,archive_sha256,imported_by,id_map,source_snapshot,source_audit,warnings) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, commandID, p.WorkspaceID, id, v.Project.ID, v.Project.Revision, archiveHash, p.UserID, mapBytes, sourceBytes, []byte(audit), warningsBytes); e != nil {
		return out, e
	}
	changes, _ := json.Marshal(x.changes)
	event, _ := json.Marshal(domain.Row{"commandId": commandID, "type": "project.import", "projectRevision": 1, "changes": x.changes})
	var seq int64
	if e = tx.QueryRow(ctx, `INSERT INTO domain_events(id,workspace_id,project_id,command_id,type,payload) VALUES($1,$2,$3,$4,'project.import',$5) RETURNING seq`, domain.ID(), p.WorkspaceID, id, commandID, event).Scan(&seq); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO outbox(event_seq) VALUES($1)`, seq); e != nil {
		return out, e
	}
	result, _ := json.Marshal(domain.Result{CommandID: commandID, ProjectRevision: 1, Changes: x.changes, Revisions: x.revisions, EventID: seq})
	if _, e = tx.Exec(ctx, `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id) VALUES($1,$2,$3,$4,$5,'project.import',$6,$7,$8,$9,$10)`, commandID, p.WorkspaceID, id, branch, p.UserID, fingerprint, requestBytes, result, changes, operationID); e != nil {
		return out, e
	}
	if e = x.captureBriefRevisions(); e != nil {
		return out, e
	}
	if e = x.captureScriptRevisions(); e != nil {
		return out, e
	}
	if e = x.captureTranscriptRevisions(); e != nil {
		return out, e
	}
	if publish != nil {
		if e = publish(ctx); e != nil {
			return out, e
		}
	}
	if a := publicationFrom(ctx); a != nil {
		if _, e = tx.Exec(ctx, `UPDATE archive_import_operations SET state='committed',reserved_bytes=0,last_error='',updated_at=now() WHERE id=$1`, a.id); e != nil {
			return out, e
		}
		if a.commit != nil {
			e = a.commit(ctx, tx)
		} else {
			e = tx.Commit(ctx)
		}
	} else {
		e = tx.Commit(ctx)
	}
	if e != nil {
		return out, e
	}
	if a := publicationFrom(ctx); a != nil {
		a.release()
	}
	snap, e := s.Snapshot(ctx, p, id)
	out.Project = snap.Project
	return out, e
}

func (s *Store) ImportSource(ctx context.Context, p Principal, id string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, id); e != nil {
		return nil, e
	}
	var b []byte
	if e := s.Pool.QueryRow(ctx, `SELECT to_jsonb(i) FROM project_imports i WHERE project_id=$1 AND workspace_id=$2`, id, p.WorkspaceID).Scan(&b); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, domain.E("not_found", "此项目没有项目包导入来源")
		}
		return nil, e
	}
	r := domain.Row{}
	if e := json.Unmarshal(b, &r); e != nil {
		return nil, e
	}
	return API(r), nil
}

// ArchiveAudit exports immutable historical evidence under the same consistent
// transaction as the editable snapshot. It contains no credentials or sessions.
func (s *Store) ArchiveSnapshot(ctx context.Context, p Principal, id string, branchIDs ...string) (domain.Snapshot, domain.Row, error) {
	if e := s.CheckProject(ctx, p, id); e != nil {
		return domain.Snapshot{}, nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return domain.Snapshot{}, nil, e
	}
	defer tx.Rollback(ctx)
	v, audit, e := archiveSnapshotTx(ctx, tx, id, branchIDs...)
	if e != nil {
		return v, audit, e
	}
	return v, audit, tx.Commit(ctx)
}

// The original archive projection is shared by fixed package transactions;
// their caller has already established current project and parent authority.
func archiveSnapshotTx(ctx context.Context, tx pgx.Tx, id string, branchIDs ...string) (domain.Snapshot, domain.Row, error) {
	v, e := snapshot(ctx, tx, id, branchIDs...)
	if e != nil {
		return v, nil, e
	}
	audit := domain.Row{"schemaVersion": 1, "attribution": "Historical source evidence; decisions do not authorize a newly imported project."}
	for _, q := range []struct{ key, table string }{{"scriptRevisions", "script_revisions"}, {"deliveryRevisions", "delivery_revisions"}, {"deliveryPackages", "delivery_packages"}, {"deliveryUseDecisions", "delivery_use_decisions"}, {"assetUseRecordEvents", "asset_use_record_events"}, {"transcriptRevisions", "transcript_revisions"}, {"checkpoints", "checkpoints"}, {"reviews", "review_rounds"}, {"reviewers", "reviewer_requirements"}, {"decisions", "review_decisions"}, {"comments", "review_comments"}, {"commands", "commands"}, {"revisions", "entity_revisions"}, {"imports", "project_imports"}, {"teamItems", "project_team_items"}, {"teamSubmissions", "project_team_submissions"}, {"teamExecutions", "project_team_execution_bindings"}} {
		rr, err := rows(ctx, tx, fmt.Sprintf("SELECT to_jsonb(t) FROM %s t WHERE project_id=$1 ORDER BY id LIMIT 20001", q.table), id)
		if err != nil {
			return v, nil, err
		}
		if len(rr) > 20000 {
			return v, nil, domain.E("archive_limit", "历史记录超过当前单个项目包 20000 条上限")
		}
		aa := []domain.Row{}
		for _, r := range rr {
			delete(r, "request_hash")
			aa = append(aa, API(r))
		}
		audit[q.key] = aa
	}
	if len(v.PropAssetReferences) > 0 || len(v.NovelEpisodeLinks) > 0 {
		audit["novelEpisodeLinks"] = v.NovelEpisodeLinks
		audit["propAssetReferences"] = v.PropAssetReferences
	}
	v, e = PortableArchiveSnapshot(v)
	if e != nil {
		return domain.Snapshot{}, nil, e
	}
	audit, e = PortableArchiveAudit(audit)
	if e != nil {
		return domain.Snapshot{}, nil, e
	}
	return v, audit, nil
}
