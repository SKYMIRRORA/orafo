package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

func completeCommandCovered(ctx context.Context, q querier, c domain.Command) (bool, error) {
	if isTimelineReceiptCommand(c.Type) || isReferenceReceiptCommand(c.Type) || c.Type == domain.GraphicClipApplyCommandV1 || c.Type == domain.LongVideoCommand || c.Type == domain.ComicCommand || c.Type == domain.InterviewProgramCommandV1 || c.Type == "take.select" || c.Type == "take.clear" || c.Type == "take.reuse" || isNovelEpisodeCommand(c.Type) {
		return true, nil
	}
	if c.Type == "entityDetails.save" || c.Type == "entityDetails.confirm" {
		return productDetailReceiptEligible(ctx, q, c)
	}
	if c.Type != "command.undo" {
		return false, nil
	}
	kind, e := completeUndoTargetKind(ctx, q, c)
	return completeUndoKind(kind), e
}

func isReferenceReceiptCommand(kind string) bool {
	return kind == "reference.bind" || kind == "reference.update" || kind == "reference.delete" || kind == "board.item.delete"
}
func permanentCompleteCommandError(e error) bool {
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "graphic_invalid", "graphic_duration_too_short", "graphic_text_slots_changed", "graphic_anchor_review_required", "graphic_source_changed", "graphic_edit_required":
		return true
	case "revision_conflict", "undo_conflict", "not_undoable", "not_found", "invalid_argument", "no_change", "scope_mismatch", "constraint_violation":
		return true
	}
	return false
}
func permanentCompleteCommandRejection(c domain.Command, e error) bool {
	if permanentCompleteCommandError(e) {
		return true
	}
	var timelineError *domain.Error
	if c.Type == "clip.replaceTake" && errors.As(e, &timelineError) {
		var input domain.Row
		if json.Unmarshal(c.Payload, &input) == nil {
			if _, proof := input["mediaReview"]; proof {
				switch timelineError.Code {
				case "media_review_invalid", "media_review_conflict", "media_review_source_changed", "media_review_range_uncovered", "media_review_source_unavailable", "media_review_source_too_large", "media_review_source_busy":
					return true
				}
			}
			if _, proof := input["changeSet"]; proof && timelineError.Code == "changeset_unsupported" {
				return true
			}
		}
	}
	if (isTimelineReceiptCommand(c.Type) || c.Type == "command.undo") && errors.As(e, &timelineError) {
		switch timelineError.Code {
		case "revision_required", "track_locked", "timeline_overlap", "track_media_mismatch", "source_precision", "source_range_exceeded", "source_duration_unknown", "source_map_incomplete", "source_map_precision", "replacement_base_conflict", "replacement_plan_required", "unsupported_timebase", "unsupported_operation", "invalid_audio_fades", "audio_fades_unsupported", "audio_fades_command_required", "audio_fades_edit_required", "audio_fades_retime_required":
			return true
		}
	}
	var de *domain.Error
	if c.Type == "board.item.delete" || !isReferenceReceiptCommand(c.Type) || !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "source_changed", "source_unavailable", "port_type_mismatch", "control_unsupported", "range_invalid", "anchor_changed", "confirmation_required":
		return true
	}
	return false
}
func completeCommandUnavailable() error {
	return domain.E("command_receipt_unavailable", "原完整命令回执暂不可核对；请保留原身份稍后只查询")
}
func newCommandReceipt(project, branch, id, workspace string) domain.CommandReceiptV1 {
	return domain.CommandReceiptV1{Kind: "command-receipt", SchemaVersion: 1, Identity: domain.FilmCommandIdentityV1{WorkspaceID: workspace, ProjectID: project, BranchID: branch, CommandID: id}}
}
func completeCommandRejected(r TextRevisionRejectedReceipt) (domain.CommandReceiptV1, error) {
	return completeCommandRejectedFor(r, "")
}
func completeCommandRejectedFor(r TextRevisionRejectedReceipt, productEntity string) (domain.CommandReceiptV1, error) {
	c := r.Request
	out := newCommandReceipt(c.ProjectID, c.BranchID, c.CommandID, c.WorkspaceID)
	if r.CanonicalRequest == "" || Hash(r.CanonicalRequest) != r.RequestHash || c.Validate() != nil || len(c.EditLeases) != 0 || c.Actor.Kind != "user" || !permanentCompleteCommandRejection(c, domain.E(r.Code, r.Message)) {
		return out, completeCommandUnavailable()
	}
	var exact domain.Command
	if json.Unmarshal([]byte(r.CanonicalRequest), &exact) != nil || !sameTextRevisionJSON(marshalJSON(exact), marshalJSON(c)) || !(completeReceiptKind(c, productEntity) || productEntity == "" && r.PropReceipt && propReceiptEntity(c) != "") {
		return out, completeCommandUnavailable()
	}
	out.State = "rejected"
	out.Request = &exact
	out.CanonicalRequest = r.CanonicalRequest
	out.RequestHash = r.RequestHash
	out.RecordedAt = &r.RecordedAt
	out.Code = r.Code
	out.Message = r.Message
	return out, nil
}
func completeCommandRejectionError(r TextRevisionRejectedReceipt) error {
	out, e := completeCommandRejectedFor(r, productReceiptEntity(r.Request))
	if e != nil {
		return e
	}
	return &domain.Error{Code: "command_rejected", Message: "原命令已明确拒绝；未提交本组修改", Details: domain.Row{"commandAdmission": out}}
}
func marshalJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func (s *Store) CommandReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.CommandReceiptV1, error) {
	return s.commandReceipt(ctx, p, project, branch, id, "")
}
func (s *Store) commandReceipt(ctx context.Context, p Principal, project, branch, id, productEntity string) (domain.CommandReceiptV1, error) {
	out := newCommandReceipt(project, branch, id, p.WorkspaceID)
	for _, v := range []string{project, branch, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, domain.E("invalid_argument", "请提供规范的原项目、分支和命令身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return out, e
	}
	var canonical *string
	var result, changes, payload []byte
	var kind, actor, workspace, storedProject, storedBranch, correlation string
	var propReceipt bool
	var at time.Time
	e = tx.QueryRow(ctx, `SELECT command_request_json,request_hash,type,workspace_id::text,project_id::text,branch_id::text,actor_id::text,correlation_id,payload,result,changes,undone_by::text,created_at,prop_receipt FROM commands WHERE id=$1`, id).Scan(&canonical, &out.RequestHash, &kind, &workspace, &storedProject, &storedBranch, &actor, &correlation, &payload, &result, &changes, &out.UndoneBy, &at, &propReceipt)
	if e == nil {
		if workspace != p.WorkspaceID || storedProject != project || storedBranch != branch || productEntity != "" && actor != p.UserID {
			return out, domain.E("idempotency_conflict", "原身份属于另一份范围")
		}
		c := domain.Command{Type: kind, WorkspaceID: workspace, ProjectID: project, BranchID: branch, Payload: payload}
		timelineReceipt, timelineErr := timelineReceiptFamily(ctx, tx, c)
		if timelineErr != nil {
			return out, timelineErr
		}
		if timelineReceipt && actor != p.UserID {
			return out, domain.E("idempotency_conflict", "原时间线身份属于另一位作者")
		}
		covered, err := completeCommandCovered(ctx, tx, c)
		covered = covered || propReceipt && propReceiptEntity(c) != ""
		if productEntity != "" {
			if canonical != nil {
				var original domain.Command
				if json.Unmarshal([]byte(*canonical), &original) == nil {
					c = original
				}
			}
			covered = productReceiptEntity(c) == productEntity
		}
		if err != nil {
			return out, err
		}
		if !covered {
			return out, domain.E("idempotency_conflict", "此原操作不属于该入口可核验的原操作")
		}
		if canonical == nil {
			out.State = "legacy_unverifiable"
			out.Code = "COMMAND_LEGACY_UNVERIFIABLE"
			out.Message = "旧命令未保存完整原请求，不能推断已恢复"
			out.RequestHash = ""
			out.UndoneBy = nil
		} else {
			c = domain.Command{} // Do not alias JSONB payload bytes into RawMessage decoding.
			if Hash(*canonical) != out.RequestHash || json.Unmarshal([]byte(*canonical), &c) != nil || c.Validate() != nil || c.CommandID != id || c.Type != kind || c.WorkspaceID != workspace || c.ProjectID != project || c.BranchID != branch || c.Actor != (domain.Actor{Kind: "user", ID: actor}) || c.CorrelationID != correlation || len(c.EditLeases) != 0 || !sameTextRevisionJSON(c.Payload, payload) {
				return out, completeCommandUnavailable()
			}
			var value domain.Result
			var cc []domain.Change
			if json.Unmarshal(result, &value) != nil || json.Unmarshal(changes, &cc) != nil || value.CommandID != id || value.BranchID != branch || value.EventID < 1 || value.ProjectRevision < 1 || value.BranchHeadRevision < 1 || value.Replayed || len(value.Changes) == 0 || !sameFilmChanges(value.Changes, cc) || value.Revisions[branch] != value.BranchHeadRevision {
				return out, completeCommandUnavailable()
			}
			if productEntity != "" && !validProductScopedReceiptResult(c, value, productEntity) {
				return out, completeCommandUnavailable()
			}
			if propReceipt && !validPropReceiptResult(c, value) {
				return out, completeCommandUnavailable()
			}
			if timelineReceipt && !validTimelineReceiptChanges(c, value) {
				return out, completeCommandUnavailable()
			}
			seen := map[string]bool{}
			lastChange := map[string]int{}
			for i, change := range value.Changes {
				lastChange[change.ResourceType+":"+change.ResourceID] = i
			}
			previous := map[string]domain.Row{}
			for i, change := range value.Changes {
				key := change.ResourceType + ":" + change.ResourceID
				repeatedDetail := seen[key] && productEntity != "" && c.Type == "entityDetails.save" && change.ResourceType == "entityDetailDocument" && sameTextRevisionJSON(marshalJSON(previous[key]), marshalJSON(change.Before))
				repeatedTimeline := seen[key] && timelineReceipt && sameTextRevisionJSON(marshalJSON(previous[key]), marshalJSON(change.Before))
				if seen[key] && !repeatedDetail && !repeatedTimeline || change.ResourceID == "" || change.ResourceType == "" || change.Before == nil && change.After == nil {
					return out, completeCommandUnavailable()
				}
				seen[key] = true
				previous[key] = change.After
				if i == lastChange[key] && change.After != nil && value.Revisions[change.ResourceID] != int64(domain.Number(change.After, "revision")) {
					return out, completeCommandUnavailable()
				}
			}
			var eventType, eventCommand string
			var event []byte
			if e = tx.QueryRow(ctx, `SELECT type,command_id::text,payload FROM domain_events WHERE seq=$1 AND workspace_id=$2 AND project_id=$3`, value.EventID, workspace, project).Scan(&eventType, &eventCommand, &event); e != nil {
				return out, completeCommandUnavailable()
			}
			var ev struct {
				CommandID          string          `json:"commandId"`
				BranchID           string          `json:"branchId"`
				ProjectRevision    int64           `json:"projectRevision"`
				BranchHeadRevision int64           `json:"branchHeadRevision"`
				Changes            []domain.Change `json:"changes"`
			}
			if json.Unmarshal(event, &ev) != nil || eventType != kind || eventCommand != id || ev.CommandID != id || ev.BranchID != branch || ev.ProjectRevision != value.ProjectRevision || ev.BranchHeadRevision != value.BranchHeadRevision || !sameFilmChanges(ev.Changes, cc) {
				return out, completeCommandUnavailable()
			}
			if kind == "command.undo" {
				var target map[string]string
				if json.Unmarshal(c.Payload, &target) != nil {
					return out, completeCommandUnavailable()
				}
				var undo *string
				if e = tx.QueryRow(ctx, `SELECT undone_by::text FROM commands WHERE id=$1 AND type IN ('take.select','take.clear','graphic.clip.apply','timeline.edit','clip.upsert','clip.replaceTake','clip.audio.fades.set','caption.upsert','caption.delete','track.update') AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, target["commandId"], workspace, project, branch, actor).Scan(&undo); e != nil || undo == nil || *undo != id {
					return out, completeCommandUnavailable()
				}
			}
			if kind == domain.ComicCommand {
				in, err := domain.DecodeComicPayload(c.Payload)
				if err != nil {
					return out, completeCommandUnavailable()
				}
				if in.Request.UndoOriginalCommandID != "" {
					var undo *string
					if e = tx.QueryRow(ctx, `SELECT undone_by::text FROM commands WHERE id=$1 AND type=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5 AND actor_id=$6`, in.Request.UndoOriginalCommandID, domain.ComicCommand, workspace, project, branch, actor).Scan(&undo); e != nil || undo == nil || *undo != id {
						return out, completeCommandUnavailable()
					}
				}
			}
			if out.UndoneBy != nil {
				var undoKind, undoActor string
				var undoPayload []byte
				if e = tx.QueryRow(ctx, `SELECT type,actor_id::text,payload FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, *out.UndoneBy, workspace, project, branch).Scan(&undoKind, &undoActor, &undoPayload); e != nil {
					return out, completeCommandUnavailable()
				}
				valid := false
				if kind == domain.ComicCommand && undoKind == domain.ComicCommand {
					v, err := domain.DecodeComicPayload(undoPayload)
					valid = err == nil && v.Request.UndoOriginalCommandID == id
				} else {
					var v map[string]string
					valid = json.Unmarshal(undoPayload, &v) == nil && undoKind == "command.undo" && v["commandId"] == id
				}
				if !valid || undoActor != actor {
					return out, completeCommandUnavailable()
				}
			}
			stamp := at.UTC().Format(time.RFC3339Nano)
			out.State = "accepted"
			out.Request = &c
			out.CanonicalRequest = *canonical
			out.Result = &value
			out.RecordedAt = &stamp
			out.Code = "COMMAND_ACCEPTED"
			out.Message = "原完整命令已提交"
		}
	} else if errors.Is(e, pgx.ErrNoRows) {
		rejected, err := textRevisionRejected(ctx, tx, id)
		if err == nil {
			c := rejected.Request
			timelineReceipt, timelineErr := timelineReceiptFamily(ctx, tx, c)
			if timelineErr != nil {
				return out, timelineErr
			}
			if timelineReceipt && c.Actor.ID != p.UserID {
				return out, domain.E("idempotency_conflict", "原时间线身份属于另一位作者")
			}
			if c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch || productEntity != "" && c.Actor.ID != p.UserID {
				return out, domain.E("idempotency_conflict", "原身份属于另一份请求")
			}
			covered, er := completeCommandCovered(ctx, tx, c)
			covered = covered || rejected.PropReceipt && propReceiptEntity(c) != ""
			if productEntity != "" {
				covered = productReceiptEntity(c) == productEntity
			}
			if er != nil {
				return out, er
			}
			if !covered {
				return out, domain.E("idempotency_conflict", "原身份已有其他操作的拒绝记录")
			}
			out, e = completeCommandRejectedFor(rejected, productEntity)
			if e != nil {
				return out, e
			}
		} else if errors.Is(err, pgx.ErrNoRows) {
			out.State = "not_found"
			out.Code = "COMMAND_NOT_FOUND"
			out.Message = "当前已提交快照中无原命令；在途请求仍可能提交，只可显式同原身份继续"
		} else {
			return out, err
		}
	} else {
		return out, e
	}
	// Release the read transaction before the final fresh authority query. This
	// keeps the reply fence current without borrowing another pool connection
	// while holding one (including on a single-connection pool).
	if e = tx.Commit(ctx); e != nil {
		return domain.CommandReceiptV1{}, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.CommandReceiptV1{}, e
	}
	return out, nil
}

// Exact TEXT and JSONB must agree; the JSONB representation is not used to hash.
func validCompleteRejectedColumns(c domain.Command, raw string) bool {
	var v domain.Command
	return json.Unmarshal([]byte(raw), &v) == nil && reflect.DeepEqual(v.Actor, c.Actor) && sameTextRevisionJSON(marshalJSON(v), marshalJSON(c))
}

// Value-only CAS cannot detect an explicit B→C→B choice. The narrow adoption
// undo also checks later adoption intent and selected/status writes in history.
func (x *commandTx) guardAdoptionUndo(original string, changes []domain.Change) error {
	var event int64
	var entity string
	if e := x.tx.QueryRow(x.ctx, `SELECT (c.result->>'eventId')::bigint,COALESCE(c.payload->>'entityId',t.entity_id::text,'') FROM commands c LEFT JOIN takes t ON t.id::text=c.payload->>'id' WHERE c.id=$1`, original).Scan(&event, &entity); e != nil {
		return e
	}
	ids := []string{}
	for _, c := range changes {
		if c.ResourceType == "take" {
			ids = append(ids, c.ResourceID)
		}
	}
	var later bool
	e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM commands c WHERE c.project_id=$1 AND c.branch_id=$2 AND (c.result->>'eventId')::bigint>$3 AND ((c.type='take.select' AND EXISTS(SELECT 1 FROM takes t WHERE t.entity_id::text=$4 AND t.id::text=c.payload->>'id')) OR (c.type='take.clear' AND c.payload->>'entityId'=$4) OR (c.type='film.step.apply' AND c.payload#>>'{request,operation,kind}'='take-select' AND c.payload#>>'{request,operation,target,entityId}'=$4) OR EXISTS(SELECT 1 FROM jsonb_array_elements(c.changes) ch WHERE ch->>'resourceType'='take' AND ch->>'resourceId'=ANY($5::text[]) AND (ch->'fields' ?| ARRAY['selected','status','*']))))`, x.c.ProjectID, x.c.BranchID, event, entity, ids).Scan(&later)
	if e != nil {
		return e
	}
	if later {
		return domain.E("undo_conflict", "原采用之后已有明确选择或状态变更；不能撤回后来确认的版本")
	}
	return nil
}
