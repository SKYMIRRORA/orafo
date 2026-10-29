package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type runTraceQuerier interface {
	branchQuery
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func tracePrincipal(run Run) data.Principal {
	return data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
}
func traceOmit(out *RunTraceV1, reason string) {
	for _, v := range out.Omissions {
		if v == reason {
			return
		}
	}
	out.Omissions = append(out.Omissions, reason)
}

func traceSource(ctx context.Context, q branchQuery, run Run) (RunTraceSource, error) {
	out := RunTraceSource{Targets: []RunTraceTarget{}}
	var status, role string
	err := q.QueryRow(ctx, `SELECT p.status,m.role FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id AND m.user_id=$3 AND m.disabled_at IS NULL JOIN branches b ON b.id=$4 AND b.project_id=p.id AND b.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2`, run.Scope.ProjectID, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.BranchID).Scan(&status, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, &RuntimeError{"AUTH_REVOKED", "当前身份已不能读取原任务的工程"}
	}
	if err != nil {
		return out, err
	}
	out.ReadOnly = status != "active" || role != "owner" && role != "editor"
	if status != "active" {
		return out, nil
	}
	for _, id := range run.Scope.ObjectIDs {
		var target RunTraceTarget
		err = q.QueryRow(ctx, `SELECT id::text,revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&target.EntityID, &target.Revision)
		if errors.Is(err, pgx.ErrNoRows) {
			out.Targets = []RunTraceTarget{}
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.Targets = append(out.Targets, target)
	}
	out.Available = true
	return out, nil
}

// RunTrace performs a bounded read of original registrations and current usage.
// No status, receipt, history cursor or execution state is written by this read.
func (r *Repository) RunTrace(ctx context.Context, run Run) (RunTraceV1, error) {
	out := RunTraceV1{SchemaVersion: 1, Identity: RunTraceIdentity{run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID, run.Scope.BranchID, run.ID}, Run: RunTraceRun{run.Revision, run.State, run.Modality, run.CreatedAt}, Outputs: []RunTraceOutput{}, Omissions: []string{}}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	// Read the header inside the same snapshot as its references. The HTTP
	// caller's earlier permission read is not a snapshot of current execution.
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, run.ID))
	if err != nil {
		return out, err
	}
	if current.Scope.WorkspaceID != run.Scope.WorkspaceID || current.Scope.ActorID != run.Scope.ActorID || current.Scope.ProjectID != run.Scope.ProjectID || current.Scope.BranchID != run.Scope.BranchID {
		return out, pgx.ErrNoRows
	}
	run = current
	out.Run = RunTraceRun{run.Revision, run.State, run.Modality, run.CreatedAt}
	out.Source, err = traceSource(ctx, tx, run)
	if err != nil {
		return out, err
	}
	if !out.Source.Available {
		traceOmit(&out, "当前来源已删除或工程已归档；原任务记录独立保留，不能据此打开来源。")
		return out, tx.Commit(ctx)
	}
	if run.NodeConversation != nil {
		binding := run.NodeConversation
		c, e := loadNodeConversation(ctx, tx, run.Scope, binding.ThreadID, false)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		if e == nil && !c.Archived && c.SourceAvailable && c.ProjectID == run.Scope.ProjectID && c.BranchID == run.Scope.BranchID && len(run.Scope.ObjectIDs) == 1 && c.TargetObjectID == run.Scope.ObjectIDs[0] {
			var exists bool
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM node_conversation_turns WHERE id=$1 AND conversation_id=$2 AND kind='run' AND run_id=$3)`, binding.TurnID, c.ID, run.ID).Scan(&exists)
			if e != nil {
				return out, e
			}
			if exists {
				out.NodeConversation = &RunTraceConversation{c.ID, binding.TurnID}
			}
		}
		if out.NodeConversation == nil {
			traceOmit(&out, "原会话指针当前不可读取；没有复制或恢复对话正文。")
		}
	}
	out.Production, err = traceProduction(ctx, tx, run)
	if err != nil {
		return out, err
	}
	// Only committed actual-attempt references may nominate original outputs.
	rows, err := tx.Query(ctx, `SELECT operation_id,COALESCE(result->'artifactRefs','[]'::jsonb) FROM runtime_attempts WHERE run_id=$1 AND status='succeeded' ORDER BY step,operation_id`, run.ID)
	if err != nil {
		return out, err
	}
	refOps := map[string][]string{}
	for rows.Next() {
		var op string
		var raw []byte
		if err = rows.Scan(&op, &raw); err != nil {
			break
		}
		var refs []string
		if json.Unmarshal(raw, &refs) != nil {
			traceOmit(&out, "部分原调用产物索引不可核验。")
			continue
		}
		for _, ref := range refs {
			refOps[ref] = append(refOps[ref], op)
		}
	}
	errRows := rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if errRows != nil {
		return out, errRows
	}
	if len(refOps) > 2000 {
		return out, &RuntimeError{"RUN_TRACE_LIMIT", "原任务产物超过本次读取上限；没有返回截断关联"}
	}
	for _, ref := range run.Result.ArtifactRefs {
		if _, ok := refOps[ref]; !ok {
			traceOmit(&out, "部分原任务产物缺少已提交的实际调用登记证明。")
		}
	}
	refs := make([]string, 0, len(refOps))
	for ref := range refOps {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	totalRows := 0
	for _, ref := range refs {
		output, ok, e := traceOutput(ctx, tx, run, ref, refOps[ref])
		if e != nil {
			return out, e
		}
		if !ok {
			traceOmit(&out, "部分产物没有同时通过原调用、原登记事件和当前素材校验；未推断关联。")
			continue
		}
		totalRows, err = traceRowBudget(totalRows, output)
		if err != nil {
			return out, err
		}
		out.Outputs = append(out.Outputs, output)
		if output.Selected && output.Adoption == nil {
			traceOmit(&out, "当前选用状态缺少可核验的原人工采用回执；未推断采用历史。")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	// Do not hold a read transaction while using a pool for the final reply fence.
	return out, traceCurrent(ctx, r.Pool, run, out)
}

func traceProduction(ctx context.Context, tx branchQuery, run Run) (*RunTraceProduction, error) {
	var p RunTraceProduction
	err := tx.QueryRow(ctx, `SELECT id::text,run_id FROM production_plans WHERE run_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID).Scan(&p.PlanID, &p.RunID)
	if err == nil {
		return &p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	err = tx.QueryRow(ctx, `SELECT p.id::text,p.run_id,t.id::text,tr.generation FROM production_task_runs tr JOIN production_tasks t ON t.id=tr.task_id JOIN production_plans p ON p.id=t.plan_id WHERE tr.run_id=$1 AND p.workspace_id=$2 AND p.project_id=$3 AND p.branch_id=$4 AND p.actor_id=$5`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID).Scan(&p.PlanID, &p.RunID, &p.TaskID, &p.Generation)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if run.ProductionTaskID != p.TaskID || run.ProductionGeneration != p.Generation {
		return nil, nil
	}
	if err = productionAuthority(ctx, tx, run.Scope, run.Scope.ActorID, false); err != nil {
		return nil, err
	}
	return &p, nil
}

func traceSinkCommandID(scope Scope, operation string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+scope.WorkspaceID+":"+scope.ProjectID+":"+operation)).String()
}
func traceActualOutput(operation string, attempts []string) bool {
	for _, attempt := range attempts {
		suffix, ok := strings.CutPrefix(operation, attempt+"-output-")
		if !ok {
			continue
		}
		n, e := strconv.Atoi(suffix)
		if e == nil && n >= 0 && n < 2000 && strconv.Itoa(n) == suffix {
			return true
		}
	}
	return false
}

func traceOutput(ctx context.Context, tx pgx.Tx, run Run, ref string, attempts []string) (RunTraceOutput, bool, error) {
	out := RunTraceOutput{Usages: []RunTraceUsage{}}
	kind, id, ok := strings.Cut(ref, ":")
	if !ok || kind != "take" || !personalID(id) {
		return out, false, nil
	}
	var commandID string
	err := tx.QueryRow(ctx, `SELECT id::text FROM commands WHERE type='asset.import' AND workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND payload#>>'{take,id}'=$5`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID, id).Scan(&commandID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	proof, valid, err := data.ReadRunTraceCommandProof(ctx, tx, tracePrincipal(run), run.Scope.ProjectID, run.Scope.BranchID, commandID, "asset.import")
	if err != nil || !valid {
		return out, false, err
	}
	if !traceActualOutput(proof.CorrelationID, attempts) || traceSinkCommandID(run.Scope, proof.CorrelationID) != commandID {
		return out, false, nil
	}
	asset, take := domain.DecodeRow(proof.Payload["asset"]), domain.DecodeRow(proof.Payload["take"])
	assetID := domain.String(asset, "id")
	if domain.String(take, "id") != id || domain.String(take, "asset_id") != assetID || uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":take")).String() != id || uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":asset")).String() != assetID {
		return out, false, nil
	}
	registeredAsset, registeredTake := false, false
	for _, c := range proof.Result.Changes {
		if c.Before != nil || c.After == nil {
			continue
		}
		if c.ResourceType == "asset" && c.ResourceID == assetID && domain.String(c.After, "sha256") == domain.String(asset, "sha256") {
			registeredAsset = true
		}
		if c.ResourceType == "take" && c.ResourceID == id && domain.String(c.After, "asset_id") == assetID && domain.String(c.After, "entity_id") == domain.String(take, "entity_id") {
			registeredTake = true
		}
	}
	if !registeredAsset || !registeredTake {
		return out, false, nil
	}
	var sha string
	err = tx.QueryRow(ctx, `SELECT t.entity_id::text,t.id::text,t.revision,t.asset_id::text,a.sha256,t.selected,t.status FROM takes t JOIN creative_entities e ON e.id=t.entity_id AND e.workspace_id=t.workspace_id AND e.project_id=t.project_id AND e.branch_id=t.branch_id JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4`, id, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&out.EntityID, &out.TakeID, &out.TakeRevision, &out.AssetID, &sha, &out.Selected, &out.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	if out.AssetID != assetID || out.EntityID != domain.String(take, "entity_id") || sha != domain.String(asset, "sha256") || len(sha) != 64 {
		return out, false, nil
	}
	out.SHA256 = sha
	out.Registration = RunTraceCommand{commandID, proof.Result.EventID}
	out.Adoption, err = traceAdoption(ctx, tx, run, out.TakeID)
	if err != nil {
		return out, false, err
	}
	out.Usages, err = traceUsages(ctx, tx, run, out.TakeID)
	return out, err == nil, err
}

func traceAdoption(ctx context.Context, tx pgx.Tx, run Run, take string) (*RunTraceCommand, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM commands WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND type='take.select' AND payload->>'id'=$5 AND undone_by IS NULL ORDER BY (result->>'eventId')::bigint DESC LIMIT 1`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID, take).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p, valid, err := data.ReadRunTraceCommandProof(ctx, tx, tracePrincipal(run), run.Scope.ProjectID, run.Scope.BranchID, id, "take.select")
	if err != nil || !valid {
		return nil, err
	}
	for _, c := range p.Result.Changes {
		if c.ResourceType == "take" && c.ResourceID == take && c.After != nil && c.After["selected"] == true && c.After["status"] == "accepted" {
			return &RunTraceCommand{id, p.Result.EventID}, nil
		}
	}
	return nil, nil
}

func traceUsages(ctx context.Context, tx runTraceQuerier, run Run, take string) ([]RunTraceUsage, error) {
	out := []RunTraceUsage{}
	rows, err := tx.Query(ctx, `SELECT c.id::text,c.revision,c.entity_id::text,c.take_id::text,c.track_id::text,c.kind,c.start_tick,c.source_in_tick,c.duration_tick,c.timebase,c.source_timebase,c.playback_rate FROM clips c JOIN tracks t ON t.id=c.track_id AND t.workspace_id=c.workspace_id AND t.project_id=c.project_id AND t.branch_id=c.branch_id AND t.timeline_id=c.timeline_id JOIN creative_entities e ON e.id=c.entity_id AND e.workspace_id=c.workspace_id AND e.project_id=c.project_id AND e.branch_id=c.branch_id WHERE c.workspace_id=$1 AND c.project_id=$2 AND c.branch_id=$3 AND c.take_id=$4 AND c.kind='media' ORDER BY c.start_tick,c.id`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, take)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var u RunTraceUsage
		var raw []byte
		if err = rows.Scan(&u.UsageID, &u.Revision, &u.TargetEntityID, &u.TakeID, &u.TrackID, &u.Kind, &u.StartTick, &u.SourceInTick, &u.DurationTick, &u.Timebase, &u.SourceTimebase, &raw); err != nil {
			return out, err
		}
		if json.Unmarshal(raw, &u.PlaybackRate) != nil || u.Timebase != 1000 || u.SourceTimebase != 1000 || u.PlaybackRate.Numerator <= 0 || u.PlaybackRate.Denominator <= 0 {
			return out, &RuntimeError{"RUN_TRACE_USAGE_INVALID", "当前片段时间源不可核验；没有返回猜测映射"}
		}
		out = append(out, u)
		if len(out) > 2000 {
			return nil, &RuntimeError{"RUN_TRACE_LIMIT", "当前使用片段超过本次读取上限；没有截断关联"}
		}
	}
	return out, rows.Err()
}

// This final non-locking reply fence runs after releasing the snapshot's pool
// connection. Any changed pointer is refused, never refreshed piecemeal into a
// mixed response. The caller can explicitly GET the same original Run again.
func traceCurrent(ctx context.Context, q runTraceQuerier, run Run, out RunTraceV1) error {
	changed := func() error {
		return &RuntimeError{"RUN_TRACE_CONFLICT", "来源或当前位置在读取期间已改变；请只重新读取同一个原任务。"}
	}
	var header RunTraceRun
	err := q.QueryRow(ctx, `SELECT revision,state,COALESCE(data->>'modality',''),created_at FROM runtime_runs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4 AND data#>>'{scope,branchId}'=$5`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, run.Scope.BranchID).Scan(&header.Revision, &header.State, &header.Modality, &header.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return changed()
	}
	if err != nil {
		return err
	}
	if !traceSameHeader(header, out.Run) {
		return changed()
	}
	source, err := traceSource(ctx, q, run)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(source, out.Source) {
		return changed()
	}
	if link := out.NodeConversation; link != nil {
		c, err := loadNodeConversation(ctx, q, run.Scope, link.ThreadID, false)
		if errors.Is(err, pgx.ErrNoRows) {
			return changed()
		}
		if err != nil {
			return err
		}
		if c.Archived || !c.SourceAvailable || c.ProjectID != run.Scope.ProjectID || c.BranchID != run.Scope.BranchID || len(run.Scope.ObjectIDs) != 1 || c.TargetObjectID != run.Scope.ObjectIDs[0] {
			return changed()
		}
		var exists bool
		if err = q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM node_conversation_turns WHERE id=$1 AND conversation_id=$2 AND kind='run' AND run_id=$3)`, link.TurnID, link.ThreadID, run.ID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return changed()
		}
	}
	if out.Production != nil {
		current, err := traceProduction(ctx, q, run)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, out.Production) {
			return changed()
		}
	}
	for _, output := range out.Outputs {
		var same bool
		err = q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes t JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id JOIN creative_entities e ON e.id=t.entity_id AND e.workspace_id=t.workspace_id AND e.project_id=t.project_id AND e.branch_id=t.branch_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id=$5 AND t.revision=$6 AND t.asset_id=$7 AND a.sha256=$8 AND t.selected=$9 AND t.status=$10)`, output.TakeID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, output.EntityID, output.TakeRevision, output.AssetID, output.SHA256, output.Selected, output.Status).Scan(&same)
		if err != nil {
			return err
		}
		if !same {
			return changed()
		}
		usages, err := traceUsages(ctx, q, run, output.TakeID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(usages, output.Usages) {
			return changed()
		}
	}
	return nil
}

func traceSameHeader(a, b RunTraceRun) bool {
	return a.Revision == b.Revision && a.State == b.State && a.Modality == b.Modality && a.CreatedAt.Equal(b.CreatedAt)
}

func traceRowBudget(total int, output RunTraceOutput) (int, error) {
	// One budget covers the entire response, not a separate allowance per Take.
	if total < 0 || len(output.Usages) > 4999 || total > 5000-1-len(output.Usages) {
		return total, &RuntimeError{"RUN_TRACE_LIMIT", "原任务关联超过本次总读取上限；没有返回截断关联。"}
	}
	return total + 1 + len(output.Usages), nil
}
