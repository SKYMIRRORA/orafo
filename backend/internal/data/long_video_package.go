package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type LongVideoPackageFileV1 struct {
	Path     string `json:"path"`
	MIMEType string `json:"mimeType"`
	SHA256   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
	AssetID  string `json:"assetId,omitempty"`
}
type LongVideoPackageVariantV1 struct {
	ShortKey               string `json:"shortKey"`
	Format                 string `json:"format"`
	BranchID               string `json:"branchId"`
	DeliveryRevisionID     string `json:"deliveryRevisionId"`
	DeliveryManifestSHA256 string `json:"deliveryManifestSHA256"`
	CoverReviewID          string `json:"coverReviewId"`
	CoverReviewHash        string `json:"coverReviewHash"`
	GraphSHA256            string `json:"graphSHA256"`
	SourceSnapshotSHA256   string `json:"sourceSnapshotSHA256"`
}
type LongVideoPackageManifestV1 struct {
	SchemaVersion int                         `json:"schemaVersion"`
	Kind          string                      `json:"kind"`
	InvocationID  string                      `json:"invocationId"`
	Scope         LongVideoMethodScopeV1      `json:"scope"`
	Name          string                      `json:"name"`
	SourceDigest  string                      `json:"sourceDigest"`
	DraftDigest   string                      `json:"draftDigest"`
	Variants      []LongVideoPackageVariantV1 `json:"variants"`
	Files         []LongVideoPackageFileV1    `json:"files"`
}
type LongVideoPackagePlanV1 struct {
	SchemaVersion      int                        `json:"schemaVersion"`
	Kind               string                     `json:"kind"`
	Request            LongVideoPackageRequestV1  `json:"request"`
	Scope              LongVideoMethodScopeV1     `json:"scope"`
	Manifest           LongVideoPackageManifestV1 `json:"manifest"`
	ManifestSHA256     string                     `json:"manifestSHA256"`
	ArchiveSHA256      string                     `json:"archiveSHA256"`
	ArchiveBytes       int64                      `json:"archiveBytes"`
	Command            domain.Command             `json:"command"`
	RequiredEditLeases []domain.LeaseResource     `json:"requiredEditLeases"`
	Digest             string                     `json:"digest"`
}

func (v *LongVideoPackagePlanV1) UnmarshalJSON(raw []byte) error {
	type p LongVideoPackagePlanV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "scope", "manifest", "manifestSHA256", "archiveSHA256", "archiveBytes", "command", "requiredEditLeases", "digest"})
}
func LongVideoPackagePlanDigest(v LongVideoPackagePlanV1) string {
	v.Digest = ""
	return domain.LongVideoMethodHash(v)
}
func (v LongVideoPackagePlanV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "long-video-fixed-package-preview" || v.Request.Validate() != nil || v.Digest != LongVideoPackagePlanDigest(v) || v.Scope.BranchID != v.Request.BranchID || v.Manifest.Kind != "long-video-fixed-package" || v.Manifest.SchemaVersion != 1 || v.Manifest.Scope != v.Scope || v.Manifest.InvocationID != v.Request.InvocationID || v.Manifest.Name != v.Request.Name || !domain.ValidSHA256(v.ManifestSHA256) || !domain.ValidSHA256(v.ArchiveSHA256) || v.ArchiveBytes < 1 || v.Command.CommandID != domain.LongVideoMethodID(v.Request.InvocationID, "package-command") || v.Command.Type != "asset.import" || len(v.Command.EditLeases) > 0 {
		return domain.E("long_video_package_invalid", "固定交付包完整预览不可核对")
	}
	manifest, err := json.MarshalIndent(v.Manifest, "", "  ")
	if err != nil || Hash(string(manifest)+"\n") != v.ManifestSHA256 || v.Command.Validate() != nil || v.Command.WorkspaceID != v.Scope.WorkspaceID || v.Command.ProjectID != v.Scope.ProjectID || v.Command.Actor.Kind != "user" || v.Command.Actor.ID != v.Scope.ActorID || v.Command.CorrelationID != v.Request.InvocationID || len(v.Command.Scope.EntityIDs) != 1 || !domain.ValidID(v.Command.Scope.EntityIDs[0]) || v.ArchiveBytes > 100<<20 || len(v.Manifest.Variants) != len(v.Request.Variants) || len(v.Manifest.Files) < 4 || len(v.Manifest.Files) > 80 {
		return domain.E("long_video_package_invalid", "固定包完整清单、原命令范围或 100 MiB 上限不可核对")
	}
	for i, selected := range v.Request.Variants {
		actual := v.Manifest.Variants[i]
		if actual.BranchID != selected.VariantBranchID || actual.DeliveryRevisionID != selected.DeliveryRevisionID || actual.CoverReviewID != selected.CoverReviewID || !domain.ValidSHA256(actual.DeliveryManifestSHA256) || !domain.ValidSHA256(actual.CoverReviewHash) || !domain.ValidSHA256(actual.GraphSHA256) || !domain.ValidSHA256(actual.SourceSnapshotSHA256) {
			return domain.E("long_video_package_invalid", "完整包独立版本与原固定交付选择不同")
		}
	}
	if v.Command.BranchID != v.Request.Variants[0].VariantBranchID {
		return domain.E("long_video_package_invalid", "完整包原素材登记分支不同")
	}
	return nil
}

