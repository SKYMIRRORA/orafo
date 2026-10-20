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

type InterviewPackageAudioSelectionV1 struct {
	SequenceKey       string `json:"sequenceKey"`
	ReviewOperationID string `json:"reviewOperationId"`
}
type InterviewPackageRequestV1 struct {
	SchemaVersion    int                                `json:"schemaVersion"`
	InvocationID     string                             `json:"invocationId"`
	BranchID         string                             `json:"branchId"`
	OperationID      string                             `json:"operationId"`
	ExpectedRevision int64                              `json:"expectedRevision"`
	Name             string                             `json:"name"`
	AudioReviews     []InterviewPackageAudioSelectionV1 `json:"audioReviews"`
	CoverReviewID    string                             `json:"coverReviewId"`
}

func (v *InterviewPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type p InterviewPackageRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "operationId", "expectedRevision", "name", "audioReviews", "coverReviewId"})
}
func (v *InterviewPackageAudioSelectionV1) UnmarshalJSON(raw []byte) error {
	type p InterviewPackageAudioSelectionV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"sequenceKey", "reviewOperationId"})
}
func (v InterviewPackageRequestV1) Validate() error {
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || strings.TrimSpace(v.Name) == "" || len([]rune(v.Name)) > 120 || len(v.AudioReviews) < 1 || len(v.AudioReviews) > 4 {
		return domain.E("interview_package_invalid", "固定交付包需要完整原身份、名称与全部声音核对")
	}
	for _, id := range []string{v.InvocationID, v.BranchID, v.OperationID, v.CoverReviewID} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("interview_package_invalid", "固定包身份无效")
		}
	}
	seen := map[string]bool{}
	for _, a := range v.AudioReviews {
		if (a.SequenceKey != "program" && a.SequenceKey != "e1" && a.SequenceKey != "e2" && a.SequenceKey != "e3") || seen[a.SequenceKey] || !domain.ValidProjectRecipeID(a.ReviewOperationID) {
			return domain.E("interview_package_invalid", "声音核对不能缺失、重复或跨片段")
		}
		seen[a.SequenceKey] = true
	}
	return nil
}

type InterviewPackageFileV1 struct {
	Path     string `json:"path"`
	MIMEType string `json:"mimeType"`
	SHA256   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
	AssetID  string `json:"assetId,omitempty"`
}
type InterviewPackageSequenceV1 struct {
	Key             string `json:"key"`
	BranchID        string `json:"branchId"`
	DurationTick    int64  `json:"durationTick"`
	AudioReviewID   string `json:"audioReviewId"`
	AudioReviewHash string `json:"audioReviewHash"`
	SnapshotSHA256  string `json:"snapshotSHA256"`
	AuditSHA256     string `json:"auditSHA256"`
}
type InterviewPackageManifestV1 struct {
	SchemaVersion   int                          `json:"schemaVersion"`
	Kind            string                       `json:"kind"`
	InvocationID    string                       `json:"invocationId"`
	Scope           InterviewMethodScopeV1       `json:"scope"`
	Name            string                       `json:"name"`
	SourceDigest    string                       `json:"sourceDigest"`
	DraftDigest     string                       `json:"draftDigest"`
	CoverReviewID   string                       `json:"coverReviewId"`
	CoverReviewHash string                       `json:"coverReviewHash"`
	Sequences       []InterviewPackageSequenceV1 `json:"sequences"`
	Files           []InterviewPackageFileV1     `json:"files"`
}
type InterviewPackagePlanV1 struct {
	SchemaVersion      int                        `json:"schemaVersion"`
	Kind               string                     `json:"kind"`
	Request            InterviewPackageRequestV1  `json:"request"`
	Scope              InterviewMethodScopeV1     `json:"scope"`
	Manifest           InterviewPackageManifestV1 `json:"manifest"`
	ManifestSHA256     string                     `json:"manifestSHA256"`
	ArchiveSHA256      string                     `json:"archiveSHA256"`
	ArchiveBytes       int64                      `json:"archiveBytes"`
	Command            domain.Command             `json:"command"`
	RequiredEditLeases []domain.LeaseResource     `json:"requiredEditLeases"`
	Digest             string                     `json:"digest"`
}

