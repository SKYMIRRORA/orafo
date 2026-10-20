package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
	"time"
)

func checkStoryStructureTx(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.StoryMethodActionIdentityV1) (domain.StoryMethodStructureCheckV1, domain.StoryMethodSourceSnapshotV1, error) {
	out := domain.StoryMethodStructureCheckV1{SchemaVersion: 1, Kind: "story-method-structure-check", Action: a, Scope: storySourceIdentity(p, project, a.BranchID), OrderedShotIDs: []string{}, RequirementIDs: []string{}, Blockers: []domain.StoryMethodSourceIssueV1{}}
	source, e := storyStepSource(ctx, tx, p, project, a, domain.StoryMethodDerivedID(a.MessageID, "check", "structure"))
	if e != nil {
		return out, source, e
	}
	out.SourceDigest = a.SourceDigest
	out.ScriptDocumentID = source.Source.ScriptDocumentID
	out.ScriptRevision = source.Source.ScriptRevision
	for _, shot := range source.OrderedShots {
		out.OrderedShotIDs = append(out.OrderedShotIDs, shot.Entity.ID)
	}
	for _, r := range source.Document.Requirements {
		if r.Disposition == "active" {
			out.RequirementIDs = append(out.RequirementIDs, r.ID)
		}
	}
	for _, issue := range source.MissingItems {
		if issue.BlocksShotWork {
			out.Blockers = append(out.Blockers, issue)
		}
	}
	if len(out.OrderedShotIDs) < 1 || len(out.OrderedShotIDs) > 36 {
		out.Blockers = append(out.Blockers, domain.StoryMethodSourceIssueV1{Code: "shot_count_invalid", Message: "请明确1至36个真实镜头及其原文映射", BlocksShotWork: true})
	}
	if len(out.RequirementIDs) == 0 {
		out.Blockers = append(out.Blockers, domain.StoryMethodSourceIssueV1{Code: "requirements_missing", Message: "请明确保留的剧情要求与原文区间", BlocksShotWork: true})
	}
	out.Ready = source.ReadyForShotWork && len(out.Blockers) == 0
	out.Digest = Hash(string(marshalJSON(out)))
	return out, source, nil
}
func (s *Store) CheckStoryMethodStructure(ctx context.Context, p Principal, project string, a domain.StoryMethodActionIdentityV1) (domain.StoryMethodStructureCheckV1, error) {
	var out domain.StoryMethodStructureCheckV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockStoryActionParent(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	out, _, e = checkStoryStructureTx(ctx, tx, p, project, a)
	return out, e
}
func storyReviewCanonical(scope domain.StoryMethodSourceScopeV1, r domain.StoryMethodStageReviewV1) (string, string) {
	raw := marshalJSON(struct {
		Scope   domain.StoryMethodSourceScopeV1 `json:"scope"`
		Request domain.StoryMethodStageReviewV1 `json:"request"`
	}{scope, r})
	return string(raw), Hash(string(raw))
}
func scanStoryReview(row pgx.Row) (domain.StoryMethodStageReviewReceiptV1, error) {
	var out domain.StoryMethodStageReviewReceiptV1
	var raw []byte
	var id, parent, actor, canonical, hash, state string
	var at time.Time
	var applied *time.Time
	if e := row.Scan(&id, &parent, &actor, &canonical, &hash, &state, &raw, &at, &applied); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "accept-stage" || out.State != "applied" || state != "applied" || out.Request == nil || out.Scope.ActorID != actor || out.MessageID != id || out.InvocationID != parent || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || applied == nil || !out.RecordedAt.Equal(*applied) || out.Check == nil || !out.Check.Ready || !domain.ValidProjectRecipeID(out.ResultID) {
		return out, storyActionConflict("原阶段确认记录不完整")
	}
	c, h := storyReviewCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash || out.CanonicalRequest != canonical || out.RequestHash != hash || out.Request.Action.MessageID != id || out.Request.Action.InvocationID != parent || out.Request.CheckerDigest != out.Check.Digest || strings.TrimSpace(out.Request.Reason) == "" {
		return out, storyActionConflict("原阶段确认身份或内容不一致")
	}
	check := *out.Check
	check.Digest = ""
	if Hash(string(marshalJSON(check))) != out.Check.Digest {
		return out, storyActionConflict("原阶段核验摘要不一致")
	}
	return out, nil
}
func (s *Store) StoryMethodStageReviewReceipt(ctx context.Context, p Principal, project, branch, parent, id string) (domain.StoryMethodStageReviewReceiptV1, error) {
	out := domain.StoryMethodStageReviewReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "accept-stage", State: "not_found", Scope: storySourceIdentity(p, project, branch), MessageID: id, InvocationID: parent}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	v, e := scanStoryReview(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, domain.E("not_found", "此身份不能读取原阶段确认")
	}
	return v, nil
}
func (s *Store) AcceptStoryMethodStructure(ctx context.Context, p Principal, project string, in domain.StoryMethodStageReviewV1) (domain.StoryMethodStageReviewReceiptV1, error) {
	var out domain.StoryMethodStageReviewReceiptV1
	a := in.Action
	if e := a.Validate(); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.CheckerDigest) || strings.TrimSpace(in.Reason) == "" || len([]rune(in.Reason)) > 4000 {
		return out, domain.E("story_method_action_invalid", "请核对剧本结构并明确确认理由")
	}
	scope := storySourceIdentity(p, project, a.BranchID)
	canonical, hash := storyReviewCanonical(scope, in)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockStoryActionParent(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	old, e := scanStoryReview(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "同一确认身份须保留原内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	check, source, e := checkStoryStructureTx(ctx, tx, p, project, a)
	if e != nil {
		return out, e
	}
	if !check.Ready || check.Digest != in.CheckerDigest {
		return out, storyActionConflict("剧本结构仍有缺项或核对内容已经变化")
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT input FROM story_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&raw); e != nil {
		return out, e
	}
	var input domain.StoryMethodInputV1
	if e = json.Unmarshal(raw, &input); e != nil {
		return out, e
	}
	// Expand only from the verified current source. Initial admission/input stays immutable.
	expansion, e := domain.ExpandStoryMethodCurrentSourceV1(a.InvocationID, input, source)
	if e != nil {
		return out, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	// Match the JSON receipt representation independently of process time.Local.
	at = at.UTC()
	resultID := domain.StoryMethodDerivedID(a.MessageID, "review", "structure")
	out = domain.StoryMethodStageReviewReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "accept-stage", State: "applied", Scope: scope, MessageID: a.MessageID, InvocationID: a.InvocationID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Check: &check, ResultID: resultID, Code: "STORY_METHOD_STAGE_ACCEPTED", Message: "剧本结构已确认；方向、媒体、剪辑与交付仍需分别完成", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,received_at,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7,$7)`, a.MessageID, a.InvocationID, p.UserID, canonical, hash, marshalJSON(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_results(id,invocation_id,group_id,item_id,generation,action_id,actor_id,checker_digest,proof,reason,accepted_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, resultID, a.InvocationID, a.GroupID, a.ItemID, a.Generation, a.MessageID, p.UserID, check.Digest, marshalJSON(check), in.Reason, at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='accepted',selected_result_id=$2,revision=revision+1 WHERE id=$1`, a.ItemID, resultID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state='accepted',accepted_result_id=$2,revision=revision+1,blockers='[]' WHERE id=$1`, a.GroupID, resultID); e != nil {
		return out, e
	}
	if e = replaceUnstartedStoryItems(ctx, tx, a.InvocationID, expansion); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func replaceUnstartedStoryItems(ctx context.Context, tx pgx.Tx, id string, expansion domain.StoryMethodExpansionV1) error {
	for _, group := range expansion.Groups {
		if group.Key == "structure" {
			continue
		}
		var state string
		var used bool
		if e := tx.QueryRow(ctx, `SELECT g.state,EXISTS(SELECT 1 FROM story_method_operations o JOIN story_method_items i ON i.id=o.item_id WHERE i.group_id=g.id) OR EXISTS(SELECT 1 FROM story_method_results r WHERE r.group_id=g.id) FROM story_method_groups g WHERE id=$1 AND invocation_id=$2`, group.ID, id).Scan(&state, &used); e != nil {
			return e
		}
		if state != "blocked" || used {
			return storyActionConflict("后续阶段已有实际操作，不能重新建立条目")
		}
		if _, e := tx.Exec(ctx, `DELETE FROM story_method_item_generations WHERE item_id IN(SELECT id FROM story_method_items WHERE group_id=$1)`, group.ID); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `DELETE FROM story_method_items WHERE group_id=$1`, group.ID); e != nil {
			return e
		}
		for i, item := range group.Items {
			var entity any
			if item.EntityID != "" {
				entity = item.EntityID
			}
			if _, e := tx.Exec(ctx, `INSERT INTO story_method_items(id,invocation_id,group_id,item_key,ordinal,kind,entity_id,requirement_ids,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'waiting_input')`, item.ID, id, group.ID, item.Key, i, item.Kind, entity, marshalJSON(item.RequirementIDs)); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest) VALUES($1,1,$2)`, item.ID, expansion.SourceDigest); e != nil {
				return e
			}
		}
		next := "blocked"
		if group.Key == "direction" {
			next = "waiting_input"
		}
		if _, e := tx.Exec(ctx, `UPDATE story_method_groups SET state=$2,blockers=$3,revision=revision+1 WHERE id=$1`, group.ID, next, marshalJSON(group.Blockers)); e != nil {
			return e
		}
	}
	return nil
}
