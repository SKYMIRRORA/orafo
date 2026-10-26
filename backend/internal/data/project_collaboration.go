package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// The caller provides a resolver for the original execution system, never a
// second task state machine. Empty bindingActorID means a new author-only bind;
// a nonempty actor is supplied only from an already persisted scoped binding.
type TeamExecutionResolver func(context.Context, pgx.Tx, Principal, string, string, domain.TeamExecutionRef, string) (domain.TeamExecutionSummary, error)

type teamProjectionKey struct{}
type teamProjection struct {
	memo   map[string]domain.TeamItem
	visits int
}

func teamProjectionContext(ctx context.Context) context.Context {
	if _, ok := ctx.Value(teamProjectionKey{}).(*teamProjection); ok {
		return ctx
	}
	return context.WithValue(ctx, teamProjectionKey{}, &teamProjection{memo: map[string]domain.TeamItem{}})
}

func init() {
	tableNames["teamItem"] = "project_team_items"
	tableNames["teamSubmission"] = "project_team_submissions"
	tableNames["teamExecution"] = "project_team_execution_bindings"
}

func teamJSON(v any) []byte     { b, _ := json.Marshal(v); return b }
func teamDecode[T any](v any) T { var out T; _ = json.Unmarshal(teamJSON(v), &out); return out }
func teamResolver(rr []TeamExecutionResolver) TeamExecutionResolver {
	if len(rr) > 0 {
		return rr[0]
	}
	return nil
}

