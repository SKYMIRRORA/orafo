package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"image"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"sort"
	"time"
)

func storyImportLocks(ctx context.Context, tx pgx.Tx, ids ...string) error {
	sort.Strings(ids)
	for i, id := range ids {
		if i > 0 && id == ids[i-1] {
			continue
		}
		if e := storyMethodLock(ctx, tx, id); e != nil {
			return e
		}
	}
	return nil
}
func storyImportTargetTx(ctx context.Context, tx pgx.Tx, scope Scope, a domain.StoryMethodActionIdentityV1) (string, int64, string, error) {
	if e := a.Validate(); e != nil {
		return "", 0, "", e
	}
	if e := storyMethodOpenTx(ctx, tx, a.InvocationID); e != nil {
		return "", 0, "", e
	}
	_, stage, e := storyGroupSourceTx(ctx, tx, scope, StoryMethodGroupActionV1{SchemaVersion: 1, InvocationID: a.InvocationID, MessageID: a.MessageID, BranchID: a.BranchID, GroupID: a.GroupID, ExpectedInvocationRevision: a.ExpectedInvocationRevision, ExpectedGroupRevision: a.ExpectedGroupRevision, SourceDigest: a.SourceDigest})
	if e != nil {
		return "", 0, "", e
	}
	if stage != "direction" && stage != "sample" && stage != "coverage" {
		return "", 0, "", invocationError("STORY_METHOD_IMPORT_INVALID", "本阶段不能复用图像候选")
	}
	var entity, state, visual string
	var ir, er int64
	var gen int
	var run *string
	var occupied bool
	e = tx.QueryRow(ctx, `SELECT t.entity_id::text,t.state,t.revision,t.generation,t.run_id,e.revision,i.input->>'visual',EXISTS(SELECT 1 FROM story_method_operations o WHERE o.item_id=t.id AND o.generation=t.generation) FROM story_method_items t JOIN creative_entities e ON e.id=t.entity_id JOIN story_method_invocations i ON i.invocation_id=t.invocation_id WHERE t.id=$1 AND t.group_id=$2 AND t.invocation_id=$3`, a.ItemID, a.GroupID, a.InvocationID).Scan(&entity, &state, &ir, &gen, &run, &er, &visual, &occupied)
	if e != nil {
		return "", 0, "", e
	}
	if state != "waiting_input" || ir != a.ExpectedItemRevision || gen != a.Generation || run != nil || occupied {
		return "", 0, "", invocationError("STORY_METHOD_IMPORT_CONFLICT", "当前条目已有原操作或版本已变化，不能覆盖")
	}
	if stage != "direction" && visual != "still" {
		return "", 0, "", invocationError("STORY_METHOD_IMPORT_INVALID", "本次只支持图像路线的完整镜头，不把图片冒充最终视频")
	}
	return entity, er, stage, nil
}

