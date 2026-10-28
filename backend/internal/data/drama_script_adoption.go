package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

// DramaScriptAdoptionRequest identifies an explicitly selected reviewed candidate.
// Canonical prose and the command payload are compiled on the server.
type DramaScriptAdoptionRequest struct {
	CommandID                string                  `json:"commandId"`
	ReviewArtifactID         string                  `json:"reviewArtifactId"`
	ExpectedEntityRevision   int64                   `json:"expectedEntityRevision"`
	ExpectedDocumentRevision int64                   `json:"expectedDocumentRevision"`
	ExpectedDocumentDigest   string                  `json:"expectedDocumentDigest"`
	EditLeases               []domain.EditLeaseProof `json:"editLeases,omitempty"`
}

type dramaAdoptionResource struct {
	InputRefID string          `json:"inputRefId"`
	Kind       string          `json:"kind"`
	ID         string          `json:"id"`
	Revision   int64           `json:"revision"`
	Digest     string          `json:"digest"`
	Data       json.RawMessage `json:"data"`
}
type dramaAdoptionBinding struct {
	WritingPlan *DramaWritingPlanPin    `json:"writingPlan,omitempty"`
	TaskID      string                  `json:"taskId"`
	Generation  int                     `json:"generation"`
	RoleID      string                  `json:"roleId"`
	TaskType    string                  `json:"taskType"`
	InputDigest string                  `json:"inputDigest"`
	Resources   []dramaAdoptionResource `json:"resources"`
	Manifest    json.RawMessage         `json:"manifest"`
}
type dramaAdoptionBlock struct {
	BlockID   string  `json:"blockId"`
	Kind      string  `json:"kind"`
	SceneID   string  `json:"sceneId"`
	SpeakerID *string `json:"speakerId"`
	Text      string  `json:"text"`
}
type dramaAdoptionRead struct {
	ScriptRefID    string               `json:"scriptRefId"`
	ScriptRevision int64                `json:"scriptRevision"`
	DocumentDigest string               `json:"documentDigest"`
	Blocks         []dramaAdoptionBlock `json:"blocks"`
	NextCursor     *string              `json:"nextCursor"`
	Coverage       struct {
		ReadReceiptID string   `json:"readReceiptId"`
		Complete      bool     `json:"complete"`
		CoveredIDs    []string `json:"coveredIds"`
		OmittedIDs    []string `json:"omittedIds"`
	} `json:"coverage"`
}
type dramaAdoptionPatch struct {
	Op                      string               `json:"op"`
	BlockID                 string               `json:"blockId"`
	ExpectedContentRevision int64                `json:"expectedContentRevision"`
	NewBlocks               []dramaAdoptionBlock `json:"newBlocks"`
}
type dramaAdoptionPayload struct {
	BaseRefID  string               `json:"baseRefId"`
	Mode       string               `json:"mode"`
	Blocks     []dramaAdoptionBlock `json:"blocks"`
	Patches    []dramaAdoptionPatch `json:"patches"`
	Unresolved []string             `json:"unresolved"`
}
type dramaAdoptionEnvelope struct {
	SchemaVersion int             `json:"schemaVersion"`
	TaskType      string          `json:"taskType"`
	InputDigest   string          `json:"inputDigest"`
	Payload       json.RawMessage `json:"payload"`
	Unresolved    []string        `json:"unresolved"`
}
type dramaAdoptionReview struct {
	ReviewedRefID string `json:"reviewedRefId"`
	ReviewScope   struct {
		BlockIDs []string `json:"blockIds"`
	} `json:"reviewScope"`
	Coverage struct {
		ReadReceiptIDs []string `json:"readReceiptIds"`
		OmittedTargets []string `json:"omittedTargets"`
	} `json:"coverage"`
	Criteria []struct {
		Outcome   string   `json:"outcome"`
		AnchorIDs []string `json:"anchorIds"`
	} `json:"criteria"`
	Findings   []json.RawMessage `json:"findings"`
	Resolved   []string          `json:"resolvedFindingIds"`
	Unresolved []string          `json:"unresolved"`
}
type dramaAdoptionArtifact struct {
	TaskID     string
	Generation int
	RunID      string
	Binding    dramaAdoptionBinding
	Envelope   dramaAdoptionEnvelope
	Report     json.RawMessage
	Frozen     struct {
		ObjectRevision int64 `json:"objectRevision"`
	}
	Target string
}
type dramaAdoptionReservation struct {
	PlanID, ArtifactID, ReviewArtifactID, WorkspaceID, ProjectID, BranchID, ActorID, RequestHash string
	Request                                                                                      DramaScriptAdoptionRequest
	Command                                                                                      domain.Command
	Result                                                                                       *domain.Result
}

func dramaAdoptionDigest(v any) string { h, _ := drama.Digest(v); return h }

// The original admission uses textRevisionHash(json.RawMessage(PG document)).
// Its JSONB key ordering is intentionally different from the drama canonical hash.
func dramaAdoptionDocumentDigest(raw json.RawMessage) string {
	b, _ := json.Marshal(raw)
	return Hash(string(b))
}
func dramaAdoptionError(code, message string) error { return domain.E(code, message) }

