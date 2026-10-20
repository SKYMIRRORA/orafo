package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

func loadPaperExisting(ctx context.Context, q querier, p Principal, project string, r domain.PaperExistingRequest) (paperExistingInput, error) {
	var in paperExistingInput
	pc, e := loadPaperContext(ctx, q, project, r.BranchID, r.TranscriptID)
	if e != nil {
		return in, e
	}
	if domain.String(pc.project, "status") == "archived" {
		return in, domain.E("project_archived", "项目已归档")
	}
	if e = validateTranscript(pc.document, pc.source); e != nil {
		return in, e
	}
	if pc.source.Timebase != 1000 {
		return in, domain.E("paper_existing_unsupported", "转录需要1000 ticks/s")
	}
	branch, e := branchRow(ctx, q, project, r.BranchID)
	if e != nil {
		return in, e
	}
	timeline, e := one(ctx, q, "timelines", domain.String(branch, "timeline_id"), project, false)
	if e != nil {
		return in, e
	}
	in.Scope = domain.PaperExistingScope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project, BranchID: r.BranchID, TimelineID: domain.String(timeline, "id"), ProjectRevision: timelineTick(pc.project, "revision"), BranchRevision: timelineTick(branch, "revision"), TimelineRevision: timelineTick(timeline, "revision")}
	in.Source = domain.PaperExistingSource{TranscriptID: r.TranscriptID, TranscriptRevision: timelineTick(pc.transcript, "revision"), TranscriptDigest: domain.PaperExistingHash(domain.Row{"document": pc.document, "source": pc.source}), EntityID: pc.source.EntityID, TakeID: pc.source.TakeID, AssetID: pc.source.AssetID, SHA256: pc.source.SHA256, Size: timelineTick(pc.asset, "size"), MimeType: domain.String(pc.asset, "mime_type"), DurationTick: timelineTick(pc.asset, "duration_ms")}
	in.Document = pc.document
	for _, pair := range []struct {
		table string
		out   *[]domain.Row
	}{{"clips", &in.Clips}, {"tracks", &in.Tracks}, {"captions", &in.Captions}, {"transcripts", &in.Transcripts}, {"creative_entities", &in.Entities}} {
		list, err := rows(ctx, q, "SELECT to_jsonb(t) FROM "+pair.table+" t WHERE project_id=$1 AND branch_id=$2 ORDER BY id LIMIT 5001", project, r.BranchID)
		if err != nil {
			return in, err
		}
		if len(list) > 5000 {
			return in, domain.E("snapshot_limit", "当前分支资源过多，未返回截断计划")
		}
		*pair.out = list
	}
	return in, nil
}
func (s *Store) PreviewPaperExisting(ctx context.Context, p Principal, project string, r domain.PaperExistingRequest) (domain.PaperExistingPreview, error) {
	var out domain.PaperExistingPreview
	if !domain.ValidProjectRecipeID(project) {
		return out, domain.E("invalid_argument", "项目身份无效")
	}
	if e := domain.ValidatePaperExistingRequest(r); e != nil {
		return out, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	in, e := loadPaperExisting(ctx, tx, p, project, r)
	if e != nil {
		return out, e
	}
	out, e = buildPaperExisting(in, r)
	if e != nil {
		return out, e
	}
	if e = paperExistingAvailable(ctx, tx, out.Plan.Changes); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.PaperExistingPreview{}, e
	}
	return out, tx.Commit(ctx)
}
func paperExistingAvailable(ctx context.Context, q querier, changes []domain.Change) error {
	for _, ch := range changes {
		if ch.Before != nil || ch.After == nil {
			continue
		}
		var exists bool
		e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM clips WHERE id=$1 UNION ALL SELECT 1 FROM captions WHERE id=$1 UNION ALL SELECT 1 FROM branch_identities WHERE resource_id=$1)`, ch.ResourceID).Scan(&exists)
		if e != nil {
			return e
		}
		if exists {
			return domain.E("paper_existing_output_conflict", "候选拆分身份已占用，请核对原提交")
		}
	}
	return nil
}
func (x *commandTx) applyPaperExisting() error {
	plan, e := domain.DecodePaperExistingPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if plan.Scope.WorkspaceID != x.p.WorkspaceID || plan.Scope.ActorID != x.p.UserID || plan.Scope.ProjectID != x.c.ProjectID || plan.Scope.BranchID != x.c.BranchID || plan.Request.CommandID != x.c.CommandID {
		return domain.E("scope_mismatch", "纸剪计划与原命令身份不符")
	}
	if e = domain.ValidatePaperExistingRequest(plan.Request); e != nil {
		return e
	}
	in, e := loadPaperExisting(x.ctx, x.tx, x.p, x.c.ProjectID, plan.Request)
	if e != nil {
		return e
	}
	preview, e := buildPaperExisting(in, plan.Request)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(plan)
	b, _ := json.Marshal(preview.Plan)
	if !sameTextRevisionJSON(a, b) {
		return domain.E("paper_existing_changed", "项目、转录或候选内容已变化，请重新预览")
	}
	if !reflect.DeepEqual(x.c.Scope, preview.CommandScope) || !reflect.DeepEqual(x.c.ExpectedRevisions, preview.ExpectedRevisions) {
		return domain.E("scope_mismatch", "必须保留预览返回的完整作用域与修订")
	}
	if e = paperExistingAvailable(x.ctx, x.tx, preview.Plan.Changes); e != nil {
		return e
	}
	return x.writePaperExistingChanges(preview.Plan.Changes)
}
func (x *commandTx) writePaperExistingChanges(changes []domain.Change) error {
	// Validate the complete group before the first business mutation.
	for _, ch := range changes {
		if ch.ResourceType != "clip" && ch.ResourceType != "caption" {
			return domain.E("scope_mismatch", "纸剪只能修改明确使用与字幕")
		}
		if ch.ResourceType == "caption" {
			if e := x.assertRateCaptionsUnlocked(); e != nil {
				return e
			}
		}
		if ch.Before != nil {
			if _, e := x.load(ch.ResourceType, ch.ResourceID, true); e != nil {
				return e
			}
		}
		if ch.ResourceType == "clip" {
			row := ch.After
			if row == nil {
				row = ch.Before
			}
			if e := x.checkUsage(row); e != nil {
				return e
			}
			track, e := x.timelineTrack(domain.String(row, "track_id"), true)
			if e != nil {
				return e
			}
			if track["locked"] == true {
				return domain.E("track_locked", "轨道已锁定")
			}
			if ch.After != nil {
				if e = x.validateTimelineClip(cloneTimelineRow(ch.After), track); e != nil {
					return e
				}
			}
		}
	}
	for _, ch := range changes {
		if ch.After == nil {
			if e := x.remove(ch.ResourceType, ch.Before); e != nil {
				return e
			}
		} else if ch.Before == nil {
			row := cloneTimelineRow(ch.After)
			if !x.undo {
				delete(row, "revision")
			}
			if e := x.insert(ch.ResourceType, row); e != nil {
				return e
			}
		} else {
			patch := domain.Row{}
			for _, f := range ch.Fields {
				if f == "revision" || f == "id" || f == "project_id" || f == "branch_id" || f == "workspace_id" {
					return domain.E("scope_mismatch", "纸剪字段范围无效")
				}
				patch[f] = ch.After[f]
			}
			if len(patch) > 0 {
				if e := x.update(ch.ResourceType, ch.Before, patch); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

func (x *commandTx) paperExistingCaptionRemapVerified(c domain.Row) (bool, error) {
	if !isPaperExistingCommand(x.c.Type) {
		return false, nil
	}
	a := asRow(c["source_anchor"])
	if len(a) == 0 || a["needsReview"] == true {
		return false, nil
	}
	clip, e := one(x.ctx, x.tx, "clips", domain.String(a, "usageId"), x.c.ProjectID, false)
	if e != nil {
		return false, e
	}
	transcript, e := one(x.ctx, x.tx, "transcripts", domain.String(a, "transcriptId"), x.c.ProjectID, false)
	if e != nil {
		return false, e
	}
	if domain.String(clip, "branch_id") != x.c.BranchID || domain.String(transcript, "branch_id") != x.c.BranchID {
		return false, domain.E("scope_mismatch", "字幕重映射跨越当前方案")
	}
	snap := domain.Snapshot{Captions: []domain.Row{API(c)}, Clips: []domain.Row{API(clip)}, Transcripts: []domain.Row{API(transcript)}}
	return len(CaptionReviewIDs(snap)) == 0, nil
}