func storyImportSourceTx(ctx context.Context, tx pgx.Tx, scope Scope, selection domain.StoryMethodImportSelectionV1, target, role string) (domain.StoryMethodImportSourceV1, domain.StoryMethodCandidateCheckV1, Run, int64, error) {
	var source domain.StoryMethodImportSourceV1
	var proof domain.StoryMethodCandidateCheckV1
	var run Run
	var raw []byte
	var pin, action, actor, entity, stage string
	e := tx.QueryRow(ctx, `SELECT r.proof,r.checker_digest,r.action_id::text,p.actor_id::text,i.entity_id::text,g.stage_key FROM story_method_results r JOIN story_method_items i ON i.id=r.item_id JOIN story_method_groups g ON g.id=r.group_id JOIN production_plans p ON p.id=r.invocation_id WHERE r.id=$1 AND r.invocation_id=$2 AND p.workspace_id=$3 AND p.project_id=$4 AND p.branch_id=$5`, selection.ResultID, selection.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&raw, &pin, &action, &actor, &entity, &stage)
	if e != nil {
		return source, proof, run, 0, e
	}
	originalScope := scope
	originalScope.ActorID = actor
	if json.Unmarshal(raw, &proof) != nil || proof.ImportedFrom != nil || !proof.Ready || proof.Digest != pin || proof.Scope != domain.StoryMethodSourceScopeV1(invocationIdentity(originalScope)) || proof.Request.Action.InvocationID != selection.InvocationID || proof.Request.RunID != selection.RunID || proof.Request.TakeID != selection.TakeID || entity != target || proof.Role != role || role == "direction" && stage != "direction" || role == "shot" && stage != "sample" && stage != "coverage" {
		return source, proof, run, 0, invocationError("STORY_METHOD_IMPORT_INVALID", "原结果不是当前同一主体或镜头的已接收原图")
	}
	cp := proof
	cp.Digest = ""
	if textRevisionHash(cp) != pin {
		return source, proof, run, 0, invocationError("STORY_METHOD_UNVERIFIABLE", "原候选检查摘要不一致")
	}
	receipt, e := readStoryMethodCandidateReceipt(ctx, tx, originalScope, selection.InvocationID, action)
	if e != nil {
		return source, proof, run, 0, e
	}
	if receipt.ResultID != selection.ResultID || !reflect.DeepEqual(receipt.Checker, &proof) {
		return source, proof, run, 0, invocationError("STORY_METHOD_UNVERIFIABLE", "原接收回执与结果不一致")
	}
	admission, e := scanStoryMethodAdmission(tx.QueryRow(ctx, `SELECT `+storyMethodAdmissionColumns+` FROM story_method_invocation_admissions WHERE invocation_id=$1`, selection.InvocationID))
	if e != nil {
		return source, proof, run, 0, e
	}
	if admission.State != "accepted" || admission.Scope != invocationIdentity(originalScope) || admission.Preview == nil {
		return source, proof, run, 0, invocationError("STORY_METHOD_UNVERIFIABLE", "原固定计划不可核对")
	}
	run, e = scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, selection.RunID))
	if e != nil {
		return source, proof, run, 0, e
	}
	a := proof.Request.Action
	if run.State != Succeeded || run.Modality != "image" || run.StoryMethodMedia == nil || run.StoryMethodSound != nil || run.ProductionDomain == nil || run.ProductionDomain.InvocationID != selection.InvocationID || run.ProductionDomain.ItemID != a.ItemID || run.ProductionDomain.Generation != a.Generation || invocationIdentity(run.Scope) != invocationIdentity(originalScope) || len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != entity || len(run.Result.ArtifactRefs) != 1 || run.Result.ArtifactRefs[0] != "take:"+selection.TakeID || run.StoryMethodMedia.Digest != proof.InputDigest {
		return source, proof, run, 0, invocationError("STORY_METHOD_IMPORT_CONFLICT", "原运行未完整成功或候选来源不对应")
	}
	if e = validateStoryMethodMediaRun(run); e != nil {
		return source, proof, run, 0, e
	}
	unresolved, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return source, proof, run, 0, e
	}
	if unresolved {
		return source, proof, run, 0, invocationError("STORY_METHOD_IMPORT_CONFLICT", "原外部结果仍未知，不能复用")
	}
	var same bool
	var revision int64
	var provenance []byte
	e = tx.QueryRow(ctx, `SELECT a.id=$6 AND a.sha256=$7 AND a.mime_type=$8 AND a.size=$9 AND a.width=$10 AND a.height=$11 AND a.duration_ms=0,t.revision,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 FOR SHARE OF t,a`, selection.TakeID, entity, scope.WorkspaceID, scope.ProjectID, scope.BranchID, proof.AssetID, proof.SHA256, proof.MIME, proof.Size, proof.Width, proof.Height).Scan(&same, &revision, &provenance)
	if e != nil {
		return source, proof, run, 0, e
	}
	var lineage struct {
		StoryMethod struct {
			RunID       string `json:"runId"`
			InputDigest string `json:"inputDigest"`
		} `json:"storyMethod"`
	}
	if !same || proof.DurationMS != 0 || (proof.MIME != "image/png" && proof.MIME != "image/jpeg") || json.Unmarshal(provenance, &lineage) != nil || lineage.StoryMethod.RunID != run.ID || lineage.StoryMethod.InputDigest != proof.InputDigest {
		return source, proof, run, 0, invocationError("STORY_METHOD_IMPORT_CONFLICT", "原素材字节登记或生成来源已变化")
	}
	source = domain.StoryMethodImportSourceV1{Scope: proof.Scope, InvocationID: selection.InvocationID, PlanDigest: admission.Preview.PlanDigest, ResultID: selection.ResultID, CheckerDigest: pin, SourceDigest: a.SourceDigest, Stage: stage, EntityID: entity, RunID: run.ID, InputDigest: proof.InputDigest, TakeID: selection.TakeID, AssetID: proof.AssetID, SHA256: proof.SHA256, MIME: proof.MIME, Size: proof.Size, Width: proof.Width, Height: proof.Height}
	return source, proof, run, revision, nil
}