func dramaAdoptionOwnerTx(ctx context.Context, tx pgx.Tx, p Principal, project, plan string, edit bool) (string, error) {
	// Knowledge mutations own workspace -> Run, while Runtime owns workspace ->
	// project/plan. Take this scope fence before the original plan/project locks.
	if err := knowledgeAccess(ctx, tx, p, edit); err != nil {
		return "", err
	}
	if err := LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID); err != nil {
		return "", err
	}
	var ws, pr, branch, actor, control string
	var spec json.RawMessage
	err := tx.QueryRow(ctx, `SELECT workspace_id,project_id,branch_id,actor_id,control,spec FROM production_plans WHERE id=$1 FOR UPDATE`, plan).Scan(&ws, &pr, &branch, &actor, &control, &spec)
	if err != nil {
		return "", err
	}
	var profile struct {
		DomainProfile *struct {
			Kind         string `json:"kind"`
			InvocationID string `json:"invocationId"`
		} `json:"domainProfile"`
	}
	if json.Unmarshal(spec, &profile) != nil || profile.DomainProfile == nil || profile.DomainProfile.Kind != "drama-agents-v1" || profile.DomainProfile.InvocationID != plan || ws != p.WorkspaceID || pr != project || actor != p.UserID {
		return "", dramaAdoptionError("forbidden", "仅原作者可读取或采用当前制作计划的候选")
	}
	var archived string
	if err = tx.QueryRow(ctx, `SELECT status FROM projects WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, project, p.WorkspaceID).Scan(&archived); err != nil {
		return "", err
	}
	var role string
	if err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role); err != nil {
		return "", dramaAdoptionError("forbidden", "成员权限已撤销")
	}
	if edit && (!editRole(role) || p.TokenScope == "read" || control != "" || archived == "archived") {
		return "", dramaAdoptionError("forbidden", "当前身份、计划或归档状态不允许采用正文")
	}
	return branch, nil
}

func readDramaAdoptionTx(ctx context.Context, tx pgx.Tx, id string) (dramaAdoptionReservation, error) {
	var out dramaAdoptionReservation
	var request, command, result []byte
	err := tx.QueryRow(ctx, `SELECT plan_id,artifact_id,review_artifact_id,workspace_id::text,project_id::text,branch_id::text,actor_id::text,request_hash,request,command,result FROM drama_script_adoptions WHERE command_id=$1 FOR UPDATE`, id).Scan(&out.PlanID, &out.ArtifactID, &out.ReviewArtifactID, &out.WorkspaceID, &out.ProjectID, &out.BranchID, &out.ActorID, &out.RequestHash, &request, &command, &result)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(request, &out.Request); err != nil {
		return out, err
	}
	if err = json.Unmarshal(command, &out.Command); err != nil {
		return out, err
	}
	// JSONB changes object key order. Restore the exact original script.save
	// serialization before command fingerprinting and reserved-command replay.
	if err = normalizeDramaAdoptionCommand(&out.Command); err != nil {
		return out, err
	}
	if result != nil {
		out.Result = &domain.Result{}
		err = json.Unmarshal(result, out.Result)
	}
	return out, err
}

func normalizeDramaAdoptionCommand(c *domain.Command) error {
	if c.Type != "script.save" {
		return dramaAdoptionError("drama_adoption_invalid", "原采用命令不是剧本保存")
	}
	var body struct {
		ID     string               `json:"id"`
		Blocks []domain.ScriptBlock `json:"blocks"`
		Scenes []domain.ScriptScene `json:"scenes"`
	}
	if err := domain.StrictFilmJSON(c.Payload, &body, []string{"id", "blocks", "scenes"}); err != nil {
		return err
	}
	c.Payload = marshalJSON(domain.Row{"id": body.ID, "blocks": body.Blocks, "scenes": body.Scenes})
	return nil
}

// ReadDramaCandidateAdoption only recovers the original scoped command receipt.
func (s *Store) ReadDramaCandidateAdoption(ctx context.Context, p Principal, project, plan, artifact, command string) (domain.Result, error) {
	for _, id := range []string{project, plan, artifact, command} {
		if !domain.ValidID(id) {
			return domain.Result{}, dramaAdoptionError("invalid_argument", "采用回读需要原UUID身份")
		}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.Result{}, err
	}
	defer tx.Rollback(ctx)
	branch, err := dramaAdoptionOwnerTx(ctx, tx, p, project, plan, false)
	if err != nil {
		return domain.Result{}, err
	}
	r, err := readDramaAdoptionTx(ctx, tx, command)
	if err != nil {
		return domain.Result{}, err
	}
	if r.PlanID != plan || r.ProjectID != project || r.BranchID != branch || r.ArtifactID != artifact || r.ActorID != p.UserID || r.WorkspaceID != p.WorkspaceID {
		return domain.Result{}, dramaAdoptionError("forbidden", "采用记录不属于当前范围")
	}
	if r.Result == nil {
		return domain.Result{}, dramaAdoptionError("drama_adoption_pending", "原采用尚未确认，请保留原commandId继续查询")
	}
	result := *r.Result
	deleted, err := dramaMemoryReceiptDeletedTx(ctx, tx, plan, artifact)
	if err != nil {
		return domain.Result{}, err
	}
	if deleted {
		result.Changes = []domain.Change{}
	}
	result.Replayed = true
	return result, tx.Commit(ctx)
}

func (s *Store) AdoptDramaCandidate(ctx context.Context, p Principal, project, plan, artifact string, in DramaScriptAdoptionRequest) (domain.Result, error) {
	for _, id := range []string{project, plan, artifact, in.CommandID, in.ReviewArtifactID} {
		if !domain.ValidID(id) {
			return domain.Result{}, dramaAdoptionError("invalid_argument", "采用需要稳定UUID身份")
		}
	}
	if in.ExpectedEntityRevision < 1 || in.ExpectedDocumentRevision < 1 || !domain.ValidSHA256(in.ExpectedDocumentDigest) {
		return domain.Result{}, dramaAdoptionError("invalid_argument", "采用需要原稿修订和固定摘要")
	}
	semantic := in
	semantic.EditLeases = nil
	intent := dramaAdoptionDigest(struct {
		Project, Plan, Artifact, Actor, Workspace string
		Request                                   DramaScriptAdoptionRequest
	}{project, plan, artifact, p.UserID, p.WorkspaceID, semantic})
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.Result{}, err
	}
	defer tx.Rollback(ctx)
	branch, err := dramaAdoptionOwnerTx(ctx, tx, p, project, plan, true)
	if err != nil {
		return domain.Result{}, err
	}
	r, err := readDramaAdoptionTx(ctx, tx, in.CommandID)
	if err == nil {
		if r.RequestHash != intent || r.PlanID != plan || r.ArtifactID != artifact || r.ActorID != p.UserID {
			return domain.Result{}, dramaAdoptionError("idempotency_conflict", "原采用commandId不能换候选、审校或原稿")
		}
		if r.Result != nil {
			result := *r.Result
			deleted, readErr := dramaMemoryReceiptDeletedTx(ctx, tx, plan, artifact)
			if readErr != nil {
				return domain.Result{}, readErr
			}
			if deleted {
				result.Changes = []domain.Change{}
			}
			result.Replayed = true
			return result, tx.Commit(ctx)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return domain.Result{}, err
	} else {
		var used bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1) OR EXISTS(SELECT 1 FROM drama_script_adoptions WHERE artifact_id=$2)`, in.CommandID, artifact).Scan(&used); err != nil {
			return domain.Result{}, err
		}
		if used {
			return domain.Result{}, dramaAdoptionError("idempotency_conflict", "采用身份或候选已有原记录，请读取原回执")
		}
		command, compileErr := compileDramaAdoptionTx(ctx, tx, p, project, plan, artifact, in, branch)
		if compileErr != nil {
			return domain.Result{}, compileErr
		}
		r = dramaAdoptionReservation{PlanID: plan, ArtifactID: artifact, ReviewArtifactID: in.ReviewArtifactID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID, RequestHash: intent, Request: semantic, Command: command}
	}
	// This first transaction only compiles the original command. The reservation,
	// canonical script.save and receipt must commit in the same execute transaction;
	// a process stop here must not leave a permanently pending adoption.
	if err = tx.Commit(ctx); err != nil {
		return domain.Result{}, err
	}
	r.Command.EditLeases = in.EditLeases
	return s.execute(ctx, p, r.Command, &dramaScriptAdoptionBridge{reservation: r})
}

