package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// ProjectProductionQuery deliberately accepts an existing pgx transaction, so
// the final new-provider-attempt admission can share its project lock. Existing
// remote-job retrieval must occur before this new-production check.
type ProjectProductionQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func CheckProjectProductionAllowedTx(ctx context.Context, q ProjectProductionQuery, workspaceID, projectID string) error {
	var status, reason string
	var pausedAt *time.Time
	err := q.QueryRow(ctx, `SELECT status,paused_at,pause_reason FROM projects WHERE workspace_id=$1 AND id=$2 FOR SHARE`, workspaceID, projectID).Scan(&status, &pausedAt, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("not_found", "项目不存在或不可访问")
	}
	if err != nil {
		return err
	}
	if status == "archived" {
		return domain.E("project_archived", "项目已归档，恢复项目后才能开始新制作")
	}
	if pausedAt != nil {
		err := domain.E("project_production_paused", "项目已暂停，不开始新的制作；已提交请求仍可查询和回收")
		err.Details = domain.Row{"projectId": projectID, "pausedAt": pausedAt.UTC().Format(time.RFC3339), "reason": reason}
		return err
	}
	return nil
}

func (s *Store) CheckProjectProductionAllowed(ctx context.Context, p Principal, projectID string) error {
	if err := s.CheckProject(ctx, p, projectID); err != nil {
		return err
	}
	return CheckProjectProductionAllowedTx(ctx, s.Pool, p.WorkspaceID, projectID)
}

func lifecycleManagement(project domain.Row) domain.ProjectLifecycle {
	state := domain.DecodeRow(project["lifecycle"])
	m := domain.ProjectLifecycle{
		LeadUserID: domain.String(project, "lead_user_id"), DueDate: domain.String(project, "due_date"),
		TrackedBranchID: domain.String(state, "trackedBranchId"), Intent: domain.String(state, "intent"),
		Cycle: int64(domain.Number(state, "cycle")), CycleStartedAt: domain.String(state, "cycleStartedAt"),
		CycleStartRevision: int64(domain.Number(state, "cycleStartRevision")),
		PausedAt:           domain.String(project, "paused_at"), PausedBy: domain.String(project, "paused_by"),
		PauseReason: domain.String(project, "pause_reason"), ProjectRevision: int64(domain.Number(project, "revision")),
	}
	if m.TrackedBranchID == "" {
		m.TrackedBranchID = domain.String(project, "branch_id")
	}
	if m.Intent == "" {
		m.Intent = "draft"
	}
	if m.Cycle < 1 {
		m.Cycle = 1
	}
	if m.CycleStartedAt == "" {
		m.CycleStartedAt = domain.String(project, "created_at")
	}
	return m
}

func lifecycleEvidenceSnapshot(row domain.Row) (domain.Snapshot, error) {
	var snap domain.Snapshot
	b, err := json.Marshal(row["snapshot"])
	if err == nil {
		err = json.Unmarshal(b, &snap)
	}
	if err != nil || snap.Project.ID == "" {
		return snap, domain.E("invalid_reference", "固定审核缺少可核验的作品基线")
	}
	return snap, nil
}

// A harmless re-save of the exact bindings cannot turn an old package into new
// work. The command still uses CAS; this comparison governs only phase meaning.
func lifecycleBindingsMatch(draft, fixed domain.Row) bool {
	if draft == nil || fixed == nil || domain.String(draft, "id") != domain.String(fixed, "draft_id") {
		return false
	}
	draftContext, draftErr := deliveryUseContext(draft["use_context"])
	fixedContext, fixedErr := deliveryUseContext(fixed["use_context"])
	if draftErr != nil || fixedErr != nil || draftContext != fixedContext {
		return false
	}
	bindings, err := deliveryBindings(draft["bindings"])
	if err != nil {
		return false
	}
	files := deliveryFiles(fixed["files"])
	if len(bindings) != len(files) {
		return false
	}
	byID := map[string]domain.DeliveryFile{}
	for _, f := range files {
		byID[f.RequirementID] = f
	}
	for _, b := range bindings {
		f, ok := byID[b.RequirementID]
		if !ok || f.Kind != b.Kind || f.Language != strings.TrimSpace(b.Language) {
			return false
		}
		switch b.Kind {
		case "cover":
			if f.AssetID != b.AssetID {
				return false
			}
		case "notes":
			if f.Text != b.Text {
				return false
			}
		default:
			if f.RenderID != b.RenderID {
				return false
			}
		}
	}
	return true
}