func teamAccess(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, write bool) (domain.Row, Principal, error) {
	if !domain.ValidID(project) || branch != "" && !domain.ValidID(branch) {
		return nil, p, domain.E("invalid_argument", "项目或分支身份无效")
	}
	var raw []byte
	suffix := ""
	if write {
		suffix = " FOR UPDATE"
	}
	if e := tx.QueryRow(ctx, `SELECT to_jsonb(p) FROM projects p WHERE id=$1 AND workspace_id=$2`+suffix, project, p.WorkspaceID).Scan(&raw); e != nil {
		return nil, p, domain.E("not_found", "项目不存在或无权访问")
	}
	row := domain.Row{}
	_ = json.Unmarshal(raw, &row)
	memberSuffix := ""
	if write {
		memberSuffix = " FOR SHARE"
	}
	if e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`+memberSuffix, p.WorkspaceID, p.UserID).Scan(&p.Role); e != nil {
		return nil, p, domain.E("forbidden", "当前成员访问权限已撤销")
	}
	if branch == "" {
		branch = domain.String(row, "branch_id")
	}
	if _, e := branchRow(ctx, tx, project, branch); e != nil {
		return nil, p, e
	}
	if write && domain.String(row, "status") == "archived" {
		return nil, p, domain.E("project_archived", "项目已归档，请先恢复再处理事项")
	}
	if write && p.TokenScope == "read" {
		return nil, p, domain.E("forbidden", "只读凭据不能处理协作事项")
	}
	return row, p, nil
}

func teamRefRow(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, ref domain.TeamRef) (domain.Row, error) {
	tables := map[string]string{"entity": "creative_entities", "scriptDocument": "script_documents", "take": "takes", "asset": "assets", "clip": "clips"}
	table, ok := tables[ref.Kind]
	if !ok {
		return nil, domain.E("invalid_argument", "尚未接通此类成果")
	}
	row, e := one(ctx, tx, table, ref.ID, project, false)
	if e != nil {
		return nil, e
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "branch_id") != "" && domain.String(row, "branch_id") != branch {
		return nil, domain.E("scope_mismatch", "成果不属于当前工程和分支")
	}
	rev := int64(domain.Number(row, "revision"))
	if ref.Kind == "asset" {
		rev = 1
	}
	if rev != ref.Revision || ref.SHA256 != "" && ref.SHA256 != domain.String(row, "sha256") {
		return nil, domain.E("revision_conflict", "固定成果或输入已变化，请核对真实版本")
	}
	return row, nil
}
func teamCheckRefs(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, refs []domain.TeamRef) error {
	seen := map[string]bool{}
	for _, ref := range refs {
		key := ref.Kind + ":" + ref.ID
		if seen[key] {
			return domain.E("invalid_argument", "成果引用不能重复")
		}
		seen[key] = true
		if _, e := teamRefRow(ctx, tx, p, project, branch, ref); e != nil {
			return e
		}
	}
	return nil
}

// A submission may advance the object it actually produces. Other frozen input
// objects must still match. Merely naming an unrelated project asset cannot
// complete a writing or shot assignment.
func teamSubmissionScope(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, targets, refs []domain.TeamRef) error {
	matched := false
	matchedRefs := map[string]bool{}
	for _, target := range targets {
		direct := false
		targetMatched := false
		for _, ref := range refs {
			if target.Kind == ref.Kind && target.ID == ref.ID {
				direct = true
				targetMatched = true
				matched = true
				matchedRefs[ref.Kind+":"+ref.ID] = true
			}
			if ref.Kind != "take" && ref.Kind != "asset" {
				continue
			}
			var linked bool
			query := `SELECT EXISTS(SELECT 1 FROM takes t WHERE t.project_id=$1 AND t.branch_id=$2 AND `
			if ref.Kind == "take" {
				query += `t.id=$3 AND `
			} else {
				query += `t.asset_id=$3 AND `
			}
			if target.Kind == "entity" {
				query += `t.entity_id=$4)`
			} else if target.Kind == "clip" {
				query += `t.entity_id=(SELECT entity_id FROM clips WHERE id=$4 AND project_id=$1 AND branch_id=$2))`
			} else {
				continue
			}
			if e := tx.QueryRow(ctx, query, project, branch, ref.ID, target.ID).Scan(&linked); e != nil {
				return e
			}
			matched = matched || linked
			if linked {
				targetMatched = true
				matchedRefs[ref.Kind+":"+ref.ID] = true
			}
		}
		if !targetMatched {
			return domain.E("scope_mismatch", "每个事项目标都须有对应的固定成果；只读输入请作为保护范围")
		}
		if !direct {
			if _, e := teamRefRow(ctx, tx, p, project, branch, target); e != nil {
				return e
			}
		}
	}
	if !matched {
		return domain.E("scope_mismatch", "提交成果不对应事项的固定目标")
	}
	for _, ref := range refs {
		if !matchedRefs[ref.Kind+":"+ref.ID] {
			return domain.E("scope_mismatch", "每份提交成果都须对应事项的固定目标")
		}
	}
	return nil
}
func teamActiveMember(ctx context.Context, tx pgx.Tx, workspace, user string, editor bool) error {
	var role string
	if e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, workspace, user).Scan(&role); e != nil {
		return domain.E("forbidden", "事项成员已停用或不属于当前工作室")
	}
	if editor && !editRole(role) || !editor && role == "viewer" {
		return domain.E("forbidden", "此成员当前没有所需制作或审核权限")
	}
	return nil
}

// Freeze only source identities and use-record revisions, never source notes.
// Unknown permissions remain subject to the original production/delivery gates;
// explicit expiry or a changed source invalidates the old team review.
func teamUseBasis(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, refs []domain.TeamRef) (map[string]string, error) {
	assets := map[string]domain.Row{}
	for _, ref := range refs {
		query := ""
		switch ref.Kind {
		case "asset":
			query = `SELECT to_jsonb(a) FROM assets a WHERE a.id=$1 AND a.project_id=$2`
		case "take":
			query = `SELECT to_jsonb(a) FROM assets a JOIN takes t ON t.asset_id=a.id WHERE t.id=$1 AND t.project_id=$2 AND t.branch_id=$3`
		case "clip":
			query = `SELECT to_jsonb(a) FROM assets a JOIN takes t ON t.asset_id=a.id JOIN clips c ON c.take_id=t.id WHERE c.id=$1 AND c.project_id=$2 AND c.branch_id=$3`
		case "entity":
			query = `SELECT to_jsonb(a) FROM assets a JOIN takes t ON t.asset_id=a.id WHERE t.entity_id=$1 AND t.project_id=$2 AND t.branch_id=$3 AND t.selected`
		default:
			continue
		}
		args := []any{ref.ID, project}
		if ref.Kind != "asset" {
			args = append(args, branch)
		}
		rr, e := rows(ctx, tx, query, args...)
		if e != nil {
			return nil, e
		}
		for _, r := range rr {
			assets[domain.String(r, "id")] = r
		}
	}
	identities := []domain.AssetUseIdentity{}
	for _, a := range assets {
		identities = append(identities, domain.AssetUseIdentity{AssetID: domain.String(a, "id"), SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))})
	}
	records, e := LoadAssetUseRecords(ctx, tx, p, project, identities, false)
	if e != nil {
		return nil, e
	}
	now, e := AssetUseDatabaseTime(ctx, tx)
	if e != nil {
		return nil, e
	}
	basis := map[string]string{}
	for _, r := range records {
		for _, finding := range domain.EvaluateAssetUse(r, domain.AssetUseContext{Purpose: "unspecified", Commercial: "unspecified"}, false, now).Findings {
			if finding.Status == "expired" || finding.Status == "not_yet_valid" || finding.Status == "unavailable" {
				return nil, domain.E("asset_use_unavailable", "固定成果的来源期限或使用记录已失效")
			}
		}
		basis[r.AssetID] = Hash(string(teamJSON(domain.Row{"id": r.ID, "revision": r.Revision, "sha256": r.SHA256, "size": r.Size, "valuesDigest": r.ValuesDigest, "sourceAudit": r.SourceAudit, "importedPending": r.ImportedPending})))
	}
	return basis, nil
}
func teamCanArrange(p Principal, project domain.Row, assignee string) bool {
	lead := domain.String(project, "lead_user_id")
	return p.Role == "owner" || p.Role == "editor" && (lead == p.UserID || lead == "" && assignee == p.UserID)
}

func teamExecutionMatches(ctx context.Context, tx pgx.Tx, p Principal, project, branch, target string, refs []domain.TeamRef) (bool, error) {
	if !domain.ValidID(target) {
		return false, nil
	}
	for _, ref := range refs {
		if ref.Kind == "entity" && ref.ID == target {
			return true, nil
		}
		if ref.Kind == "scriptDocument" || ref.Kind == "take" || ref.Kind == "clip" {
			r, e := teamRefRow(ctx, tx, p, project, branch, ref)
			if e != nil {
				return false, e
			}
			if domain.String(r, "entity_id") == target {
				return true, nil
			}
		}
		if ref.Kind == "asset" {
			var linked bool
			if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes WHERE project_id=$1 AND branch_id=$2 AND asset_id=$3 AND entity_id=$4)`, project, branch, ref.ID, target).Scan(&linked); e != nil {
				return false, e
			}
			if linked {
				return true, nil
			}
		}
	}
	return false, nil
}
func teamItemRow(ctx context.Context, tx pgx.Tx, project, branch, id string) (domain.Row, error) {
	r, e := one(ctx, tx, "project_team_items", id, project, false)
	if e != nil {
		return nil, e
	}
	if domain.String(r, "branch_id") != branch {
		return nil, domain.E("scope_mismatch", "事项不属于当前分支")
	}
	return r, nil
}