type dramaScriptAdoptionBridge struct{ reservation dramaAdoptionReservation }

func (b *dramaScriptAdoptionBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	r := b.reservation
	branch, err := dramaAdoptionOwnerTx(ctx, tx, p, c.ProjectID, r.PlanID, true)
	if err != nil {
		return err
	}
	if branch != c.BranchID {
		return dramaAdoptionError("forbidden", "采用只限原作者和原工程分支")
	}
	// execute checks command replay before before(). Take its normal locks in the
	// same order here so an ordinary command cannot win this ID after our check
	// and be mistaken for a completed adoption. Reacquiring our own locks is safe.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(c.CommandID)); err != nil {
		return err
	}
	saved, err := readDramaAdoptionTx(ctx, tx, c.CommandID)
	if errors.Is(err, pgx.ErrNoRows) {
		var used bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, c.CommandID).Scan(&used); err != nil {
			return err
		}
		if used {
			return dramaAdoptionError("idempotency_conflict", "原commandId已用于其他命令，不能作为候选采用回执")
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !dramaAdoptionReservationMatches(saved, r, c) {
		return dramaAdoptionError("idempotency_conflict", "实际命令与原采用保留记录不同")
	}
	return nil
}

func dramaAdoptionReservationMatches(saved, requested dramaAdoptionReservation, c domain.Command) bool {
	actual := c
	actual.EditLeases = nil
	return saved.RequestHash == requested.RequestHash && saved.PlanID == requested.PlanID && saved.ArtifactID == requested.ArtifactID && saved.ReviewArtifactID == requested.ReviewArtifactID && saved.WorkspaceID == requested.WorkspaceID && saved.ProjectID == requested.ProjectID && saved.BranchID == requested.BranchID && saved.ActorID == requested.ActorID && reflect.DeepEqual(saved.Command, actual)
}