// lifecycleContext is a projection only. It never updates a review, package or
// old handoff record to make it agree with a newer Brief.
func lifecycleContext(ctx context.Context, q querier, p Principal, project domain.Row, branchOverride string) (domain.Row, error) {
	m := lifecycleManagement(project)
	branchID := m.TrackedBranchID
	if branchOverride != "" {
		branchID = branchOverride // preview only; never mutate the tracked branch
	}
	branch, err := branchRow(ctx, q, domain.String(project, "id"), branchID)
	if err != nil {
		return nil, err
	}
	snap, err := snapshotLifecycleBasis(ctx, q, domain.String(project, "id"), branchID)
	if err != nil {
		return nil, err
	}
	digest := domain.ProjectWorkDigest(snap)
	projectID := domain.String(project, "id")
	memberRows, err := rows(ctx, q, `SELECT jsonb_build_object('id',u.id,'name',u.name,'role',m.role) FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=$1 AND m.disabled_at IS NULL AND m.role IN ('owner','editor') ORDER BY u.name,u.id`, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	lead := domain.Row{"id": m.LeadUserID, "name": "未分配", "available": m.LeadUserID == ""}
	if m.LeadUserID != "" {
		var name string
		if err = q.QueryRow(ctx, `SELECT name FROM users WHERE id=$1`, m.LeadUserID).Scan(&name); err == nil {
			lead["name"] = name
		}
		lead["available"] = false
		for _, row := range memberRows {
			if domain.String(row, "id") == m.LeadUserID {
				lead["available"] = true
			}
		}
	}
	brief, err := deliveryBrief(ctx, q, projectID, branchID)
	if err != nil {
		return nil, err
	}
	drafts, err := rows(ctx, q, `SELECT to_jsonb(d) FROM delivery_drafts d WHERE project_id=$1 AND branch_id=$2`, projectID, branchID)
	if err != nil {
		return nil, err
	}
	var draft domain.Row
	if len(drafts) != 0 {
		draft = drafts[0]
	}
	preflight, err := deliveryPreflight(ctx, q, p, projectID, branchID, brief, draft)
	if err != nil {
		return nil, err
	}
	reviews, err := rows(ctx, q, `SELECT to_jsonb(r) FROM review_rounds r WHERE project_id=$1 AND branch_id=$2 AND purpose='project' ORDER BY reviewed_revision DESC,created_at DESC,id DESC LIMIT 100`, projectID, branchID)
	if err != nil {
		return nil, err
	}
	deliveries, err := rows(ctx, q, `SELECT to_jsonb(d)||jsonb_build_object('package',CASE WHEN p.id IS NULL THEN NULL ELSE to_jsonb(p)-'manifest_json' END) FROM delivery_revisions d LEFT JOIN delivery_packages p ON p.delivery_revision_id=d.id WHERE d.project_id=$1 AND d.branch_id=$2 ORDER BY d.ordinal DESC LIMIT 100`, projectID, branchID)
	if err != nil {
		return nil, err
	}
	events, err := rows(ctx, q, `SELECT to_jsonb(e)||jsonb_build_object('actorName',u.name) FROM project_lifecycle_events e JOIN users u ON u.id=e.actor_id WHERE e.project_id=$1 ORDER BY project_revision DESC,e.id DESC LIMIT 100`, projectID)
	if err != nil {
		return nil, err
	}
	// A branch preview has its own facts. It must never claim that the currently
	// tracked branch's cycle or assertion also applies to an exploration branch.
	facts := domain.ProjectLifecycleFacts{Archived: domain.String(project, "status") == "archived", Management: m}
	facts.Management.TrackedBranchID = branchID
	var currentReview, currentDelivery, currentProvision domain.Row
	var basisChanges []domain.Row
	for _, r := range reviews {
		if int64(domain.Number(r, "reviewed_revision")) < m.CycleStartRevision || branchOverride != "" && branchOverride != m.TrackedBranchID {
			continue
		}
		currentReview = r
		old, e := lifecycleEvidenceSnapshot(r)
		matches := e == nil && domain.ProjectWorkDigest(old) == digest
		facts.Review = &domain.LifecycleEvidence{ID: domain.String(r, "id"), BranchID: branchID, Cycle: m.Cycle, Current: matches, Status: domain.String(r, "status")}
		if !matches {
			facts.BasisChanged = true
			basisChanges = append(basisChanges, domain.Row{"code": "work_changed", "message": "当前方案的作品或简报与此固定审核不同", "reviewId": r["id"], "action": "review"})
		}
		break
	}
	for _, d := range deliveries {
		if currentReview == nil || domain.String(d, "round_id") != domain.String(currentReview, "id") {
			continue
		}
		currentDelivery = d
		pkg := domain.DecodeRow(d["package"])
		matchingDraft := lifecycleBindingsMatch(draft, d)
		matchingBrief := domain.String(d, "brief_id") == domain.String(brief, "id") && domain.Number(d, "brief_revision") == domain.Number(brief, "revision")
		current := facts.Review.Current && matchingDraft && matchingBrief
		status := "fixed"
		if pkg != nil && domain.String(pkg, "id") != "" {
			status = "sealed"
		}
		facts.Delivery = &domain.LifecycleEvidence{ID: domain.String(d, "id"), BranchID: branchID, Cycle: m.Cycle, Current: current, Status: status, RoundID: domain.String(d, "round_id"), ManifestSHA256: domain.String(pkg, "manifest_sha256")}
		if !matchingDraft || !matchingBrief {
			facts.BasisChanged = true
			basisChanges = append(basisChanges, domain.Row{"code": "delivery_baseline_changed", "message": "当前简报或文件绑定已变化，旧固定包不代表当前要求完成", "deliveryRevisionId": d["id"], "action": "delivery"})
		}
		break
	}
	// Latest assertion/correction is effective only in its exact cycle. Earlier
	// original and corrected records remain in the history response.
	provisionEvents, err := rows(ctx, q, `SELECT to_jsonb(e) FROM project_lifecycle_events e WHERE project_id=$1 AND branch_id=$2 AND cycle=$3 AND event_type IN ('provided','provision_corrected','provision_voided') ORDER BY project_revision DESC,id DESC LIMIT 1`, projectID, branchID, m.Cycle)
	if err != nil {
		return nil, err
	}
	for _, e := range provisionEvents {
		kind := domain.String(e, "event_type")
		if kind != "provided" && kind != "provision_corrected" && kind != "provision_voided" {
			continue
		}
		if domain.String(e, "branch_id") != branchID || int64(domain.Number(e, "cycle")) != m.Cycle {
			continue
		}
		currentProvision = e
		d := domain.DecodeRow(e["data"])
		status := "active"
		if kind == "provision_voided" {
			status = "voided"
		}
		current := domain.String(e, "basis_digest") == digest
		facts.Provision = &domain.LifecycleEvidence{ID: domain.String(e, "id"), BranchID: branchID, Cycle: m.Cycle, Current: current, Status: status, DeliveryID: domain.String(d, "deliveryRevisionId"), ManifestSHA256: domain.String(d, "manifestSha256")}
		if !current && status == "active" {
			facts.BasisChanged = true
		}
		break
	}
	clean := func(r domain.Row) any {
		if r == nil {
			return nil
		}
		o := domain.DecodeRow(r)
		delete(o, "snapshot")
		if pack := domain.DecodeRow(o["package"]); domain.String(pack, "id") != "" {
			delete(pack, "manifest")
			o["package"] = API(pack)
		}
		return API(o)
	}
	history := []any{}
	for _, e := range events {
		history = append(history, API(e))
	}
	if basisChanges == nil {
		basisChanges = []domain.Row{}
	}
	return domain.Row{"projectId": projectID, "projectRevision": project["revision"], "management": m, "lead": lead, "members": memberRows, "branch": API(branch), "phase": domain.ProjectPhaseFromFacts(facts), "basisDigest": digest, "basisChanges": basisChanges, "brief": API(brief), "preflight": preflight, "currentReview": clean(currentReview), "currentDelivery": clean(currentDelivery), "currentProvision": clean(currentProvision), "history": history, "historyLimit": 100, "branchPreview": branchOverride != ""}, nil
}

func (s *Store) ProjectOverview(ctx context.Context, p Principal, projectID, branchPreview string) (domain.Row, error) {
	if err := s.CheckProject(ctx, p, projectID); err != nil {
		return nil, err
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	project, err := one(ctx, tx, "projects", projectID, projectID, false)
	if err != nil {
		return nil, err
	}
	out, err := lifecycleContext(ctx, tx, p, project, branchPreview)
	if err == nil {
		err = tx.Commit(ctx)
	}
	return out, err
}

func lifecycleReason(value any) (string, error) {
	reason, ok := value.(string)
	if !ok || strings.TrimSpace(reason) == "" || len([]rune(reason)) > 2000 {
		return "", domain.E("invalid_argument", "请填写1–2000字的明确原因")
	}
	return strings.TrimSpace(reason), nil
}

func lifecycleStateRow(m domain.ProjectLifecycle) domain.Row {
	return domain.Row{"trackedBranchId": m.TrackedBranchID, "intent": m.Intent, "cycle": m.Cycle, "cycleStartedAt": m.CycleStartedAt, "cycleStartRevision": m.CycleStartRevision}
}

func lifecycleRevisionError(resource string, expected, current int64) error {
	e := domain.E("revision_conflict", fmt.Sprintf("%s已变化，请保留输入并核对最新资料", resource))
	e.CurrentRevision = current
	e.Details = domain.Row{"expectedRevision": expected, "currentRevision": current}
	return e
}