func (s *Store) ProjectTeam(ctx context.Context, p Principal, project, branch string, resolvers ...TeamExecutionResolver) (domain.TeamSnapshot, error) {
	ctx, cancel := context.WithTimeout(teamProjectionContext(ctx), 15*time.Second)
	defer cancel()
	v := domain.TeamSnapshot{ProjectID: project, BranchID: branch, Items: []domain.TeamItem{}, Members: []domain.TeamMember{}, Coverage: domain.TeamCoverage{Limit: 200}, SharingBoundary: "当前工作室有效成员可见；分工不授予额外权限，私人会话与原作者限定执行详情不共享。"}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return v, e
	}
	defer tx.Rollback(ctx)
	projectRow, p, e := teamAccess(ctx, tx, p, project, branch, false)
	if e != nil {
		return v, e
	}
	if branch == "" {
		branch = domain.String(projectRow, "branch_id")
	}
	v.BranchID = branch
	memberRows, e := rows(ctx, tx, `SELECT jsonb_build_object('id',u.id,'name',u.name,'role',m.role) FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=$1 AND m.disabled_at IS NULL ORDER BY u.name,u.id`, p.WorkspaceID)
	if e != nil {
		return v, e
	}
	for _, m := range memberRows {
		v.Members = append(v.Members, teamDecode[domain.TeamMember](m))
	}
	itemRows, e := rows(ctx, tx, `SELECT to_jsonb(i) FROM project_team_items i WHERE project_id=$1 AND branch_id=$2 ORDER BY created_at DESC,id LIMIT 201`, project, branch)
	if e != nil {
		return v, e
	}
	if len(itemRows) > 200 {
		v.Coverage.Truncated = true
		itemRows = itemRows[:200]
	}
	for _, r := range itemRows {
		item, err := teamItemView(ctx, tx, p, projectRow, r, teamResolver(resolvers), map[string]bool{})
		if err != nil {
			return v, err
		}
		v.Items = append(v.Items, item)
	}
	v.Coverage.Returned = len(v.Items)
	return v, tx.Commit(ctx)
}

