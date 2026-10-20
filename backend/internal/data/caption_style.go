package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func (s *Store) CaptionCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.Row, error) {
	if !domain.ValidID(id) || !domain.ValidID(branch) {
		return nil, domain.E("invalid_argument", "需要原提交身份与分支")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw []byte
	var kind string
	e := s.Pool.QueryRow(ctx, `SELECT result,type FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type IN ('caption.upsert','caption.delete')`, id, p.WorkspaceID, project, branch).Scan(&raw, &kind)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "服务器暂未查到原提交的完成回执；这不表示请求未到达。本次只查询，没有重新提交。")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Row
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	return domain.Row{"commandId": id, "type": kind, "result": result}, nil
}

func (x *commandTx) upsertCaption() error {
	r, e := payload(x.c, "id", "startTick", "endTick", "timebase", "text", "style")
	if e != nil {
		return e
	}
	if e = domain.Required(r, "startTick", "endTick", "text"); e != nil {
		return e
	}
	if domain.Number(r, "startTick") < 0 || domain.Number(r, "endTick") <= domain.Number(r, "startTick") {
		return domain.E("invalid_argument", "字幕时间范围无效")
	}
	for _, k := range []string{"startTick", "endTick"} {
		if _, e = exactTick(r, k); e != nil {
			return e
		}
	}
	if _, ok := r["timebase"]; ok && domain.Number(r, "timebase") != 1000 {
		return domain.E("unsupported_timebase", "字幕需要1000 ticks/s时间基准")
	}
	if s, e := domain.CaptionStyleFrom(r["style"]); e != nil {
		return e
	} else if s != nil {
		if e = domain.ValidateStyledCaption(domain.String(r, "text"), int64(domain.Number(r, "startTick")), int64(domain.Number(r, "endTick"))); e != nil {
			return e
		}
	}
	r["timebase"] = 1000
	r["timelineId"] = x.project["timeline_id"]
	return x.upsert("caption", r)
}

// Validate every final caption mutation, including merge, undo and archive.
// Presentation does not confer approval on a source or discard its anchor.
func (x *commandTx) guardCaptionStyles() error {
	changed := append([]domain.Change(nil), x.changes...)
	seen := map[string]bool{}
	deleted := map[string]bool{}
	for _, change := range changed {
		if change.ResourceType == "caption" {
			deleted[change.ResourceID] = change.After == nil
		}
	}
	for _, change := range changed {
		if change.ResourceType != "caption" || deleted[change.ResourceID] || seen[change.ResourceID] {
			continue
		}
		seen[change.ResourceID] = true
		// These IDs originate in this transaction's authorized changes. A branch
		// fork also records freshly cloned rows in its new branch, so do not
		// impose the source command's branch on that internal validation read.
		c, e := one(x.ctx, x.tx, "captions", change.ResourceID, x.c.ProjectID, true)
		if e != nil {
			return e
		}
		s, e := domain.CaptionStyleFrom(c["style"])
		if e != nil {
			return e
		}
		if s != nil {
			if e = domain.ValidateStyledCaption(domain.String(c, "text"), int64(domain.Number(c, "start_tick")), int64(domain.Number(c, "end_tick"))); e != nil {
				return e
			}
		}
		a := asRow(c["source_anchor"])
		if len(a) > 0 && change.Before != nil && (domain.Number(change.Before, "start_tick") != domain.Number(c, "start_tick") || domain.Number(change.Before, "end_tick") != domain.Number(c, "end_tick")) && a["needsReview"] != true {
			// Existing-paper apply/undo has already rebuilt an exact whole group.
			// Preserve its remap only after checking the actual current rows;
			// all ordinary manual timing edits keep the original review fence.
			verified, err := x.paperExistingCaptionRemapVerified(c)
			if err != nil {
				return err
			}
			if verified {
				continue
			}
			a["needsReview"] = true
			if e = x.update("caption", c, domain.Row{"source_anchor": a}); e != nil {
				return e
			}
		}
	}
	return nil
}
