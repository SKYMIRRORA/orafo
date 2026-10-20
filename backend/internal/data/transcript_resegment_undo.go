package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

// This is a closed Film correction branch, not a generic command.undo bypass.
func (x *commandTx) undoFilmResegment(r domain.FilmStepRequestV1) error {
	v, e := filmInput[domain.FilmTranscriptCorrectInputV1](r.Operation.Input)
	if e != nil {
		return e
	}
	if !domain.ValidProjectRecipeID(v.UndoOriginalCommandID) || strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 1000 {
		return filmInvalid("撤回须固定原手动拆合命令并填写原因")
	}
	var payload, changes, semantic []byte
	var actor, hash string
	var undone *string
	e = x.tx.QueryRow(x.ctx, `SELECT payload,changes,semantic_request,request_hash,actor_id::text,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='film.step.apply' FOR UPDATE`, v.UndoOriginalCommandID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID).Scan(&payload, &changes, &semantic, &hash, &actor, &undone)
	if e != nil {
		return filmTypedError(e)
	}
	if actor != x.p.UserID {
		return domain.E("forbidden", "只能撤回自己明确保存的分句")
	}
	if undone != nil {
		return filmConflict("原分句已撤回")
	}
	var command domain.Command
	if json.Unmarshal(semantic, &command) != nil || command.CommandID != v.UndoOriginalCommandID || !validFilmReceiptRequest(command, hash) || !sameTextRevisionJSON(command.Payload, payload) {
		return filmConflict("原完整提交语义暂不可核对")
	}
	original, e := domain.DecodeFilmStepPayload(payload)
	if e != nil {
		return filmConflict("原分句计划暂不可核对")
	}
	prior, e := filmInput[domain.FilmTranscriptCorrectInputV1](original.Request.Operation.Input)
	if e != nil || original.Request.Operation.Kind != "transcript-correct" || prior.Resegment == nil || prior.UndoOriginalCommandID != "" || prior.TranscriptID != v.TranscriptID {
		return filmInvalid("仅撤回对应转录的一次原手动拆合，旧文字校正或撤回记录不能冒用")
	}
	old := original.Request
	if old.Operation.Target.EntityID != r.Operation.Target.EntityID || old.Source.ScriptDocumentID != r.Source.ScriptDocumentID || old.Source.OriginOutlineCommandID != r.Source.OriginOutlineCommandID {
		return filmInvalid("原分句不属于本片本声音对象")
	}
	if (old.Source.Shot == nil) != (r.Source.Shot == nil) || (old.Source.Usage == nil) != (r.Source.Usage == nil) {
		return filmInvalid("撤回须保留原来源范围")
	}
	if old.Source.Shot != nil && old.Source.Shot.EntityID != r.Source.Shot.EntityID {
		return filmInvalid("撤回须保留原镜头范围")
	}
	if old.Source.Usage != nil && (old.Source.Usage.ID != r.Source.Usage.ID || old.Source.Usage.TakeID != r.Source.Usage.TakeID) {
		return filmInvalid("撤回须保留原声音使用位置")
	}
	var group []domain.Change
	if json.Unmarshal(changes, &group) != nil || len(group) == 0 || !sameFilmChanges(normalizedFilmChanges(group), original.Plan.Changes) {
		return filmConflict("原完整变更组暂不可核对")
	}
	transcriptCount := 0
	for _, change := range group {
		if change.Before == nil || change.After == nil {
			return filmInvalid("原分句不得隐式增删资源")
		}
		if change.ResourceType == "transcript" {
			if change.ResourceID != v.TranscriptID {
				return filmInvalid("原分句包含其他转录")
			}
			transcriptCount++
		} else if change.ResourceType == "caption" {
			if domain.String(asRow(change.Before["source_anchor"]), "transcriptId") != v.TranscriptID {
				return filmInvalid("原字幕不属于该转录")
			}
		} else {
			return filmInvalid("原分句组包含非预期资源")
		}
	}
	if transcriptCount != 1 {
		return filmConflict("原分句缺少唯一转录变更")
	}
	x.undo = true
	for i := len(group) - 1; i >= 0; i-- {
		change := group[i]
		current, e := x.load(change.ResourceType, change.ResourceID, false)
		if e != nil {
			return filmTypedError(e)
		}
		// Revision remains part of this exact comparison. B->C->B and otherwise
		// identical later confirmations must never allow this old undo to overwrite.
		if !reflect.DeepEqual(filmSemanticRow(current), filmSemanticRow(change.After)) {
			return filmConflict("转录或伴随字幕已有后续修改；原分句未被覆盖撤回")
		}
		patch := domain.Row{}
		for _, field := range change.Fields {
			if field == "updated_at" {
				patch[field] = Now()
			} else {
				patch[field] = change.Before[field]
			}
		}
		if e = x.update(change.ResourceType, current, patch); e != nil {
			return e
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1`, v.UndoOriginalCommandID, x.c.CommandID)
	return e
}