func storyImportCheckTx(ctx context.Context, tx pgx.Tx, scope Scope, in domain.StoryMethodImportRequestV1) (domain.StoryMethodImportCheckV1, error) {
	out := domain.StoryMethodImportCheckV1{SchemaVersion: 1, Kind: "story-method-import-check", Request: in}
	if e := in.Validate(); e != nil {
		return out, e
	}
	target, er, stage, e := storyImportTargetTx(ctx, tx, scope, in.Action)
	if e != nil {
		return out, e
	}
	role := "shot"
	if stage == "direction" {
		role = "direction"
	}
	source, original, _, tr, e := storyImportSourceTx(ctx, tx, scope, in.Source, target, role)
	if e != nil {
		return out, e
	}
	proof := original
	proof.Scope = domain.StoryMethodSourceScopeV1(invocationIdentity(scope))
	proof.Request = domain.StoryMethodCandidateRequestV1{Action: in.Action, RunID: source.RunID, TakeID: source.TakeID}
	proof.ImportedFrom = &source
	proof.Checks = []string{"exact_original_plan_result_run_take_asset", "same_real_subject_or_shot", "current_plan_source_and_generation", "new_human_review_required"}
	proof.Ready = false
	proof.Digest = ""
	out.TargetEntityID = target
	out.TargetEntityRevision = er
	out.TakeRevision = tr
	out.Candidate = proof
	return out, nil
}
func finishStoryImportCheck(out *domain.StoryMethodImportCheckV1) {
	out.Candidate.Checks = append(out.Candidate.Checks, "actual_asset_bytes_sha256", "actual_image_full_decode")
	out.Candidate.Ready = true
	out.Candidate.Digest = textRevisionHash(out.Candidate)
	out.Ready = true
	out.Digest = textRevisionHash(*out)
}
func (s *Service) CheckStoryMethodImport(ctx context.Context, scope Scope, in domain.StoryMethodImportRequestV1) (domain.StoryMethodImportCheckV1, error) {
	var out domain.StoryMethodImportCheckV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyImportLocks(ctx, tx, in.Action.InvocationID, in.Source.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	out, e = storyImportCheckTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	if e = tx.Rollback(ctx); e != nil {
		return out, e
	}
	p := out.Candidate
	if s.loadAsset == nil || p.Size < 1 || p.Size > 256<<20 || p.Width < 1 || p.Height < 1 || int64(p.Width)*int64(p.Height) > 100000000 {
		return out, invocationError("STORY_METHOD_MEDIA_UNAVAILABLE", "原图超出完整核验范围或暂不可读取")
	}
	raw, e := s.loadAsset(ctx, scope, p.AssetID)
	if e != nil {
		return out, e
	}
	if int64(len(raw)) != p.Size || imageHash(raw) != p.SHA256 {
		return out, invocationError("STORY_METHOD_OUTPUT_BYTES_CONFLICT", "原图片真实字节与固定来源不一致")
	}
	img, format, e := image.Decode(bytes.NewReader(raw))
	if e != nil || img.Bounds().Dx() != p.Width || img.Bounds().Dy() != p.Height || "image/"+format != p.MIME {
		return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "原图无法按登记尺寸完整解码")
	}
	finishStoryImportCheck(&out)
	return out, nil
}