func (v *InterviewPackagePlanV1) UnmarshalJSON(raw []byte) error {
	type p InterviewPackagePlanV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "scope", "manifest", "manifestSHA256", "archiveSHA256", "archiveBytes", "command", "requiredEditLeases", "digest"})
}
func InterviewPackagePlanDigest(v InterviewPackagePlanV1) string {
	v.Digest = ""
	return domain.InterviewMethodHash(v)
}
func (v InterviewPackagePlanV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "interview-fixed-package-preview" || v.Request.Validate() != nil || v.Digest != InterviewPackagePlanDigest(v) || v.Scope.BranchID != v.Request.BranchID || v.Manifest.Kind != "interview-program-fixed-package" || v.Manifest.SchemaVersion != 1 || v.Manifest.Scope != v.Scope || v.Manifest.InvocationID != v.Request.InvocationID || v.Manifest.Name != v.Request.Name || !domain.ValidSHA256(v.ManifestSHA256) || !domain.ValidSHA256(v.ArchiveSHA256) || v.ArchiveBytes < 1 || v.Command.CommandID != domain.InterviewMethodID(v.Request.InvocationID, "package-command") || v.Command.Type != "asset.import" || len(v.Command.EditLeases) > 0 {
		return domain.E("interview_package_invalid", "固定交付包完整预览不可核对")
	}
	return nil
}

// Private original projections, never deserialized from an HTTP request.
type InterviewPackageMaterialV1 struct {
	Record       InterviewMethodRecordV1
	Sequences    []InterviewMethodSequenceV1
	Snapshots    []domain.Snapshot
	Audits       []domain.Row
	AudioReviews []InterviewAudioReviewReceiptV1
	CreatedAt    string
}

func InterviewPackageMaterialTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in InterviewPackageRequestV1) (out InterviewPackageMaterialV1, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	r, _, e := interviewRecordTx(ctx, tx, p, project, in.BranchID, in.InvocationID, true)
	if e != nil {
		return out, e
	}
	if r.Revision != in.ExpectedRevision || r.Draft == nil || r.AdoptedResult == nil || r.DeadlineReached || r.Control != "" {
		return out, domain.E("interview_package_changed", "原节目、修订或制作状态已变化")
	}
	keys := []string{"program"}
	for _, v := range r.Draft.Excerpts {
		keys = append(keys, v.Key)
	}
	if len(keys) != len(in.AudioReviews) {
		return out, domain.E("interview_package_incomplete", "固定包必须包含完整节目和每个已选择的独立片段")
	}
	out.Record = r
	for i, key := range keys {
		sel := in.AudioReviews[i]
		if sel.SequenceKey != key {
			return out, domain.E("interview_package_incomplete", "声音核对必须按原节目与独立片段顺序完整绑定")
		}
		seq, err := InterviewMethodSequenceTx(ctx, tx, p, project, in.BranchID, in.InvocationID, key, true)
		if err != nil {
			return out, err
		}
		review, err := scanInterviewAudioReview(tx.QueryRow(ctx, `SELECT `+interviewAudioReviewColumns+` FROM interview_method_audio_reviews WHERE operation_id=$1`, sel.ReviewOperationID))
		if err != nil {
			return out, err
		}
		if review.Scope != r.Scope || review.InvocationID != in.InvocationID || review.Request.Plan.SequenceKey != key || review.Request.Plan.SequenceBranchID != seq.BranchID {
			return out, domain.E("interview_package_incomplete", "原声音核对不属于此节目片段")
		}
		snap, audit, err := archiveSnapshotTx(ctx, tx, project, seq.BranchID)
		if err != nil {
			return out, err
		}
		if _, err = ValidateArchiveGraph(snap); err != nil {
			return out, err
		}
		out.Sequences = append(out.Sequences, seq)
		out.Snapshots = append(out.Snapshots, snap)
		out.Audits = append(out.Audits, audit)
		out.AudioReviews = append(out.AudioReviews, review)
	}
	e = tx.QueryRow(ctx, `SELECT to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM interview_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&out.CreatedAt)
	return
}

type InterviewPackageReceiptV1 struct {
	SchemaVersion    int                     `json:"schemaVersion"`
	Kind             string                  `json:"kind"`
	State            string                  `json:"state"`
	Scope            InterviewMethodScopeV1  `json:"scope"`
	InvocationID     string                  `json:"invocationId"`
	OperationID      string                  `json:"operationId"`
	Plan             *InterviewPackagePlanV1 `json:"plan,omitempty"`
	CanonicalRequest string                  `json:"canonicalRequest"`
	RequestHash      string                  `json:"requestHash"`
	AssetID          string                  `json:"assetId"`
	TakeID           string                  `json:"takeId"`
	Revision         int64                   `json:"revision"`
	Result           *domain.Result          `json:"result,omitempty"`
	RecordedAt       *time.Time              `json:"recordedAt,omitempty"`
	Code             string                  `json:"code,omitempty"`
	Message          string                  `json:"message,omitempty"`
}

const interviewPackageColumns = `operation_id::text,invocation_id,command_id::text,canonical_request,request_hash,receipt,recorded_at`

func CompletedInterviewPackageTx(ctx context.Context, tx pgx.Tx, scope InterviewMethodScopeV1, inv string) (*InterviewPackageReceiptV1, error) {
	out, e := scanInterviewPackage(tx.QueryRow(ctx, `SELECT `+interviewPackageColumns+` FROM interview_method_packages WHERE invocation_id=$1`, inv))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if out.Scope != scope {
		return nil, domain.E("interview_record_unverifiable", "原固定包范围不同")
	}
	var h string
	var result, changes []byte
	if e = tx.QueryRow(ctx, `SELECT request_hash,result,changes FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='asset.import'`, out.Result.CommandID, scope.WorkspaceID, scope.ProjectID, out.Plan.Command.BranchID, scope.ActorID).Scan(&h, &result, &changes); e != nil {
		return nil, e
	}
	if h != Hash(string(marshalJSON(out.Plan.Command))) || !sameTextRevisionJSON(result, marshalJSON(out.Result)) || !sameTextRevisionJSON(changes, marshalJSON(out.Result.Changes)) {
		return nil, domain.E("interview_record_unverifiable", "完整固定包原命令不能核验")
	}
	return &out, nil
}
func scanInterviewPackage(row pgx.Row) (out InterviewPackageReceiptV1, e error) {
	var op, inv, cmd, c, h string
	var raw []byte
	var at time.Time
	if e = row.Scan(&op, &inv, &cmd, &c, &h, &raw, &at); e != nil {
		return
	}
	// PostgreSQL jsonb may reorder the original Command.Payload RawMessage.
	// Verify its entire meaning against the exact immutable request, then return
	// that canonical request's byte-preserving typed plan for digest validation.
	var canonical InterviewPackagePlanV1
	if json.Unmarshal(raw, &out) != nil || json.Unmarshal([]byte(c), &canonical) != nil || out.Plan == nil || !sameTextRevisionJSON(marshalJSON(out.Plan), marshalJSON(canonical)) {
		return out, domain.E("interview_record_unverifiable", "完整交付包回执与原完整请求不同")
	}
	out.Plan = &canonical
	if out.SchemaVersion != 1 || out.Kind != "interview-fixed-package-receipt" || out.State != "applied" || out.OperationID != op || out.InvocationID != inv || out.Plan.Validate() != nil || out.Plan.Request.OperationID != op || out.Plan.Request.InvocationID != inv || out.Plan.Scope != out.Scope || out.Plan.Command.CommandID != cmd || out.CanonicalRequest != c || out.RequestHash != h || Hash(c) != h || c != string(marshalJSON(out.Plan)) || out.AssetID != domain.InterviewMethodID(inv, "package-asset") || out.TakeID != domain.InterviewMethodID(inv, "package-take") || out.Revision != out.Plan.Request.ExpectedRevision+1 || out.Result == nil || out.Result.CommandID != cmd || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, domain.E("interview_record_unverifiable", "完整交付包原回执无法核验")
	}
	return
}
func (s *Store) InterviewPackageReceipt(ctx context.Context, p Principal, project, branch, inv, op string) (out InterviewPackageReceiptV1, e error) {
	out = InterviewPackageReceiptV1{SchemaVersion: 1, Kind: "interview-fixed-package-receipt", State: "not_found", Scope: interviewScope(p, project, branch), InvocationID: inv, OperationID: op}
	if !domain.ValidProjectRecipeID(op) {
		return out, domain.E("interview_package_invalid", "固定包原动作身份无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = interviewRecordTx(ctx, tx, p, project, branch, inv, false); e != nil {
		return out, e
	}
	old, e := scanInterviewPackage(tx.QueryRow(ctx, `SELECT `+interviewPackageColumns+` FROM interview_method_packages WHERE operation_id=$1`, op))
	if errors.Is(e, pgx.ErrNoRows) {
		denied, deniedErr := scanInterviewPackageRejection(tx.QueryRow(ctx, `SELECT `+interviewPackageRejectionColumns+` FROM interview_method_package_rejections WHERE operation_id=$1`, op))
		if errors.Is(deniedErr, pgx.ErrNoRows) {
			return out, nil
		}
		if deniedErr != nil {
			return out, deniedErr
		}
		if denied.Scope != out.Scope || denied.InvocationID != inv {
			return out, pgx.ErrNoRows
		}
		return denied, tx.Commit(ctx)
	}
	if e != nil {
		return out, e
	}
	if old.Scope != out.Scope || old.InvocationID != inv {
		return out, pgx.ErrNoRows
	}
	var hash string
	var payload, result, changes []byte
	if e = tx.QueryRow(ctx, `SELECT request_hash,payload,result,changes FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4 AND branch_id=$5 AND type='asset.import'`, old.Result.CommandID, p.WorkspaceID, project, p.UserID, old.Plan.Command.BranchID).Scan(&hash, &payload, &result, &changes); e != nil {
		return out, e
	}
	if Hash(string(marshalJSON(old.Plan.Command))) != hash || !sameTextRevisionJSON(payload, old.Plan.Command.Payload) || !sameTextRevisionJSON(result, marshalJSON(old.Result)) || !sameTextRevisionJSON(changes, marshalJSON(old.Result.Changes)) {
		return out, domain.E("interview_record_unverifiable", "原交付命令完整记录不同")
	}
	return old, tx.Commit(ctx)
}

// Hooks are server-only. The exact original projections and actual archive bytes
// are checked before the original asset.import; completion is in its transaction.
type InterviewPackageVerifier func(context.Context, pgx.Tx, Principal, InterviewPackagePlanV1) error
type InterviewPackageCompletion func(context.Context, pgx.Tx, InterviewPackagePlanV1) error
type interviewPackageBridge struct {
	plan     InterviewPackagePlanV1
	verify   InterviewPackageVerifier
	complete InterviewPackageCompletion
}

func (b *interviewPackageBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	q := b.plan.Request
	if e := interviewParentLock(ctx, tx, q.InvocationID); e != nil {
		return e
	}
	var cmd, ws, project, actor string
	if e := tx.QueryRow(ctx, `SELECT i.package_command_id::text,a.workspace_id::text,a.project_id::text,a.actor_id::text FROM interview_method_invocations i JOIN interview_method_admissions a ON a.invocation_id=i.invocation_id WHERE i.invocation_id=$1`, q.InvocationID).Scan(&cmd, &ws, &project, &actor); e != nil {
		return e
	}
	if cmd != c.CommandID || ws != p.WorkspaceID || project != c.ProjectID || actor != p.UserID {
		return domain.E("forbidden", "固定包原命令范围不同")
	}
	denied, deniedErr := scanInterviewPackageRejection(tx.QueryRow(ctx, `SELECT `+interviewPackageRejectionColumns+` FROM interview_method_package_rejections WHERE operation_id=$1`, q.OperationID))
	if deniedErr == nil {
		if denied.Scope != b.plan.Scope || denied.CanonicalRequest != string(marshalJSON(b.plan)) {
			return domain.E("idempotency_conflict", "原交付拒绝身份不能替换请求")
		}
		return domain.E(denied.Code, denied.Message)
	}
	if !errors.Is(deniedErr, pgx.ErrNoRows) {
		return deniedErr
	}
	old, e := scanInterviewPackage(tx.QueryRow(ctx, `SELECT `+interviewPackageColumns+` FROM interview_method_packages WHERE invocation_id=$1`, q.InvocationID))
	if e == nil {
		if old.CanonicalRequest != string(marshalJSON(b.plan)) {
			return domain.E("idempotency_conflict", "此制作已有原固定包，不能替换身份或内容")
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	return nil
}
func (b *interviewPackageBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	actual := c
	actual.EditLeases = nil
	if !sameTextRevisionJSON(marshalJSON(actual), marshalJSON(b.plan.Command)) || b.verify == nil || b.complete == nil {
		return domain.E("interview_package_invalid", "缺少原固定包事务核验")
	}
	return b.verify(ctx, tx, p, b.plan)
}
func (b *interviewPackageBridge) prepare(x *commandTx) {}
func (b *interviewPackageBridge) verifyChanges(x *commandTx) error {
	inv := b.plan.Request.InvocationID
	asset, take := domain.InterviewMethodID(inv, "package-asset"), domain.InterviewMethodID(inv, "package-take")
	a, t := false, false
	for _, c := range x.changes {
		if c.Before != nil {
			return domain.E("interview_package_invalid", "固定包不得覆盖原对象")
		}
		switch {
		case c.ResourceType == "asset" && c.ResourceID == asset:
			a = true
		case c.ResourceType == "take" && c.ResourceID == take && domain.String(c.After, "asset_id") == asset && domain.String(c.After, "entity_id") == b.plan.Command.Scope.EntityIDs[0] && c.After["selected"] == false:
			t = true
		case c.ResourceType == "assetMetadata" && domain.String(c.After, "asset_id") == asset:
		default:
			return domain.E("interview_package_invalid", "固定包改动了范围外对象")
		}
	}
	if !a || !t {
		return domain.E("interview_package_invalid", "实际包资产与候选登记不完整")
	}
	return nil
}
func (b *interviewPackageBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	q := b.plan.Request
	var rev int64
	var at time.Time
	if e := tx.QueryRow(ctx, `UPDATE interview_method_invocations SET revision=revision+1,reason='完整交付包已保存，原声、字幕、封面和可编辑工程均保留' WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, q.InvocationID, q.ExpectedRevision).Scan(&rev); e != nil {
		return e
	}
	if e := tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	raw := string(marshalJSON(b.plan))
	receipt := InterviewPackageReceiptV1{SchemaVersion: 1, Kind: "interview-fixed-package-receipt", State: "applied", Scope: b.plan.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, Plan: &b.plan, CanonicalRequest: raw, RequestHash: Hash(raw), AssetID: domain.InterviewMethodID(q.InvocationID, "package-asset"), TakeID: domain.InterviewMethodID(q.InvocationID, "package-take"), Revision: rev, Result: &result, RecordedAt: &at}
	if _, e := tx.Exec(ctx, `INSERT INTO interview_method_packages(operation_id,invocation_id,command_id,canonical_request,request_hash,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7)`, q.OperationID, q.InvocationID, c.CommandID, raw, receipt.RequestHash, marshalJSON(receipt), at); e != nil {
		return e
	}
	if e := b.complete(ctx, tx, b.plan); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, q.InvocationID, "orafo-plan-"+q.InvocationID, q.OperationID)
	return e
}
func (s *Store) PublishInterviewPackage(ctx context.Context, p Principal, project string, plan InterviewPackagePlanV1, leases []domain.EditLeaseProof, verify InterviewPackageVerifier, complete InterviewPackageCompletion) (InterviewPackageReceiptV1, error) {
	if e := plan.Validate(); e != nil {
		return InterviewPackageReceiptV1{}, e
	}
	q := plan.Request
	old, e := s.InterviewPackageReceipt(ctx, p, project, q.BranchID, q.InvocationID, q.OperationID)
	if e != nil {
		return old, e
	}
	if old.State != "not_found" {
		if old.CanonicalRequest != string(marshalJSON(plan)) {
			return old, domain.E("idempotency_conflict", "原固定包身份不能更换内容")
		}
		return old, nil
	}
	if plan.Scope != interviewScope(p, project, q.BranchID) {
		return old, domain.E("forbidden", "固定包范围不同")
	}
	c := plan.Command
	c.EditLeases = leases
	if _, e = s.execute(ctx, p, c, &interviewPackageBridge{plan: plan, verify: verify, complete: complete}); e != nil {
		return old, e
	}
	return s.InterviewPackageReceipt(ctx, p, project, q.BranchID, q.InvocationID, q.OperationID)
}