func (b *dramaScriptAdoptionBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, _ domain.Row) error {
	r := b.reservation
	expected, err := compileDramaAdoptionTx(ctx, tx, p, r.ProjectID, r.PlanID, r.ArtifactID, r.Request, r.BranchID)
	if err != nil {
		return err
	}
	actual := c
	actual.EditLeases = nil
	if !reflect.DeepEqual(expected, actual) {
		return dramaAdoptionError("drama_adoption_changed", "原候选、审校或原稿已变化，没有写入")
	}
	return reserveDramaAdoptionTx(ctx, tx, r, expected)
}

// The caller has the original parent, project and command locks and has just
// recompiled this command. This write belongs to execute's rollback/commit.
func reserveDramaAdoptionTx(ctx context.Context, tx pgx.Tx, r dramaAdoptionReservation, c domain.Command) error {
	// Compatibility with an original pending reservation: only this exact stored
	// command may continue it. New reservations never outlive a failed script.save.
	saved, err := readDramaAdoptionTx(ctx, tx, c.CommandID)
	if err == nil {
		if !dramaAdoptionReservationMatches(saved, r, c) {
			return dramaAdoptionError("idempotency_conflict", "原采用身份或命令不同")
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var used bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_script_adoptions WHERE artifact_id=$1)`, r.ArtifactID).Scan(&used); err != nil {
		return err
	}
	if used {
		return dramaAdoptionError("idempotency_conflict", "候选已有原采用记录，请读取原回执")
	}
	_, err = tx.Exec(ctx, `INSERT INTO drama_script_adoptions(command_id,plan_id,artifact_id,review_artifact_id,workspace_id,project_id,branch_id,actor_id,request_hash,request,command) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, c.CommandID, r.PlanID, r.ArtifactID, r.ReviewArtifactID, r.WorkspaceID, r.ProjectID, r.BranchID, r.ActorID, r.RequestHash, marshalJSON(r.Request), marshalJSON(c))
	return err
}
func (*dramaScriptAdoptionBridge) prepare(*commandTx) {}
func (*dramaScriptAdoptionBridge) verifyChanges(x *commandTx) error {
	for _, change := range x.changes {
		if change.ResourceType != "entity" && change.ResourceType != "scriptDocument" {
			return dramaAdoptionError("drama_adoption_changed", "文字采用不得修改其他作品对象")
		}
	}
	return nil
}
func (b *dramaScriptAdoptionBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, _ []byte, result domain.Result) error {
	updated, err := tx.Exec(ctx, `UPDATE drama_script_adoptions SET result=$2,applied_at=now() WHERE command_id=$1 AND result IS NULL`, c.CommandID, marshalJSON(result))
	if err != nil {
		return err
	}
	if updated.RowsAffected() != 1 {
		return dramaAdoptionError("drama_adoption_invalid", "原采用预约无法保存结果，正文未提交")
	}
	return nil
}
func rejectReservedDramaScriptCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_script_adoptions WHERE command_id=$1)`, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return dramaAdoptionError("drama_adoption_required", "该命令只可从原候选的明确采用入口提交")
	}
	return nil
}

func loadDramaAdoptionArtifactTx(ctx context.Context, tx pgx.Tx, plan, id string) (dramaAdoptionArtifact, error) {
	var a dramaAdoptionArtifact
	var currentGeneration int
	var currentRun, control, state, kind, disposition string
	var passed bool
	var binding, spec, frozen, runResult json.RawMessage
	err := tx.QueryRow(ctx, `SELECT a.task_id,a.generation,a.run_id,a.report,a.kind,a.contract_passed,a.disposition,t.generation,t.run_id,t.control,t.spec,g.frozen,b.binding,r.state,r.result FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN production_task_runs g ON g.task_id=a.task_id AND g.generation=a.generation AND g.run_id=a.run_id JOIN drama_agent_task_bindings b ON b.task_id=a.task_id AND b.generation=a.generation JOIN runtime_runs r ON r.id=a.run_id WHERE a.id=$1 AND t.plan_id=$2 FOR UPDATE OF t`, id, plan).Scan(&a.TaskID, &a.Generation, &a.RunID, &a.Report, &kind, &passed, &disposition, &currentGeneration, &currentRun, &control, &spec, &frozen, &binding, &state, &runResult)
	if err != nil {
		return a, err
	}
	if !passed || kind != "drama.role.result" || currentGeneration != a.Generation || currentRun != a.RunID || control != "" || state != "succeeded" || (disposition != "delivered" && disposition != "accepted") {
		return a, dramaAdoptionError("drama_candidate_changed", "候选不是原任务当前完成代次")
	}
	var pending bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN('dispatching','accepted_pending','unknown_outcome'))`, a.RunID).Scan(&pending); err != nil {
		return a, err
	}
	if pending {
		return a, dramaAdoptionError("drama_original_unknown", "原任务仍有未决请求，仅可查询原Run")
	}
	var task struct {
		TargetObjectID string `json:"targetObjectId"`
	}
	var result struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(binding, &a.Binding) != nil || json.Unmarshal(a.Report, &a.Envelope) != nil || json.Unmarshal(spec, &task) != nil || json.Unmarshal(frozen, &a.Frozen) != nil || json.Unmarshal(runResult, &result) != nil {
		return a, dramaAdoptionError("drama_candidate_invalid", "原任务产物无法核对")
	}
	a.Target = task.TargetObjectID
	if a.Binding.TaskID != a.TaskID || a.Binding.Generation != a.Generation || a.Envelope.InputDigest != a.Binding.InputDigest || a.Envelope.TaskType != a.Binding.TaskType || len(a.Envelope.Unresolved) > 0 || drama.ValidatePayload(a.Binding.TaskType, a.Report) != nil || dramaAdoptionDigest(json.RawMessage(result.Text)) != dramaAdoptionDigest(a.Report) {
		return a, dramaAdoptionError("drama_candidate_invalid", "产物与原Run、任务绑定或结果合同不符")
	}
	var proposal bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND ((payload_digest=$4 AND payload=$5::jsonb) OR (operation_id='drama.role.result' AND payload_digest=$6 AND payload=$7::jsonb)))`, a.TaskID, a.Generation, a.Binding.InputDigest, dramaAdoptionDigest(a.Envelope.Payload), a.Envelope.Payload, dramaAdoptionDigest(a.Report), a.Report).Scan(&proposal); err != nil {
		return a, err
	}
	if !proposal {
		return a, dramaAdoptionError("drama_proposal_required", "采用须引用已持久化的原工具提案")
	}
	return a, nil
}

func compileDramaAdoptionTx(ctx context.Context, tx pgx.Tx, p Principal, project, plan, artifact string, in DramaScriptAdoptionRequest, branch string) (domain.Command, error) {
	var command domain.Command
	var control string
	if err := tx.QueryRow(ctx, `SELECT control FROM production_plans WHERE id=$1`, plan).Scan(&control); err != nil {
		return command, err
	}
	if control != "" {
		return command, dramaAdoptionError("drama_plan_changed", "制作计划已暂停或取消")
	}
	writer, err := loadDramaAdoptionArtifactTx(ctx, tx, plan, artifact)
	if err != nil {
		return command, err
	}
	if err = validateDramaAdoptionMemoryTx(ctx, tx, p, project, branch, writer.Target, writer.TaskID, writer.Generation); err != nil {
		return command, err
	}
	if writer.Binding.RoleID != "episode_writer" || writer.Binding.TaskType != "episode.revise" {
		return command, dramaAdoptionError("drama_patch_required", "此采用入口只接受固定原稿上的文字返工候选")
	}
	if err = validateAdoptionWritingPlanTx(ctx, tx, p, project, branch, plan, writer); err != nil {
		return command, err
	}
	reviewer, err := loadDramaAdoptionArtifactTx(ctx, tx, plan, in.ReviewArtifactID)
	if err != nil {
		return command, err
	}
	if err = validateDramaAdoptionMemoryTx(ctx, tx, p, project, branch, reviewer.Target, reviewer.TaskID, reviewer.Generation); err != nil {
		return command, err
	}
	if reviewer.Binding.RoleID != "script_reviewer" || reviewer.Binding.TaskType != "script.recheck" || reviewer.TaskID == writer.TaskID || reviewer.Target != writer.Target {
		return command, dramaAdoptionError("drama_review_required", "需要同一正文的独立复验产物")
	}
	var raw json.RawMessage
	var docID string
	var docRev, entityRev int64
	err = tx.QueryRow(ctx, `SELECT d.id::text,d.revision,d.document,e.revision FROM script_documents d JOIN creative_entities e ON e.id=d.entity_id WHERE d.entity_id::text=$1 AND d.workspace_id=$2 AND d.project_id=$3 AND d.branch_id=$4 AND e.type='script' FOR UPDATE OF d,e`, writer.Target, p.WorkspaceID, project, branch).Scan(&docID, &docRev, &raw, &entityRev)
	if errors.Is(err, pgx.ErrNoRows) {
		return command, dramaAdoptionError("drama_script_document_required", "请先在原剧本开启结构化文稿，再准备返工；未绕过原稿")
	}
	if err != nil {
		return command, err
	}
	if entityRev != in.ExpectedEntityRevision || docRev != in.ExpectedDocumentRevision || dramaAdoptionDocumentDigest(raw) != in.ExpectedDocumentDigest || writer.Frozen.ObjectRevision != entityRev {
		return command, dramaAdoptionError("revision_conflict", "原剧本文档已换版，请保留候选重新核对")
	}
	var payload dramaAdoptionPayload
	if json.Unmarshal(writer.Envelope.Payload, &payload) != nil || payload.Mode != "patch" || len(payload.Patches) == 0 || len(payload.Unresolved) > 0 {
		return command, dramaAdoptionError("drama_patch_required", "返工需要明确差异块")
	}
	var base dramaAdoptionResource
	var baseRead dramaAdoptionRead
	var baseCount int
	for _, r := range writer.Binding.Resources {
		if r.InputRefID == payload.BaseRefID {
			base = r
			baseCount++
		}
	}
	if baseCount != 1 || base.Kind != "script" || base.ID != docID || base.Revision != docRev || base.Digest != dramaAdoptionDigest(base.Data) || json.Unmarshal(base.Data, &baseRead) != nil || baseRead.DocumentDigest != in.ExpectedDocumentDigest || baseRead.ScriptRevision != docRev {
		return command, dramaAdoptionError("drama_source_changed", "原返工基稿与当前完整文档不同")
	}
	var doc domain.ScriptDocument
	if json.Unmarshal(raw, &doc) != nil {
		return command, dramaAdoptionError("drama_source_invalid", "原完整剧本无法读取")
	}
	next, view, err := applyDramaAdoptionPatches(doc, payload, artifact, docRev)
	if err != nil {
		return command, err
	}
	if err = verifyDramaAdoptionReviewTx(ctx, tx, writer, reviewer, artifact, in.ReviewArtifactID, view); err != nil {
		return command, err
	}
	command = domain.Command{SchemaVersion: 1, CommandID: in.CommandID, CorrelationID: plan, Type: "script.save", WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{writer.Target}}, ExpectedRevisions: map[string]int64{writer.Target: entityRev, docID: docRev}, Payload: marshalJSON(domain.Row{"id": docID, "blocks": next.Blocks, "scenes": next.Scenes})}
	return command, nil
}

func verifyDramaAdoptionReviewTx(ctx context.Context, tx pgx.Tx, writer, reviewer dramaAdoptionArtifact, artifact, reviewID string, expected []dramaAdoptionBlock) error {
	var review dramaAdoptionReview
	if json.Unmarshal(reviewer.Envelope.Payload, &review) != nil || len(review.Findings) > 0 || len(review.Unresolved) > 0 || len(review.Coverage.OmittedTargets) > 0 || len(review.Criteria) == 0 {
		return dramaAdoptionError("drama_review_required", "复验仍有问题、未覆盖或未决项")
	}
	for _, c := range review.Criteria {
		if c.Outcome != "supported" || len(c.AnchorIDs) == 0 {
			return dramaAdoptionError("drama_review_required", "复验标准尚未逐项获得正文证据支持")
		}
	}
	var candidate dramaAdoptionResource
	var view dramaAdoptionRead
	var refFound bool
	for _, r := range reviewer.Binding.Resources {
		if r.InputRefID == review.ReviewedRefID && (r.Kind == "candidate_script" || r.Kind == "production_artifact") && r.ID == artifact {
			refFound = true
		}
		if r.Kind == "candidate_script" && r.ID == artifact {
			candidate = r
		}
	}
	if !refFound || candidate.Revision != int64(writer.Generation) || candidate.Digest != dramaAdoptionDigest(candidate.Data) || json.Unmarshal(candidate.Data, &view) != nil || !view.Coverage.Complete || view.NextCursor != nil || len(view.Coverage.OmittedIDs) > 0 || view.DocumentDigest != dramaAdoptionDigest(writer.Report) || !reflect.DeepEqual(view.Blocks, expected) {
		return dramaAdoptionError("drama_review_subject_changed", "复验受审候选并非本次完整返工稿")
	}
	allowed := map[string]bool{}
	expectedBlocks := map[string]dramaAdoptionBlock{}
	for _, b := range view.Blocks {
		allowed[b.BlockID] = true
		expectedBlocks[b.BlockID] = b
	}
	anchors := map[string]bool{}
	for id := range allowed {
		anchors[id] = true
	}
	var manifest struct {
		Anchors []struct {
			AnchorID string `json:"anchorId"`
			Value    struct {
				ScriptID string `json:"scriptId"`
				BlockID  string `json:"blockId"`
			} `json:"value"`
		} `json:"anchors"`
	}
	if json.Unmarshal(reviewer.Binding.Manifest, &manifest) != nil {
		return dramaAdoptionError("drama_review_invalid", "复验缺少原上下文清单")
	}
	for _, a := range manifest.Anchors {
		if allowed[a.Value.BlockID] && (a.Value.ScriptID == candidate.ID || a.Value.ScriptID == view.ScriptRefID) {
			anchors[a.AnchorID] = true
		}
	}
	for _, c := range review.Criteria {
		for _, id := range c.AnchorIDs {
			if !anchors[id] {
				return dramaAdoptionError("drama_review_evidence_invalid", "审校标准引用了本候选之外的锚点")
			}
		}
	}
	scoped := map[string]bool{}
	for _, id := range review.ReviewScope.BlockIDs {
		if !allowed[id] || scoped[id] {
			return dramaAdoptionError("drama_review_coverage_invalid", "复验范围重复或不属于本次候选")
		}
		scoped[id] = true
	}
	if len(scoped) != len(allowed) {
		return dramaAdoptionError("drama_review_coverage_incomplete", "复验没有覆盖完整候选")
	}
	rows, err := tx.Query(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.script.revision.read' AND status='succeeded'`, reviewer.TaskID, reviewer.Generation, reviewer.Binding.InputDigest)
	if err != nil {
		return err
	}
	reads := map[string]dramaAdoptionRead{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return err
		}
		var r dramaAdoptionRead
		if json.Unmarshal(raw, &r) != nil {
			rows.Close()
			return dramaAdoptionError("drama_read_invalid", "原读取回执无效")
		}
		reads[r.Coverage.ReadReceiptID] = r
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	covered := map[string]bool{}
	for _, id := range review.Coverage.ReadReceiptIDs {
		r, ok := reads[id]
		if !ok {
			return dramaAdoptionError("drama_read_required", "复验引用了不存在的实际读取")
		}
		if r.ScriptRefID == view.ScriptRefID && r.ScriptRevision == view.ScriptRevision && r.DocumentDigest == view.DocumentDigest {
			actual := map[string]dramaAdoptionBlock{}
			for _, block := range r.Blocks {
				actual[block.BlockID] = block
			}
			for _, block := range r.Coverage.CoveredIDs {
				if !allowed[block] || !reflect.DeepEqual(actual[block], expectedBlocks[block]) {
					return dramaAdoptionError("drama_read_invalid", "读取回执的实际正文与固定候选不一致")
				}
				covered[block] = true
			}
		}
	}
	for id := range allowed {
		if !covered[id] {
			return dramaAdoptionError("drama_read_required", "复验未实际读取完整候选")
		}
	}
	resolved := map[string]bool{}
	for _, id := range review.Resolved {
		if resolved[id] {
			return dramaAdoptionError("drama_recheck_invalid", "复验问题身份重复")
		}
		resolved[id] = true
	}
	count := 0
	for _, r := range writer.Binding.Resources {
		if r.Kind != "drama_finding" {
			continue
		}
		count++
		if !resolved[r.ID] {
			return dramaAdoptionError("drama_recheck_required", "原返工固定问题尚未全部复验")
		}
		var matched bool
		for _, rr := range reviewer.Binding.Resources {
			if rr.Kind == "drama_finding" && rr.ID == r.ID && rr.Digest == r.Digest && rr.Digest == dramaAdoptionDigest(rr.Data) {
				matched = true
			}
		}
		if !matched {
			return dramaAdoptionError("drama_recheck_required", "问题未固定到本次独立复验")
		}
		var decision json.RawMessage
		err = tx.QueryRow(ctx, `SELECT decision FROM drama_agent_finding_reviews WHERE finding_id=$1 AND reviewer_task_id=$2 AND reviewer_generation=$3 AND artifact_id=$4`, r.ID, reviewer.TaskID, reviewer.Generation, reviewID).Scan(&decision)
		if errors.Is(err, pgx.ErrNoRows) {
			return dramaAdoptionError("drama_recheck_required", "原问题没有本次真实复验处置")
		}
		if err != nil {
			return err
		}
		var d struct {
			Disposition         string `json:"disposition"`
			ReviewedInputDigest string `json:"reviewedInputDigest"`
			ReviewedRefID       string `json:"reviewedRefId"`
		}
		if json.Unmarshal(decision, &d) != nil || d.Disposition != "resolved" || d.ReviewedInputDigest != reviewer.Binding.InputDigest || d.ReviewedRefID != review.ReviewedRefID {
			return dramaAdoptionError("drama_recheck_invalid", "复验处置与本次候选不符")
		}
	}
	if count == 0 && len(resolved) == 0 && writer.Generation == 1 && writer.Binding.WritingPlan != nil && reflect.DeepEqual(writer.Binding.WritingPlan, reviewer.Binding.WritingPlan) {
		// The first explicitly requested manuscript implementation of a fully
		// reviewed professional plan has no invented native rework findings.
		// All ordinary schema, full candidate reads, independent criteria and
		// original source/CAS checks above remain mandatory.
		for _, r := range writer.Binding.Resources {
			if r.Kind == "rework_plan" {
				return dramaAdoptionError("drama_recheck_required", "首代方案落实不能夹带未复验返工")
			}
		}
		for _, r := range reviewer.Binding.Resources {
			if r.Kind == "drama_finding" {
				return dramaAdoptionError("drama_recheck_required", "复验仍含原问题集")
			}
		}
		var findings bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_findings f JOIN drama_agent_task_bindings b ON b.task_id=f.task_id AND b.generation=f.generation JOIN production_artifacts review ON review.id=f.artifact_id CROSS JOIN LATERAL jsonb_array_elements(b.binding->'resources') resource JOIN production_artifacts subject ON subject.id=resource->>'id' WHERE subject.task_id=$1 AND subject.generation=$2 AND resource->>'kind' IN('production_artifact','candidate_script') AND resource->>'inputRefId'=review.report#>>'{payload,reviewedRefId}')`, writer.TaskID, writer.Generation).Scan(&findings); err != nil {
			return err
		}
		if findings {
			return dramaAdoptionError("drama_recheck_required", "原生候选已有独立审阅问题，须沿原任务返工并完整复验")
		}
		var original dramaAdoptionRead
		for _, r := range writer.Binding.Resources {
			if r.InputRefID == "script-source" && r.Kind == "script" {
				if json.Unmarshal(r.Data, &original) != nil {
					return dramaAdoptionError("drama_source_invalid", "原生修稿基稿无法核对")
				}
			}
		}
		baseBlocks := map[string]dramaAdoptionBlock{}
		for _, b := range original.Blocks {
			baseBlocks[b.BlockID] = b
		}
		baseCovered := map[string]bool{}
		for _, r := range reads {
			if r.ScriptRefID != original.ScriptRefID || r.ScriptRevision != original.ScriptRevision || r.DocumentDigest != original.DocumentDigest {
				continue
			}
			actual := map[string]dramaAdoptionBlock{}
			for _, b := range r.Blocks {
				actual[b.BlockID] = b
			}
			for _, id := range r.Coverage.CoveredIDs {
				if b, ok := baseBlocks[id]; ok && reflect.DeepEqual(actual[id], b) {
					baseCovered[id] = true
				}
			}
		}
		if len(baseBlocks) == 0 || len(baseCovered) != len(baseBlocks) {
			return dramaAdoptionError("drama_read_required", "首代方案落实的独立复验须实际完整读取原稿与候选")
		}
		return nil
	}
	if count == 0 || len(resolved) != count {
		return dramaAdoptionError("drama_recheck_required", "需要同一返工问题集的完整独立复验")
	}
	return nil
}

