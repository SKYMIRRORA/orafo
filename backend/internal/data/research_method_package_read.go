package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type ResearchMethodPublishedPackageV1 struct {
	SchemaVersion int                                    `json:"schemaVersion"`
	Scope         domain.ResearchMethodScopeV1           `json:"scope"`
	InvocationID  string                                 `json:"invocationId"`
	PackageID     string                                 `json:"packageId"`
	MessageID     string                                 `json:"messageId"`
	State         string                                 `json:"state"`
	Manifest      domain.ResearchMethodPackageManifestV1 `json:"manifest"`
	AssetID       string                                 `json:"assetId"`
	TakeID        string                                 `json:"takeId"`
	SHA256        string                                 `json:"sha256"`
	Size          int64                                  `json:"size"`
	PublishedAt   time.Time                              `json:"publishedAt"`
}

func (s *Store) ResearchMethodPackage(ctx context.Context, p Principal, project, branch, id, packageID string) (ResearchMethodPublishedPackageV1, error) {
	var out ResearchMethodPublishedPackageV1
	if !domain.ValidProjectRecipeID(packageID) {
		return out, domain.E("research_action_invalid", "固定包身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentScope(ctx, tx, p, project, branch, id, false); e != nil {
		return out, e
	}
	var message, ws, pr, br, actor, asset, digest, sum, name, version string
	var size int64
	var raw []byte
	var at time.Time
	e = tx.QueryRow(ctx, `SELECT action_id,workspace_id,project_id,branch_id,published_by,asset_id::text,manifest_digest,sha256,size,manifest,name,version,published_at FROM research_method_packages WHERE id=$1 AND invocation_id=$2`, packageID, id).Scan(&message, &ws, &pr, &br, &actor, &asset, &digest, &sum, &size, &raw, &name, &version, &at)
	if e != nil {
		return out, e
	}
	if ws != p.WorkspaceID || pr != project || br != branch || actor != p.UserID {
		return out, domain.E("not_found", "固定包不属于当前作者范围")
	}
	receipt, e := scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, message))
	if e != nil {
		return out, e
	}
	if receipt.State != "applied" || receipt.Scope != (domain.ResearchMethodScopeV1{WorkspaceID: ws, ProjectID: pr, BranchID: br, ActorID: actor}) || receipt.InvocationID != id || receipt.Plan.PackageID != packageID || receipt.Plan.AssetID != asset || receipt.Plan.Manifest.Digest != digest || receipt.Plan.SHA256 != sum || receipt.Plan.Size != size || receipt.Plan.Request.Name != name || receipt.Plan.Request.Version != version || !receipt.RecordedAt.Equal(at) || !sameTextRevisionJSON(raw, marshalJSON(receipt.Plan.Manifest)) {
		return out, domain.E("research_record_unverifiable", "固定包与原完整发布回执不同")
	}
	if e = verifyResearchPackageCommand(ctx, tx, receipt); e != nil {
		return out, e
	}
	var savedPlan []byte
	var savedWorking []byte
	if e = tx.QueryRow(ctx, `SELECT current_plan,working_state FROM research_method_revisions WHERE invocation_id=$1 AND revision=$2`, id, receipt.Plan.Request.Action.ExpectedRevision).Scan(&savedPlan, &savedWorking); e != nil {
		return out, e
	}
	var original domain.ResearchMethodInitialPlanV1
	var working domain.ResearchMethodWorkingStateV1
	if e = json.Unmarshal(savedPlan, &original); e != nil {
		return out, e
	}
	if e = json.Unmarshal(savedWorking, &working); e != nil {
		return out, e
	}
	if e = VerifyResearchMethodReadPlanTx(ctx, tx, p, project, branch, original); e != nil {
		return out, e
	}
	m, files, e := domain.CompileResearchMethodPackageV1(receipt.Scope, receipt.Plan.Request, original, working)
	if e != nil {
		return out, e
	}
	expected, n, e := domain.ResearchMethodPackageBytesV1(ctx, m, files)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(m, receipt.Plan.Manifest) || expected != sum || n != size {
		return out, domain.E("research_record_unverifiable", "原固定包内容无法从历史已审稿与资料重建")
	}
	actualAsset, e := one(ctx, tx, "assets", asset, project, false)
	if e != nil {
		return out, e
	}
	take, e := one(ctx, tx, "takes", receipt.Plan.TakeID, project, false)
	if e != nil {
		return out, e
	}
	if domain.String(actualAsset, "workspace_id") != ws || domain.String(actualAsset, "sha256") != sum || int64(domain.Number(actualAsset, "size")) != size || domain.String(actualAsset, "mime_type") != "application/zip" || domain.String(take, "workspace_id") != ws || domain.String(take, "branch_id") != br || domain.String(take, "asset_id") != asset || domain.String(take, "entity_id") != receipt.Plan.Command.Scope.EntityIDs[0] {
		return out, domain.E("research_record_unverifiable", "固定包原 Asset 或 Take 关联已变化")
	}
	out = ResearchMethodPublishedPackageV1{SchemaVersion: 1, Scope: receipt.Scope, InvocationID: id, PackageID: packageID, MessageID: message, State: "fixed", Manifest: m, AssetID: asset, TakeID: receipt.Plan.TakeID, SHA256: sum, Size: size, PublishedAt: at.UTC()}
	if e = tx.Commit(ctx); e != nil {
		return ResearchMethodPublishedPackageV1{}, e
	}
	if e = s.CheckResearchMethodReadSources(ctx, p, project, branch, id, receipt.Plan.Request.Action.ExpectedRevision); e != nil {
		return ResearchMethodPublishedPackageV1{}, e
	}
	return out, nil
}