func teamItemView(ctx context.Context, tx pgx.Tx, p Principal, project, r domain.Row, resolve TeamExecutionResolver, seen map[string]bool) (domain.TeamItem, error) {
	ctx = teamProjectionContext(ctx)
	projection := ctx.Value(teamProjectionKey{}).(*teamProjection)
	cacheKey := domain.String(r, "id") + ":" + string(teamJSON(r["revision"]))
	if resolve != nil {
		cacheKey += ":execution"
	}
	if cached, ok := projection.memo[cacheKey]; ok {
		return cached, nil
	}
	projection.visits++
	if projection.visits > 1000 {
		return domain.TeamItem{}, domain.E("team_projection_limit", "本次事项依赖超过读取预算，请缩小范围后核对")
	}
	v := domain.TeamItem{ID: domain.String(r, "id"), Revision: int64(domain.Number(r, "revision")), Cycle: int64(domain.Number(r, "cycle")), Title: domain.String(r, "title"), Goal: domain.String(r, "goal"), CreatedBy: domain.String(r, "created_by"), AssigneeID: domain.String(r, "assignee_id"), ReviewerIDs: teamDecode[[]string](r["reviewer_ids"]), Targets: teamDecode[[]domain.TeamRef](r["targets"]), Protected: teamDecode[[]domain.TeamRef](r["protected"]), DependsOn: teamDecode[[]string](r["depends_on"]), DueDate: domain.String(r, "due_date"), Completion: domain.String(r, "completion"), Acceptance: domain.String(r, "acceptance"), Cancelled: r["cancelled"] == true, State: "pending", Executions: []domain.TeamExecutionSummary{}}
	if v.ReviewerIDs == nil {
		v.ReviewerIDs = []string{}
	}
	if v.Targets == nil {
		v.Targets = []domain.TeamRef{}
	}
	if v.Protected == nil {
		v.Protected = []domain.TeamRef{}
	}
	if v.DependsOn == nil {
		v.DependsOn = []string{}
	}
	branch := domain.String(r, "branch_id")
	projectID := domain.String(r, "project_id")
	blocked := func(reason string) {
		if v.BlockedReason == "" {
			v.BlockedReason = reason
		}
	}
	if seen[v.ID] || len(seen) > 30 {
		v.State = "blocked"
		v.BlockedReason = "事项依赖存在循环或过深"
		return v, nil
	}
	seen[v.ID] = true
	defer delete(seen, v.ID)
	if v.Cycle != lifecycleManagement(project).Cycle {
		blocked("事项属于原制作周期，请重新安排当前周期")
	}
	if domain.String(project, "status") == "archived" {
		blocked("项目已归档")
	}
	// Read paths do not lock membership rows or publish any new work.
	var active bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL AND role IN ('owner','editor'))`, p.WorkspaceID, v.AssigneeID).Scan(&active); e != nil {
		return v, e
	}
	if !active {
		blocked("执行人的制作权限已失效，请重新安排")
	}
	if e := teamCheckRefs(ctx, tx, p, projectID, branch, v.Protected); e != nil {
		blocked("保护对象已变化，请核对范围后重新安排")
	}
	if id := domain.String(r, "latest_submission_id"); id != "" {
		sub, e := one(ctx, tx, "project_team_submissions", id, projectID, false)
		if e != nil {
			return v, e
		}
		sv := &domain.TeamSubmission{ID: id, SubmittedBy: domain.String(sub, "submitted_by"), Refs: teamDecode[[]domain.TeamRef](sub["refs"]), Note: domain.String(sub, "note"), RoundID: domain.String(sub, "round_id"), Decisions: []domain.TeamDecision{}, UsageIDs: []string{}, Current: true}
		round, e := one(ctx, tx, "review_rounds", sv.RoundID, projectID, false)
		if e != nil {
			return v, e
		}
		if domain.String(round, "purpose") != "assignment" || domain.String(domain.DecodeRow(round["scope"]), "itemId") != v.ID {
			return v, domain.E("invalid_reference", "事项审核范围无法核对")
		}
		sv.ReviewStatus = domain.String(round, "status")
		if e = teamCheckRefs(ctx, tx, p, projectID, branch, sv.Refs); e != nil {
			sv.Current = false
			blocked("已提交成果的版本或来源已变化，请重新提交")
		}
		basis, basisErr := teamUseBasis(ctx, tx, p, projectID, branch, append(append([]domain.TeamRef{}, sv.Refs...), v.Protected...))
		if basisErr != nil || string(teamJSON(basis)) != string(teamJSON(teamDecode[map[string]string](sub["use_basis"]))) {
			sv.Current = false
			blocked("成果来源或使用条件已变化，请重新核对并提交")
		}
		decisions, e := rows(ctx, tx, `SELECT jsonb_build_object('reviewerId',reviewer_id,'decision',decision) FROM review_decisions WHERE round_id=$1 ORDER BY reviewer_id`, sv.RoundID)
		if e != nil {
			return v, e
		}
		for _, d := range decisions {
			sv.Decisions = append(sv.Decisions, teamDecode[domain.TeamDecision](d))
		}
		for _, reviewer := range v.ReviewerIDs {
			var ok bool
			if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL AND role IN ('owner','editor','reviewer'))`, p.WorkspaceID, reviewer).Scan(&ok); e != nil {
				return v, e
			}
			if !ok {
				sv.Current = false
				blocked("指定审核人的权限已失效，请重新安排")
			}
		}
		mediaCount, usedMedia := 0, 0
		usedTargets := map[string]bool{}
		for _, ref := range sv.Refs {
			if ref.Kind != "take" && ref.Kind != "asset" {
				continue
			}
			mediaCount++
			thisUsed := false
			for _, target := range v.Targets {
				var uses []domain.Row
				query := `SELECT jsonb_build_object('id',c.id) FROM clips c JOIN takes t ON t.id=c.take_id WHERE c.project_id=$1 AND c.branch_id=$2 AND `
				args := []any{projectID, branch, ref.ID, target.ID}
				if ref.Kind == "take" {
					query += `t.id=$3 AND `
				} else {
					query += `t.asset_id=$3 AND `
				}
				if target.Kind == "clip" {
					query += `c.id=$4`
				} else if target.Kind == "entity" {
					query += `c.entity_id=$4`
				} else {
					continue
				}
				uses, e = rows(ctx, tx, query, args...)
				if e != nil {
					return v, e
				}
				for _, use := range uses {
					thisUsed = true
					usedTargets[target.Kind+":"+target.ID] = true
					sv.UsageIDs = append(sv.UsageIDs, domain.String(use, "id"))
				}
			}
			if thisUsed {
				usedMedia++
			}
		}
		sv.Used = mediaCount > 0 && mediaCount == usedMedia
		for _, target := range v.Targets {
			if (target.Kind == "entity" || target.Kind == "clip") && !usedTargets[target.Kind+":"+target.ID] {
				sv.Used = false
			}
			produced := false
			for _, ref := range sv.Refs {
				produced = produced || ref.Kind == target.Kind && ref.ID == target.ID
			}
			if !produced && !usedTargets[target.Kind+":"+target.ID] {
				if _, err := teamRefRow(ctx, tx, p, projectID, branch, target); err != nil {
					sv.Current = false
					blocked("未产出的冻结输入已变化，请重新核对事项")
				}
			}
		}
		v.Submission = sv
	} else if e := teamCheckRefs(ctx, tx, p, projectID, branch, v.Targets); e != nil {
		blocked("输入对象已变化，请重新安排或明确提交当前成果")
	}
	for _, depID := range v.DependsOn {
		dep, e := teamItemRow(ctx, tx, projectID, branch, depID)
		if e != nil {
			blocked("依赖事项不可用")
			continue
		}
		dv, e := teamItemView(ctx, tx, p, project, dep, nil, seen)
		if e != nil {
			return v, e
		}
		if dv.State != "completed" {
			blocked("依赖事项尚未完成")
		}
	}
	bindings, e := rows(ctx, tx, `SELECT to_jsonb(b) FROM project_team_execution_bindings b WHERE item_id=$1 AND assignment_revision=$2 ORDER BY created_at,id LIMIT 100`, v.ID, int64(domain.Number(r, "allocation_revision")))
	if e != nil {
		return v, e
	}
	for _, b := range bindings {
		ref := domain.TeamExecutionRef{PlanID: domain.String(b, "plan_id"), TaskID: domain.String(b, "task_id"), Generation: int(domain.Number(b, "generation"))}
		summary := domain.TeamExecutionSummary{TeamExecutionRef: ref, ActorID: domain.String(b, "actor_id"), Available: false}
		if resolve != nil {
			summary, e = resolve(ctx, tx, p, projectID, branch, ref, summary.ActorID)
			if e != nil {
				return v, e
			}
			if summary.Available {
				matched, err := teamExecutionMatches(ctx, tx, p, projectID, branch, summary.TargetObjectID, v.Targets)
				if err != nil || !matched {
					summary = domain.TeamExecutionSummary{TeamExecutionRef: ref, ActorID: domain.String(b, "actor_id"), Available: false}
				}
			}
		}
		v.Executions = append(v.Executions, summary)
	}
	switch {
	case v.Cancelled:
		v.State = "cancelled"
	case v.BlockedReason != "":
		v.State = "blocked"
	case v.Submission != nil:
		if v.Submission.ReviewStatus == "changes_requested" {
			v.State = "changes_requested"
		} else if v.Submission.ReviewStatus != "approved" {
			v.State = "review"
		} else if v.Completion == "used" && !v.Submission.Used {
			v.State = "awaiting_use"
		} else {
			v.State = "completed"
		}
	case v.Acceptance == "accepted":
		v.State = "accepted"
	case v.Acceptance == "declined":
		v.State = "declined"
	}
	projection.memo[cacheKey] = v
	return v, nil
}