type LongVideoPackageReceiptV1 struct {
	SchemaVersion    int                     `json:"schemaVersion"`
	Kind             string                  `json:"kind"`
	State            string                  `json:"state"`
	Scope            LongVideoMethodScopeV1  `json:"scope"`
	InvocationID     string                  `json:"invocationId"`
	OperationID      string                  `json:"operationId"`
	Plan             *LongVideoPackagePlanV1 `json:"plan,omitempty"`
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

const longVideoPackageColumns = `operation_id::text,invocation_id,command_id::text,canonical_request,request_hash,receipt,recorded_at`

func CompletedLongVideoPackageTx(ctx context.Context, tx pgx.Tx, scope LongVideoMethodScopeV1, inv string) (*LongVideoPackageReceiptV1, error) {
	out, e := scanLongVideoPackage(tx.QueryRow(ctx, `SELECT `+longVideoPackageColumns+` FROM long_video_method_packages WHERE invocation_id=$1`, inv))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if out.Scope != scope {
		return nil, domain.E("long_video_record_unverifiable", "原固定包范围不同")
	}
	var h string
	var result, changes []byte
	if e = tx.QueryRow(ctx, `SELECT request_hash,result,changes FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='asset.import'`, out.Result.CommandID, scope.WorkspaceID, scope.ProjectID, out.Plan.Command.BranchID, scope.ActorID).Scan(&h, &result, &changes); e != nil {
		return nil, e
	}
	if h != Hash(string(marshalJSON(out.Plan.Command))) || !sameTextRevisionJSON(result, marshalJSON(out.Result)) || !sameTextRevisionJSON(changes, marshalJSON(out.Result.Changes)) {
		return nil, domain.E("long_video_record_unverifiable", "完整固定包原命令不能核验")
	}
	return &out, nil
}
func scanLongVideoPackage(row pgx.Row) (out LongVideoPackageReceiptV1, e error) {
	var op, inv, cmd, c, h string
	var raw []byte
	var at time.Time
	if e = row.Scan(&op, &inv, &cmd, &c, &h, &raw, &at); e != nil {
		return
	}
	// PostgreSQL jsonb may reorder the original Command.Payload RawMessage.
	// Verify its entire meaning against the exact immutable request, then return
	// that canonical request's byte-preserving typed plan for digest validation.
	var canonical LongVideoPackagePlanV1
	if json.Unmarshal(raw, &out) != nil || json.Unmarshal([]byte(c), &canonical) != nil || out.Plan == nil || !sameTextRevisionJSON(marshalJSON(out.Plan), marshalJSON(canonical)) {
		return out, domain.E("long_video_record_unverifiable", "完整交付包回执与原完整请求不同")
	}
	out.Plan = &canonical
	if out.SchemaVersion != 1 || out.Kind != "long-video-fixed-package-receipt" || out.State != "applied" || out.Code != "" || out.Message != "" || out.OperationID != op || out.InvocationID != inv || out.Plan.Validate() != nil || out.Plan.Request.OperationID != op || out.Plan.Request.InvocationID != inv || out.Plan.Scope != out.Scope || out.Plan.Command.CommandID != cmd || out.CanonicalRequest != c || out.RequestHash != h || Hash(c) != h || c != string(marshalJSON(out.Plan)) || out.AssetID != domain.LongVideoMethodID(inv, "package-asset") || out.TakeID != domain.LongVideoMethodID(inv, "package-take") || out.Revision != out.Plan.Request.ExpectedRevision+1 || out.Result == nil || out.Result.CommandID != cmd || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, domain.E("long_video_record_unverifiable", "完整交付包原回执无法核验")
	}
	return
}
func (s *Store) LongVideoPackageReceipt(ctx context.Context, p Principal, project, branch, inv, op string) (out LongVideoPackageReceiptV1, e error) {
	out = LongVideoPackageReceiptV1{SchemaVersion: 1, Kind: "long-video-fixed-package-receipt", State: "not_found", Scope: longVideoScope(p, project, branch), InvocationID: inv, OperationID: op}
	if !domain.ValidProjectRecipeID(op) {
		return out, domain.E("long_video_package_invalid", "固定包原动作身份无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = longVideoRecordTx(ctx, tx, p, project, branch, inv, false); e != nil {
		return out, e
	}
	old, e := scanLongVideoPackage(tx.QueryRow(ctx, `SELECT `+longVideoPackageColumns+` FROM long_video_method_packages WHERE operation_id=$1`, op))
	if errors.Is(e, pgx.ErrNoRows) {
		rejected, readErr := scanLongVideoPackageRejection(tx.QueryRow(ctx, `SELECT `+longVideoPackageRejectionColumns+` FROM long_video_method_package_rejections WHERE operation_id=$1`, op))
		if errors.Is(readErr, pgx.ErrNoRows) {
			return out, nil
		}
		if readErr != nil {
			return out, readErr
		}
		if rejected.Scope != out.Scope || rejected.InvocationID != inv {
			return out, pgx.ErrNoRows
		}
		return rejected, tx.Commit(ctx)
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
		return out, domain.E("long_video_record_unverifiable", "原交付命令完整记录不同")
	}
	return old, tx.Commit(ctx)
}

// Hooks are server-only. The exact original projections and actual archive bytes
// are checked before the original asset.import; completion is in its transaction.
type LongVideoPackageVerifier func(context.Context, pgx.Tx, Principal, LongVideoPackagePlanV1) error
type LongVideoPackageCompletion func(context.Context, pgx.Tx, LongVideoPackagePlanV1) error
type longVideoPackageBridge struct {
	plan     LongVideoPackagePlanV1
	verify   LongVideoPackageVerifier
	complete LongVideoPackageCompletion
}

func (b *longVideoPackageBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	q := b.plan.Request
	if e := longVideoParentLock(ctx, tx, q.InvocationID); e != nil {
		return e
	}
	var cmd, ws, project, actor string
	if e := tx.QueryRow(ctx, `SELECT i.package_command_id::text,a.workspace_id::text,a.project_id::text,a.actor_id::text FROM long_video_method_invocations i JOIN long_video_method_admissions a ON a.invocation_id=i.invocation_id WHERE i.invocation_id=$1`, q.InvocationID).Scan(&cmd, &ws, &project, &actor); e != nil {
		return e
	}
	if cmd != c.CommandID || ws != p.WorkspaceID || project != c.ProjectID || actor != p.UserID {
		return domain.E("forbidden", "固定包原命令范围不同")
	}
	old, e := scanLongVideoPackage(tx.QueryRow(ctx, `SELECT `+longVideoPackageColumns+` FROM long_video_method_packages WHERE invocation_id=$1`, q.InvocationID))
	if e == nil {
		if old.CanonicalRequest != string(marshalJSON(b.plan)) {
			return domain.E("idempotency_conflict", "此制作已有原固定包，不能替换身份或内容")
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	rejected, e := scanLongVideoPackageRejection(tx.QueryRow(ctx, `SELECT `+longVideoPackageRejectionColumns+` FROM long_video_method_package_rejections WHERE operation_id=$1`, q.OperationID))
	if e == nil {
		if rejected.Scope != b.plan.Scope || rejected.InvocationID != q.InvocationID || rejected.CanonicalRequest != string(marshalJSON(b.plan)) {
			return domain.E("idempotency_conflict", "原完整包拒绝身份不能替换内容")
		}
		return domain.E("long_video_package_rejected", rejected.Message)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	return nil
}
func (b *longVideoPackageBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	actual := c
	actual.EditLeases = nil
	if !sameTextRevisionJSON(marshalJSON(actual), marshalJSON(b.plan.Command)) || b.verify == nil || b.complete == nil {
		return domain.E("long_video_package_invalid", "缺少原固定包事务核验")
	}
	return b.verify(ctx, tx, p, b.plan)
}
func (b *longVideoPackageBridge) prepare(x *commandTx) {}
func (b *longVideoPackageBridge) verifyChanges(x *commandTx) error {
	inv := b.plan.Request.InvocationID
	asset, take := domain.LongVideoMethodID(inv, "package-asset"), domain.LongVideoMethodID(inv, "package-take")
	a, t := false, false
	for _, c := range x.changes {
		if c.Before != nil {
			return domain.E("long_video_package_invalid", "固定包不得覆盖原对象")
		}
		switch {
		case c.ResourceType == "asset" && c.ResourceID == asset:
			a = true
		case c.ResourceType == "take" && c.ResourceID == take && domain.String(c.After, "asset_id") == asset && domain.String(c.After, "entity_id") == b.plan.Command.Scope.EntityIDs[0] && c.After["selected"] == false:
			t = true
		case c.ResourceType == "assetMetadata" && domain.String(c.After, "asset_id") == asset:
		default:
			return domain.E("long_video_package_invalid", "固定包改动了范围外对象")
		}
	}
	if !a || !t {
		return domain.E("long_video_package_invalid", "实际包资产与候选登记不完整")
	}
	return nil
}
func (b *longVideoPackageBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	q := b.plan.Request
	var rev int64
	var at time.Time
	if e := tx.QueryRow(ctx, `UPDATE long_video_method_invocations SET revision=revision+1,reason='完整交付包已保存，成片、字幕、封面和可编辑工程均保留' WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, q.InvocationID, q.ExpectedRevision).Scan(&rev); e != nil {
		return e
	}
	if e := tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	raw := string(marshalJSON(b.plan))
	receipt := LongVideoPackageReceiptV1{SchemaVersion: 1, Kind: "long-video-fixed-package-receipt", State: "applied", Scope: b.plan.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, Plan: &b.plan, CanonicalRequest: raw, RequestHash: Hash(raw), AssetID: domain.LongVideoMethodID(q.InvocationID, "package-asset"), TakeID: domain.LongVideoMethodID(q.InvocationID, "package-take"), Revision: rev, Result: &result, RecordedAt: &at}
	if _, e := tx.Exec(ctx, `INSERT INTO long_video_method_packages(operation_id,invocation_id,command_id,canonical_request,request_hash,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7)`, q.OperationID, q.InvocationID, c.CommandID, raw, receipt.RequestHash, marshalJSON(receipt), at); e != nil {
		return e
	}
	if e := b.complete(ctx, tx, b.plan); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, q.InvocationID, "orafo-plan-"+q.InvocationID, q.OperationID)
	return e
}
func (s *Store) PublishLongVideoPackage(ctx context.Context, p Principal, project string, plan LongVideoPackagePlanV1, leases []domain.EditLeaseProof, verify LongVideoPackageVerifier, complete LongVideoPackageCompletion) (LongVideoPackageReceiptV1, error) {
	if e := plan.Validate(); e != nil {
		return LongVideoPackageReceiptV1{}, e
	}
	q := plan.Request
	old, e := s.LongVideoPackageReceipt(ctx, p, project, q.BranchID, q.InvocationID, q.OperationID)
	if e != nil {
		return old, e
	}
	if old.State != "not_found" {
		if old.CanonicalRequest != string(marshalJSON(plan)) {
			return old, domain.E("idempotency_conflict", "原固定包身份不能更换内容")
		}
		return old, nil
	}
	if plan.Scope != longVideoScope(p, project, q.BranchID) {
		return old, domain.E("forbidden", "固定包范围不同")
	}
	c := plan.Command
	c.EditLeases = leases
	if _, e = s.execute(ctx, p, c, &longVideoPackageBridge{plan: plan, verify: verify, complete: complete}); e != nil {
		if recovered, readErr := s.LongVideoPackageReceipt(ctx, p, project, q.BranchID, q.InvocationID, q.OperationID); readErr == nil && recovered.State != "not_found" {
			if recovered.CanonicalRequest != string(marshalJSON(plan)) {
				return old, domain.E("idempotency_conflict", "原固定包身份不能更换内容")
			}
			return recovered, nil
		}
		return old, e
	}
	return s.LongVideoPackageReceipt(ctx, p, project, q.BranchID, q.InvocationID, q.OperationID)
}