func scanStoryImportReceipt(row pgx.Row) (domain.StoryMethodImportReceiptV1, error) {
	var out domain.StoryMethodImportReceiptV1
	var raw []byte
	var c, h, state string
	if e := row.Scan(&raw, &c, &h, &state); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.CanonicalRequest != c || out.RequestHash != h || out.State != state {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原跨计划接收回执不可核对")
	}
	return out, data.ValidateStoryMethodImportReceipt(out)
}
func (r *Repository) StoryMethodImportReceipt(ctx context.Context, scope Scope, parent, message string) (domain.StoryMethodImportReceiptV1, error) {
	out := domain.StoryMethodImportReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "import-candidate", State: "not_found", Scope: domain.StoryMethodSourceScopeV1(invocationIdentity(scope)), InvocationID: parent, MessageID: message}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(message) {
		return out, pgx.ErrNoRows
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var own bool
	if e = tx.QueryRow(ctx, `SELECT actor_id=$5 FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&own); e != nil {
		return out, e
	}
	if !own {
		return out, pgx.ErrNoRows
	}
	saved, e := scanStoryImportReceipt(tx.QueryRow(ctx, `SELECT receipt,canonical_request,request_hash,state FROM story_method_actions WHERE message_id=$1 AND invocation_id=$2 AND actor_id=$3`, message, parent, scope.ActorID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if saved.Scope != out.Scope || saved.InvocationID != parent || saved.MessageID != message {
		return out, pgx.ErrNoRows
	}
	return saved, nil
}
func (s *Service) AcceptStoryMethodImport(ctx context.Context, scope Scope, in domain.AcceptStoryMethodImportV1) (domain.StoryMethodImportReceiptV1, error) {
	var out domain.StoryMethodImportReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	a := in.Request.Action
	identity := domain.StoryMethodSourceScopeV1(invocationIdentity(scope))
	canonical, hash := domain.StoryMethodImportCanonical(identity, in)
	prior, e := s.Repo.StoryMethodImportReceipt(ctx, scope, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	if prior.State == "applied" {
		if prior.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原身份已绑定不同复用操作")
		}
		return prior, nil
	}
	check, e := s.CheckStoryMethodImport(ctx, scope, in.Request)
	if e != nil {
		// Another identical request may have committed while this caller waited
		// for the parent lock. Recover that exact receipt before reporting CAS.
		if known, readErr := s.Repo.StoryMethodImportReceipt(ctx, scope, a.InvocationID, a.MessageID); readErr == nil && known.State == "applied" && known.CanonicalRequest == canonical {
			return known, nil
		}
		return out, e
	}
	if check.Digest != in.ExpectedCheckerDigest {
		return out, invocationError("STORY_METHOD_IMPORT_CONFLICT", "当前原稿或候选检查已变化，请重新核对")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyImportLocks(ctx, tx, a.InvocationID, in.Request.Source.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	prior, e = scanStoryImportReceipt(tx.QueryRow(ctx, `SELECT receipt,canonical_request,request_hash,state FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if prior.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原身份已绑定不同复用操作")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	current, e := storyImportCheckTx(ctx, tx, scope, in.Request)
	if e != nil {
		return out, e
	}
	finishStoryImportCheck(&current)
	if current.Digest != check.Digest {
		return out, invocationError("STORY_METHOD_IMPORT_CONFLICT", "实际接收前当前原稿或来源已变化")
	}
	result := domain.StoryMethodDerivedID(a.MessageID, "result", "import-candidate")
	at := time.Now().UTC()
	out = domain.StoryMethodImportReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "import-candidate", State: "applied", Scope: identity, InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Checker: &check, ResultID: result, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_results(id,invocation_id,group_id,item_id,generation,action_id,actor_id,checker_digest,proof,reason,accepted_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, result, a.InvocationID, a.GroupID, a.ItemID, a.Generation, a.MessageID, scope.ActorID, check.Candidate.Digest, marshal(check.Candidate), in.Reason, at); e != nil {
		return out, e
	}
	// Old Run stays only in proof lineage: no new child Run/operation/reservation.
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='accepted',selected_result_id=$2,reason=$3,revision=revision+1 WHERE id=$1`, a.ItemID, result, in.Reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_item_generations SET result_ids=result_ids||$3::jsonb WHERE item_id=$1 AND generation=$2`, a.ItemID, a.Generation, marshal([]string{result})); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state='waiting_review',revision=revision+1 WHERE id=$1`, a.GroupID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (s *Service) StoryMethodImportOptions(ctx context.Context, scope Scope, in domain.StoryMethodImportOptionsRequestV1) (domain.StoryMethodImportOptionsV1, error) {
	out := domain.StoryMethodImportOptionsV1{SchemaVersion: 1, Scope: domain.StoryMethodSourceScopeV1(invocationIdentity(scope)), Request: in, Items: []domain.StoryMethodImportOptionV1{}}
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	target, _, stage, e := storyImportTargetTx(ctx, tx, scope, in.Action)
	if e != nil {
		return out, e
	}
	role := "shot"
	if stage == "direction" {
		role = "direction"
	}
	// Metadata list is not a successful byte checker or inherited approval.
	rows, e := tx.Query(ctx, `SELECT r.id::text,r.invocation_id,r.proof#>>'{request,runId}',r.proof#>>'{request,takeId}',r.accepted_at,e.title FROM story_method_results r JOIN story_method_items i ON i.id=r.item_id JOIN production_plans p ON p.id=r.invocation_id JOIN creative_entities e ON e.id=i.entity_id WHERE p.workspace_id=$1 AND p.project_id=$2 AND p.branch_id=$3 AND i.entity_id=$4 AND r.invocation_id<>$5 AND r.proof->>'role'=$6 AND NOT(r.proof ? 'importedFrom') AND ($7='' OR r.id::text<$7) ORDER BY r.id DESC LIMIT $8`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, target, in.Action.InvocationID, role, in.BeforeResultID, in.Limit+1)
	if e != nil {
		return out, e
	}
	type item struct {
		s     domain.StoryMethodImportSelectionV1
		at    time.Time
		title string
	}
	items := []item{}
	for rows.Next() {
		var v item
		if e = rows.Scan(&v.s.ResultID, &v.s.InvocationID, &v.s.RunID, &v.s.TakeID, &v.at, &v.title); e != nil {
			rows.Close()
			return out, e
		}
		items = append(items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(items) > in.Limit {
		items = items[:in.Limit]
		out.NextBeforeResultID = items[len(items)-1].s.ResultID
	}
	for _, v := range items {
		source, _, _, _, err := storyImportSourceTx(ctx, tx, scope, v.s, target, role)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, domain.StoryMethodImportOptionV1{Source: source, Title: v.title, AcceptedAt: v.at})
	}
	return out, nil
}
