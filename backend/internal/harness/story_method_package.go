package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"time"
)

type StoryMethodPackageRequestV1 struct {
	Action   StoryMethodGroupActionV1              `json:"action"`
	Delivery domain.StoryMethodDeliverySelectionV1 `json:"delivery"`
}

func (v *StoryMethodPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodPackageRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "delivery"}); e != nil {
		return e
	}
	*v = StoryMethodPackageRequestV1(p)
	return nil
}

type StoryMethodPackageCheckV1 struct {
	SchemaVersion int                               `json:"schemaVersion"`
	Kind          string                            `json:"kind"`
	Scope         SkillInvocationScopeV1            `json:"scope"`
	Request       StoryMethodPackageRequestV1       `json:"request"`
	Proof         domain.StoryMethodDeliveryProofV1 `json:"proof"`
	Files         []StoryMethodPackageFileCheckV1   `json:"files"`
	Ready         bool                              `json:"ready"`
	Digest        string                            `json:"digest"`
}
type AcceptStoryMethodPackageV1 struct {
	Request               StoryMethodPackageRequestV1 `json:"request"`
	ExpectedCheckerDigest string                      `json:"expectedCheckerDigest"`
	Reason                string                      `json:"reason"`
}

func (v *AcceptStoryMethodPackageV1) UnmarshalJSON(raw []byte) error {
	type plain AcceptStoryMethodPackageV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"request", "expectedCheckerDigest", "reason"}); e != nil {
		return e
	}
	*v = AcceptStoryMethodPackageV1(p)
	return nil
}

type StoryMethodPackageReceiptV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	Kind             string                      `json:"kind"`
	ActionType       string                      `json:"actionType"`
	State            string                      `json:"state"`
	Scope            SkillInvocationScopeV1      `json:"scope"`
	InvocationID     string                      `json:"invocationId"`
	MessageID        string                      `json:"messageId"`
	Request          *AcceptStoryMethodPackageV1 `json:"request"`
	CanonicalRequest string                      `json:"canonicalRequest"`
	RequestHash      string                      `json:"requestHash"`
	Checker          *StoryMethodPackageCheckV1  `json:"checker"`
	ResultID         string                      `json:"resultId"`
	PackageID        string                      `json:"packageId"`
	RecordedAt       *time.Time                  `json:"recordedAt"`
}
type StoryMethodPackageV1 struct {
	SchemaVersion  int                               `json:"schemaVersion"`
	Kind           string                            `json:"kind"`
	ID             string                            `json:"id"`
	InvocationID   string                            `json:"invocationId"`
	Identity       domain.FilmIdentityV1             `json:"identity"`
	Delivery       domain.StoryMethodDeliveryProofV1 `json:"delivery"`
	Files          []StoryMethodPackageFileCheckV1   `json:"files"`
	GroupResults   []string                          `json:"groupResults"`
	ManifestSHA256 string                            `json:"manifestSha256"`
}