func (s *Store) TeamCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.TeamReceipt, error) {
	var out domain.TeamReceipt
	if !domain.ValidID(id) || !domain.ValidID(branch) {
		return out, domain.E("invalid_argument", "原命令或分支身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = teamAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type LIKE 'project.team.%'`, id, p.WorkspaceID, project, branch, p.UserID).Scan(&raw); e != nil {
		return out, domain.E("not_found", "未查到当前身份的原事项回执，请保留原请求核对")
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	out.Replayed = true
	return out, tx.Commit(ctx)
}

func (s *Store) ExecuteTeamCommand(ctx context.Context, p Principal, projectID string, c domain.TeamCommand, resolvers ...TeamExecutionResolver) (out domain.TeamReceipt, err error) {
	ctx, cancel := context.WithTimeout(teamProjectionContext(ctx), 20*time.Second)
	defer cancel()
	if err = c.Validate(); err != nil {
		return out, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	project, p, err := teamAccess(ctx, tx, p, projectID, c.BranchID, true)
	if err != nil {
		return out, err
	}
	if !editRole(p.Role) && !(p.Role == "reviewer" && c.Action == "decide") {
		return out, domain.E("forbidden", "此身份不能处理这项协作动作")
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(c.CommandID)); err != nil {
		return out, err
	}
	canonical := teamJSON(c)
	fingerprint := Hash(string(canonical))
	commandType := "project.team." + c.Action
	var previousHash, previousActor, previousProject, previousBranch, previousType string
	var previous []byte
	err = tx.QueryRow(ctx, `SELECT request_hash,actor_id,project_id,branch_id,type,result FROM commands WHERE id=$1`, c.CommandID).Scan(&previousHash, &previousActor, &previousProject, &previousBranch, &previousType, &previous)
	if err == nil {
		if previousHash != fingerprint || previousActor != p.UserID || previousProject != projectID || previousBranch != c.BranchID || previousType != commandType {
			return out, domain.E("idempotency_conflict", "原命令身份已用于其他事项意图")
		}
		if err = json.Unmarshal(previous, &out); err != nil {
			return out, err
		}
		out.Replayed = true
		return out, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if err = rejectReservedDomainCommand(ctx, tx, c.CommandID); err != nil {
		return out, err
	}
	x := &commandTx{ctx: ctx, tx: tx, p: p, project: project, c: domain.Command{CommandID: c.CommandID, Type: commandType, WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: c.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: canonical, ExpectedRevisions: map[string]int64{}}, revisions: map[string]int64{}}
	var item domain.Row
	if c.Action != "create" {
		item, err = teamItemRow(ctx, tx, projectID, c.BranchID, c.ItemID)
		if err != nil {
			return out, err
		}
		if c.ExpectedRevision != int64(domain.Number(item, "revision")) {
			return out, &domain.Error{Code: "revision_conflict", Message: "事项已由他人处理，请保留草稿并核对当前版本", CurrentRevision: int64(domain.Number(item, "revision"))}
		}
		if item["cancelled"] == true {
			return out, domain.E("team_item_cancelled", "事项已取消，原记录仍保留")
		}
		if int64(domain.Number(item, "cycle")) != lifecycleManagement(project).Cycle {
			return out, domain.E("scope_mismatch", "事项属于原制作周期，请重新建立当前安排")
		}
	}
	patch := domain.Row{}
	switch c.Action {
	case "create":
		if strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.Goal) == "" || !domain.ValidID(c.AssigneeID) || len(c.ReviewerIDs) == 0 || len(c.Targets) == 0 {
			return out, domain.E("invalid_argument", "请明确事项目标、执行人、审核人与固定输入")
		}
		if !teamCanArrange(p, project, c.AssigneeID) {
			return out, domain.E("forbidden", "由工作室所有者或当前项目负责人安排分工；无负责人时可安排本人事项")
		}
		if err = teamActiveMember(ctx, tx, p.WorkspaceID, c.AssigneeID, true); err != nil {
			return out, err
		}
		for _, id := range c.ReviewerIDs {
			if err = teamActiveMember(ctx, tx, p.WorkspaceID, id, false); err != nil {
				return out, err
			}
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, c.Targets); err != nil {
			return out, err
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, c.Protected); err != nil {
			return out, err
		}
		for _, target := range c.Targets {
			for _, protected := range c.Protected {
				if target.Kind == protected.Kind && target.ID == protected.ID {
					return out, domain.E("invalid_argument", "同一完整对象不能同时作为修改目标和保护对象")
				}
			}
		}
		id := c.ItemID
		if id == "" {
			id = domain.ID()
		}
		completion := c.Completion
		if completion == "" {
			completion = "reviewed"
		}
		for _, dep := range c.DependsOn {
			dr, e := teamItemRow(ctx, tx, projectID, c.BranchID, dep)
			if e != nil {
				return out, e
			}
			if int64(domain.Number(dr, "cycle")) != lifecycleManagement(project).Cycle || dep == id {
				return out, domain.E("invalid_argument", "事项依赖必须属于本分支周期且不能循环")
			}
		}
		r := domain.Row{"id": id, "cycle": lifecycleManagement(project).Cycle, "title": strings.TrimSpace(c.Title), "goal": strings.TrimSpace(c.Goal), "created_by": p.UserID, "assignee_id": c.AssigneeID, "reviewer_ids": teamJSON(c.ReviewerIDs), "targets": teamJSON(c.Targets), "protected": teamJSON(c.Protected), "depends_on": teamJSON(c.DependsOn), "due_date": c.DueDate, "completion": completion}
		if err = x.insert("teamItem", r); err != nil {
			return out, err
		}
		c.ItemID = id
	case "accept", "decline":
		if domain.String(item, "assignee_id") != p.UserID {
			return out, domain.E("forbidden", "只有当前执行人可以接收或退回事项")
		}
		if domain.String(item, "latest_submission_id") != "" {
			return out, domain.E("invalid_argument", "事项已提交，请从审核结果继续或明确改派")
		}
		if c.Action == "accept" {
			if domain.String(item, "acceptance") == "accepted" {
				return out, domain.E("no_change", "此事项已接收")
			}
			if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, teamDecode[[]domain.TeamRef](item["targets"])); err != nil {
				return out, err
			}
			if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, teamDecode[[]domain.TeamRef](item["protected"])); err != nil {
				return out, err
			}
			patch["acceptance"] = "accepted"
		} else {
			if strings.TrimSpace(c.Note) == "" {
				return out, domain.E("invalid_argument", "退回事项请说明原因")
			}
			patch["acceptance"] = "declined"
		}
	case "reassign":
		if !teamCanArrange(p, project, c.AssigneeID) {
			return out, domain.E("forbidden", "只有有权安排分工的人可以改派")
		}
		if !domain.ValidID(c.AssigneeID) || len(c.Targets) == 0 || len(c.ReviewerIDs) == 0 || strings.TrimSpace(c.Note) == "" {
			return out, domain.E("invalid_argument", "改派请明确原因、执行人、审核人与新输入版本")
		}
		if err = teamActiveMember(ctx, tx, p.WorkspaceID, c.AssigneeID, true); err != nil {
			return out, err
		}
		for _, id := range c.ReviewerIDs {
			if err = teamActiveMember(ctx, tx, p.WorkspaceID, id, false); err != nil {
				return out, err
			}
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, c.Targets); err != nil {
			return out, err
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, c.Protected); err != nil {
			return out, err
		}
		for _, target := range c.Targets {
			for _, protected := range c.Protected {
				if target.Kind == protected.Kind && target.ID == protected.ID {
					return out, domain.E("invalid_argument", "同一完整对象不能同时作为修改目标和保护对象")
				}
			}
		}
		patch = domain.Row{"assignee_id": c.AssigneeID, "reviewer_ids": teamJSON(c.ReviewerIDs), "targets": teamJSON(c.Targets), "protected": teamJSON(c.Protected), "acceptance": "pending", "latest_submission_id": nil, "allocation_revision": int64(domain.Number(item, "revision")) + 1}
	case "submit":
		if domain.String(item, "assignee_id") != p.UserID || domain.String(item, "acceptance") != "accepted" {
			return out, domain.E("forbidden", "由已接收事项的当前执行人提交成果")
		}
		if c.Submission == nil {
			return out, domain.E("invalid_argument", "请明确提交固定成果")
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, teamDecode[[]domain.TeamRef](item["protected"])); err != nil {
			return out, err
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, c.Submission.Refs); err != nil {
			return out, err
		}
		useBasis, useErr := teamUseBasis(ctx, tx, p, projectID, c.BranchID, append(append([]domain.TeamRef{}, c.Submission.Refs...), teamDecode[[]domain.TeamRef](item["protected"])...))
		if useErr != nil {
			return out, useErr
		}
		if err = teamSubmissionScope(ctx, tx, p, projectID, c.BranchID, teamDecode[[]domain.TeamRef](item["targets"]), c.Submission.Refs); err != nil {
			return out, err
		}
		if domain.String(item, "completion") == "used" {
			media := false
			for _, ref := range c.Submission.Refs {
				media = media || ref.Kind == "take" || ref.Kind == "asset"
			}
			if !media {
				return out, domain.E("invalid_argument", "入片事项需要可核对实际使用的素材或候选")
			}
		}
		for _, id := range teamDecode[[]string](item["depends_on"]) {
			dep, e := teamItemRow(ctx, tx, projectID, c.BranchID, id)
			if e != nil {
				return out, e
			}
			dv, e := teamItemView(ctx, tx, p, project, dep, nil, map[string]bool{})
			if e != nil {
				return out, e
			}
			if dv.State != "completed" {
				return out, domain.E("team_dependency_blocked", "依赖事项尚未完成")
			}
		}
		for _, id := range teamDecode[[]string](item["reviewer_ids"]) {
			if err = teamActiveMember(ctx, tx, p.WorkspaceID, id, false); err != nil {
				return out, err
			}
		}
		subID, roundID := domain.ID(), domain.ID()
		scope := domain.Row{"itemId": c.ItemID, "assignmentRevision": c.ExpectedRevision, "submissionId": subID, "refs": teamDecode[any](c.Submission.Refs)}
		if err = x.insert("review", domain.Row{"id": roundID, "title": "事项审核 · " + domain.String(item, "title"), "reviewed_revision": project["revision"], "snapshot": domain.Row{"teamSubmission": scope}, "created_by": p.UserID, "purpose": "assignment", "scope": scope}); err != nil {
			return out, err
		}
		for _, id := range teamDecode[[]string](item["reviewer_ids"]) {
			if err = x.insert("reviewRequirement", domain.Row{"round_id": roundID, "reviewer_id": id}); err != nil {
				return out, err
			}
		}
		if err = x.insert("teamSubmission", domain.Row{"id": subID, "item_id": c.ItemID, "assignment_revision": c.ExpectedRevision, "submitted_by": p.UserID, "refs": teamJSON(c.Submission.Refs), "use_basis": teamJSON(useBasis), "note": c.Submission.Note, "round_id": roundID}); err != nil {
			return out, err
		}
		patch["latest_submission_id"] = subID
	case "decide":
		if c.Decision != "approved" && c.Decision != "changes_requested" {
			return out, domain.E("invalid_argument", "请选择通过或要求修改")
		}
		subID := domain.String(item, "latest_submission_id")
		if subID == "" {
			return out, domain.E("invalid_argument", "事项尚无固定提交")
		}
		sub, e := one(ctx, tx, "project_team_submissions", subID, projectID, false)
		if e != nil {
			return out, e
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, teamDecode[[]domain.TeamRef](item["protected"])); err != nil {
			return out, err
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, teamDecode[[]domain.TeamRef](sub["refs"])); err != nil {
			return out, err
		}
		useBasis, useErr := teamUseBasis(ctx, tx, p, projectID, c.BranchID, append(teamDecode[[]domain.TeamRef](sub["refs"]), teamDecode[[]domain.TeamRef](item["protected"])...))
		if useErr != nil {
			return out, useErr
		}
		if string(teamJSON(useBasis)) != string(teamJSON(teamDecode[map[string]string](sub["use_basis"]))) {
			return out, domain.E("revision_conflict", "成果来源或使用条件已变化，请重新提交后审核")
		}
		round, e := one(ctx, tx, "review_rounds", domain.String(sub, "round_id"), projectID, false)
		if e != nil {
			return out, e
		}
		x.c.Payload = teamJSON(domain.Row{"roundId": round["id"], "decision": c.Decision, "note": c.Note})
		x.c.ExpectedRevisions[domain.String(round, "id")] = int64(domain.Number(round, "revision"))
		x.teamReviewWrite = true
		if err = x.reviewDecision(); err != nil {
			return out, err
		}
		patch["updated_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	case "cancel":
		if !teamCanArrange(p, project, domain.String(item, "assignee_id")) {
			return out, domain.E("forbidden", "只有有权安排分工的人可以取消事项")
		}
		if strings.TrimSpace(c.Note) == "" {
			return out, domain.E("invalid_argument", "取消事项请说明原因；此操作不取消原执行")
		}
		patch["cancelled"] = true
	case "bindExecution":
		if domain.String(item, "assignee_id") != p.UserID || domain.String(item, "acceptance") != "accepted" {
			return out, domain.E("forbidden", "由当前执行人绑定本人原执行")
		}
		resolve := teamResolver(resolvers)
		if c.Execution == nil || resolve == nil {
			return out, domain.E("unavailable", "当前未接通原执行安全摘要，请保留原任务")
		}
		summary, e := resolve(ctx, tx, p, projectID, c.BranchID, *c.Execution, "")
		if e != nil {
			return out, e
		}
		if !summary.Available || summary.ActorID != p.UserID || summary.PlanID != c.Execution.PlanID || summary.TaskID != c.Execution.TaskID || summary.Generation != c.Execution.Generation {
			return out, domain.E("forbidden", "执行身份或原任务代次无法核对")
		}
		if err = teamCheckRefs(ctx, tx, p, projectID, c.BranchID, teamDecode[[]domain.TeamRef](item["protected"])); err != nil {
			return out, err
		}
		matched, matchErr := teamExecutionMatches(ctx, tx, p, projectID, c.BranchID, summary.TargetObjectID, teamDecode[[]domain.TeamRef](item["targets"]))
		if matchErr != nil {
			return out, matchErr
		}
		if !matched {
			return out, domain.E("scope_mismatch", "原执行目标不属于本事项的固定目标")
		}
		if err = x.insert("teamExecution", domain.Row{"item_id": c.ItemID, "assignment_revision": int64(domain.Number(item, "allocation_revision")), "actor_id": p.UserID, "plan_id": c.Execution.PlanID, "task_id": c.Execution.TaskID, "generation": c.Execution.Generation}); err != nil {
			return out, err
		}
		patch["updated_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if c.Action != "create" {
		if err = x.update("teamItem", item, patch); err != nil {
			return out, err
		}
	}
	item, err = teamItemRow(ctx, tx, projectID, c.BranchID, c.ItemID)
	if err != nil {
		return out, err
	}
	view, err := teamItemView(ctx, tx, p, project, item, teamResolver(resolvers), map[string]bool{})
	if err != nil {
		return out, err
	}
	out = domain.TeamReceipt{CommandID: c.CommandID, WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: c.BranchID, ActorID: p.UserID, RequestHash: fingerprint, ExpectedRevision: c.ExpectedRevision, Action: c.Action, Item: view}
	if err = teamSaveReceipt(ctx, tx, x, c, canonical, &out); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func teamSaveReceipt(ctx context.Context, tx pgx.Tx, x *commandTx, c domain.TeamCommand, canonical []byte, out *domain.TeamReceipt) error {
	rev := int64(domain.Number(x.project, "revision")) + 1
	if _, e := tx.Exec(ctx, `UPDATE projects SET revision=$2,updated_at=now() WHERE id=$1`, out.ProjectID, rev); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `UPDATE branches SET revision=revision+1 WHERE id=$1`, out.BranchID); e != nil {
		return e
	}
	if e := tx.QueryRow(ctx, `INSERT INTO domain_events(id,workspace_id,project_id,command_id,type,payload) VALUES($1,$2,$3,$4,$5,$6) RETURNING seq`, domain.ID(), out.WorkspaceID, out.ProjectID, out.CommandID, x.c.Type, teamJSON(domain.Row{"itemId": out.Item.ID, "action": out.Action, "actorId": out.ActorID})).Scan(&out.EventID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO outbox(event_seq) VALUES($1)`, out.EventID); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, out.CommandID, out.WorkspaceID, out.ProjectID, out.BranchID, out.ActorID, x.c.Type, out.RequestHash, canonical, teamJSON(out), teamJSON(x.changes), out.CommandID)
	return e
}