// applyDramaAdoptionPatches retains canonical metadata and empty blocks. The
// model read projection is used only to compare the reviewed candidate.
func applyDramaAdoptionPatches(doc domain.ScriptDocument, payload dramaAdoptionPayload, artifact string, revision int64) (domain.ScriptDocument, []dramaAdoptionBlock, error) {
	original := map[string]domain.ScriptBlock{}
	scenes := map[string]bool{}
	retired := map[string]bool{}
	for _, s := range doc.Scenes {
		scenes[s.ID] = true
	}
	for _, b := range doc.Blocks {
		original[b.ID] = b
	}
	for _, id := range doc.RetiredBlockIDs {
		retired[id] = true
	}
	patches := map[string]dramaAdoptionPatch{}
	used := map[string]bool{}
	for _, p := range payload.Patches {
		old, ok := original[p.BlockID]
		if !ok || strings.TrimSpace(old.Text) == "" || patches[p.BlockID].Op != "" || p.ExpectedContentRevision != revision {
			return doc, nil, dramaAdoptionError("drama_patch_invalid", "差异目标、修订或重复块不合法")
		}
		if p.Op != "replace_block" && p.Op != "insert_after" && p.Op != "retire_block" {
			return doc, nil, dramaAdoptionError("drama_patch_invalid", "差异操作未实现")
		}
		if p.Op == "retire_block" && len(p.NewBlocks) > 0 || p.Op != "retire_block" && len(p.NewBlocks) == 0 {
			return doc, nil, dramaAdoptionError("drama_patch_invalid", "差异新增块与操作不匹配")
		}
		for _, b := range p.NewBlocks {
			if b.BlockID == "" || used[b.BlockID] || (original[b.BlockID].ID != "" && (p.Op != "replace_block" || b.BlockID != p.BlockID)) {
				return doc, nil, dramaAdoptionError("drama_patch_invalid", "新增块身份重复或覆盖其他原块")
			}
			used[b.BlockID] = true
		}
		patches[p.BlockID] = p
	}
	next := doc
	next.Blocks = []domain.ScriptBlock{}
	view := []dramaAdoptionBlock{}
	project := func(b domain.ScriptBlock) dramaAdoptionBlock {
		k := b.Kind
		if !strings.Contains("|heading|action|character|dialogue|parenthetical|transition|section|synopsis|note|", "|"+k+"|") {
			k = "note"
		}
		scene := b.SceneID
		if scene == "" {
			scene = "unassigned-scene"
		}
		var speaker *string
		if b.SpeakerEntityID != "" {
			s := b.SpeakerEntityID
			speaker = &s
		}
		return dramaAdoptionBlock{b.ID, k, scene, speaker, b.Text}
	}
	for _, old := range doc.Blocks {
		patch, has := patches[old.ID]
		if !has || patch.Op == "insert_after" {
			next.Blocks = append(next.Blocks, old)
			if strings.TrimSpace(old.Text) != "" {
				view = append(view, project(old))
			}
		}
		if !has {
			continue
		}
		if patch.Op == "retire_block" {
			continue
		}
		for _, proposed := range patch.NewBlocks {
			b := domain.ScriptBlock{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-drama-adoption:"+artifact+":"+proposed.BlockID)).String(), ContentRevision: 1}
			if previous, ok := original[proposed.BlockID]; ok {
				b = previous
			}
			if retired[b.ID] {
				return doc, nil, dramaAdoptionError("drama_block_retired", "已退休块身份不能复用")
			}
			kind := proposed.Kind
			if previous, ok := original[proposed.BlockID]; ok && project(previous).Kind == proposed.Kind {
				kind = previous.Kind
			}
			if kind == "heading" {
				kind = "scene"
			}
			scene := proposed.SceneID
			if scene == "unassigned-scene" {
				scene = ""
			}
			if scene != "" && !scenes[scene] {
				return doc, nil, dramaAdoptionError("drama_scene_binding_required", "新场次必须先在原剧本明确建立")
			}
			speaker := ""
			if proposed.SpeakerID != nil {
				speaker = *proposed.SpeakerID
				if !domain.ValidID(speaker) {
					return doc, nil, dramaAdoptionError("drama_speaker_binding_required", "人物必须明确关联真实角色")
				}
			}
			b.Kind = kind
			b.Text = proposed.Text
			b.SceneID = scene
			b.SpeakerEntityID = speaker
			next.Blocks = append(next.Blocks, b)
			view = append(view, proposed)
		}
	}
	if err := domain.ValidateScript(next); err != nil {
		return doc, nil, err
	}
	return next, view, nil
}