func (s *Service) storyPackageTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodPackageRequestV1) (StoryMethodPackageCheckV1, error) {
	out := StoryMethodPackageCheckV1{SchemaVersion: 1, Kind: "story-method-package-check", Scope: invocationIdentity(scope), Request: in, Files: []StoryMethodPackageFileCheckV1{}}
	if e := in.Delivery.Validate(); e != nil {
		return out, e
	}
	source, stage, e := storyGroupSourceTx(ctx, tx, scope, in.Action)
	if e != nil {
		return out, e
	}
	if stage != "package" {
		return out, invocationError("STORY_METHOD_PACKAGE_INVALID", "只有最后的结果包阶段可以确认交付")
	}
	out.Proof, e = data.StoryMethodDeliveryProofTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, in.Action.InvocationID, source, in.Delivery)
	return out, e
}
func (s *Service) CheckStoryMethodPackage(ctx context.Context, scope Scope, in StoryMethodPackageRequestV1) (StoryMethodPackageCheckV1, error) {
	var out StoryMethodPackageCheckV1
	if e := in.Action.validate(scope); e != nil {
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
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	out, e = s.storyPackageTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	if e = tx.Rollback(ctx); e != nil {
		return out, e
	}
	out.Files, e = s.checkStoryPackageFiles(ctx, scope, out.Proof)
	if e != nil {
		return out, e
	}
	out.Ready = true
	out.Digest = textRevisionHash(out)
	return out, nil
}
func storyPackageCanonical(scope Scope, in AcceptStoryMethodPackageV1) (string, string) {
	b := marshal(struct {
		Scope   SkillInvocationScopeV1     `json:"scope"`
		Request AcceptStoryMethodPackageV1 `json:"request"`
	}{invocationIdentity(scope), in})
	return string(b), imageHash(b)
}
func readStoryPackageReceipt(ctx context.Context, tx pgx.Tx, scope Scope, parent, message string) (StoryMethodPackageReceiptV1, error) {
	var out StoryMethodPackageReceiptV1
	var canonical, hash, state, invocation, actor string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT invocation_id,actor_id::text,canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, message).Scan(&invocation, &actor, &canonical, &hash, &state, &raw)
	if e != nil {
		return out, e
	}
	if actor != scope.ActorID || invocation != parent {
		return out, pgx.ErrNoRows
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "accept-package" || out.State != "applied" || state != "applied" || out.Scope != invocationIdentity(scope) || out.InvocationID != parent || out.MessageID != message || out.Request == nil || out.Checker == nil || out.RecordedAt == nil || out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原结果包接收回执不完整")
	}
	c, h := storyPackageCanonical(scope, *out.Request)
	check := *out.Checker
	pin := check.Digest
	check.Digest = ""
	if c != canonical || h != hash || out.Request.Request.Action.validate(scope) != nil || out.Request.Request.Action.InvocationID != parent || out.Request.Request.Action.MessageID != message || !check.Ready || textRevisionHash(check) != pin || out.Request.ExpectedCheckerDigest != pin || out.Checker.Scope != out.Scope || textRevisionHash(out.Checker.Request) != textRevisionHash(out.Request.Request) || out.PackageID != domain.StoryMethodDerivedID(message, "package", "final") || out.ResultID != domain.StoryMethodDerivedID(message, "result", "package") {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原结果包接收内容无法完整核对")
	}
	return out, nil
}
func (s *Service) AcceptStoryMethodPackage(ctx context.Context, scope Scope, in AcceptStoryMethodPackageV1) (StoryMethodPackageReceiptV1, error) {
	var out StoryMethodPackageReceiptV1
	a := in.Request.Action
	if e := a.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedCheckerDigest) || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 8000 {
		return out, invocationError("STORY_METHOD_PACKAGE_INVALID", "请明确说明完整结果包的核对结论")
	}
	canonical, hash := storyPackageCanonical(scope, in)
	// Resolve a previous committed acceptance before rechecking mutable artwork.
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	prior, e := readStoryPackageReceipt(ctx, tx, scope, a.InvocationID, a.MessageID)
	if e == nil {
		if prior.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原结果包确认已绑定另一份内容")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = tx.Rollback(ctx); e != nil {
		return out, e
	}
	check, e := s.CheckStoryMethodPackage(ctx, scope, in.Request)
	if e != nil {
		return out, e
	}
	if check.Digest != in.ExpectedCheckerDigest {
		return out, invocationError("STORY_METHOD_PACKAGE_CONFLICT", "刚核对的包或文件已经变化")
	}
	tx, e = s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, a.InvocationID); e != nil {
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
	prior, e = readStoryPackageReceipt(ctx, tx, scope, a.InvocationID, a.MessageID)
	if e == nil {
		if prior.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原结果包确认已绑定另一份内容")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	fresh, e := s.storyPackageTx(ctx, tx, scope, in.Request)
	if e != nil {
		return out, e
	}
	fresh.Files = check.Files
	fresh.Ready = true
	fresh.Digest = textRevisionHash(fresh)
	if fresh.Digest != check.Digest {
		return out, invocationError("STORY_METHOD_PACKAGE_CONFLICT", "读取实际文件后原范围或交付内容已变化")
	}
	at := time.Now().UTC()
	out = StoryMethodPackageReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "accept-package", State: "applied", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Checker: &check, ResultID: domain.StoryMethodDerivedID(a.MessageID, "result", "package"), PackageID: domain.StoryMethodDerivedID(a.MessageID, "package", "final"), RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_results(id,invocation_id,group_id,generation,action_id,actor_id,checker_digest,proof,reason) VALUES($1,$2,$3,1,$4,$5,$6,$7,$8)`, out.ResultID, a.InvocationID, a.GroupID, a.MessageID, scope.ActorID, check.Digest, marshal(check), in.Reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state='accepted',accepted_result_id=$2,revision=revision+1,blockers='[]' WHERE id=$1`, a.GroupID, out.ResultID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='accepted',revision=revision+1,reason=$2 WHERE group_id=$1 AND state='waiting_input'`, a.GroupID, in.Reason); e != nil {
		return out, e
	}
	pack := StoryMethodPackageV1{SchemaVersion: 1, Kind: "story-method-result-package", ID: out.PackageID, InvocationID: a.InvocationID, Identity: check.Proof.Identity, Delivery: check.Proof, Files: check.Files, GroupResults: []string{}}
	rows, e := tx.Query(ctx, `SELECT accepted_result_id::text FROM story_method_groups WHERE invocation_id=$1 AND state='accepted' ORDER BY ordinal`, a.InvocationID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return out, e
		}
		pack.GroupResults = append(pack.GroupResults, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(pack.GroupResults) != 6 {
		return out, invocationError("STORY_METHOD_PACKAGE_CONFLICT", "原六阶段接收结果不完整")
	}
	pack.ManifestSHA256 = textRevisionHash(pack)
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_packages(id,invocation_id,action_id,checker_digest,manifest,manifest_sha256) VALUES($1,$2,$3,$4,$5,$6)`, pack.ID, a.InvocationID, a.MessageID, check.Digest, marshal(pack), pack.ManifestSHA256); e != nil {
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
func (r *Repository) StoryMethodPackageReceipt(ctx context.Context, scope Scope, parent, message string) (StoryMethodPackageReceiptV1, error) {
	out := StoryMethodPackageReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "accept-package", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: message}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("STORY_METHOD_PACKAGE_INVALID", "原结果包身份不完整")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	v, e := readStoryPackageReceipt(ctx, tx, scope, parent, message)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	return v, e
}
