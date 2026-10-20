package data

import (
	"context"
	"path/filepath"
	"reflect"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ResearchMethodPackagePlanV1 struct {
	SchemaVersion      int                                    `json:"schemaVersion"`
	Kind               string                                 `json:"kind"`
	Request            domain.ResearchMethodPackageRequestV1  `json:"request"`
	Manifest           domain.ResearchMethodPackageManifestV1 `json:"manifest"`
	PackageID          string                                 `json:"packageId"`
	AssetID            string                                 `json:"assetId"`
	TakeID             string                                 `json:"takeId"`
	SHA256             string                                 `json:"sha256"`
	Size               int64                                  `json:"size"`
	LocalOperations    int                                    `json:"localOperations"`
	Command            domain.Command                         `json:"command"`
	Changes            []domain.Change                        `json:"changes"`
	ReadResources      []domain.FilmResourceVersionV1         `json:"readResources"`
	RequiredEditLeases []domain.LeaseResource                 `json:"requiredEditLeases"`
	Digest             string                                 `json:"digest"`
}

func (v *ResearchMethodPackagePlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodPackagePlanV1
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "manifest", "packageId", "assetId", "takeId", "sha256", "size", "localOperations", "command", "changes", "readResources", "requiredEditLeases", "digest"}, nil); e != nil {
		return e
	}
	*v = normalizeResearchPackagePlan(*v)
	return nil
}
func normalizeResearchPackagePlan(v ResearchMethodPackagePlanV1) ResearchMethodPackagePlanV1 {
	n := normalizeResearchTextPlan(ResearchMethodTextPlanV1{Command: v.Command, Changes: v.Changes})
	v.Command = n.Command
	v.Changes = n.Changes
	return v
}

type ResearchMethodArchiveVerifier func(context.Context, Principal, domain.Row, domain.ResearchMethodPackageManifestV1, map[string][]byte) error
type researchMethodArchiveVerifierKey struct{}

func WithResearchMethodArchiveVerifier(ctx context.Context, v ResearchMethodArchiveVerifier) context.Context {
	return context.WithValue(ctx, researchMethodArchiveVerifierKey{}, v)
}

func researchPackageMaterial(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.ResearchMethodPackageRequestV1) (r ResearchMethodRecordV1, m domain.ResearchMethodPackageManifestV1, files map[string][]byte, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	r, e = researchMethodReadyTx(ctx, tx, p, project, in.Action)
	if e != nil {
		return
	}
	if e = researchActualDraftTx(ctx, tx, p, project, in.Action.BranchID, r.Working); e != nil {
		return
	}
	for _, tr := range r.Working.Translations {
		if e = researchActualTranslationTx(ctx, tx, p, project, in.Action.BranchID, r.Working, tr.Kind); e != nil {
			return
		}
	}
	if _, e = domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0); e != nil {
		return
	}
	var used bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_packages WHERE invocation_id=$1 AND name=$2 AND version=$3)`, in.Action.InvocationID, in.Name, in.Version).Scan(&used); e != nil {
		return
	}
	if used {
		e = domain.E("research_package_conflict", "这个固定稿名称和版本已经保存，不能覆盖")
		return
	}
	m, files, e = domain.CompileResearchMethodPackageV1(domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.Action.BranchID, ActorID: p.UserID}, in, r.CurrentPlan, r.Working)
	return
}

func compileResearchMethodPackage(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, in domain.ResearchMethodPackageRequestV1) (out ResearchMethodPackagePlanV1, returned error) {
	pr := domain.String(project, "id")
	r, m, files, e := researchPackageMaterial(ctx, tx, p, pr, in)
	if e != nil {
		return out, e
	}
	sum, size, e := domain.ResearchMethodPackageBytesV1(ctx, m, files)
	if e != nil {
		return out, e
	}
	script, e := one(ctx, tx, "script_documents", r.Working.Draft.Text.ScriptID, pr, false)
	if e != nil {
		return out, e
	}
	command := domain.ResearchMethodDerivedID(in.Action.MessageID, "command", "package.publish")
	packageID := domain.ResearchMethodDerivedID(in.Action.MessageID, "package", "fixed")
	assetID := domain.ResearchMethodDerivedID(command, "asset", "zip")
	takeID := domain.ResearchMethodDerivedID(command, "take", "zip")
	entity := domain.String(script, "entity_id")
	asset := domain.Row{"id": assetID, "name": "research-" + in.Action.InvocationID + "-" + in.Version + ".zip", "mime_type": "application/zip", "size": size, "sha256": sum, "storage_key": filepath.Join(sum[:2], sum), "width": 0, "height": 0, "duration_ms": 0, "metadata": domain.Row{"format": "zip", "kind": "research-fixed-package", "manifestDigest": m.Digest, "packageId": packageID}}
	take := domain.Row{"id": takeID, "entity_id": entity, "asset_id": assetID, "label": in.Name + " " + in.Version, "provenance": domain.Row{"kind": "research-fixed-package", "invocationId": in.Action.InvocationID, "packageId": packageID, "manifestDigest": m.Digest}}
	c := domain.Command{SchemaVersion: 1, CommandID: command, CorrelationID: in.Action.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: pr, BranchID: in.Action.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "asset.import", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{}, Payload: marshalJSON(domain.Row{"asset": asset, "take": take})}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("research-package-publish")}
	if _, e = tx.Exec(ctx, "SAVEPOINT research_package_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT research_package_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT research_package_preview")
	}()
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	reads := []domain.FilmResourceVersionV1{}
	for _, v := range x.film.reads {
		reads = append(reads, v)
	}
	sort.Slice(reads, func(i, j int) bool {
		return reads[i].ResourceType+reads[i].ResourceID < reads[j].ResourceType+reads[j].ResourceID
	})
	leases, e := x.requiredEditLeases()
	if e != nil {
		return out, e
	}
	if leases == nil {
		leases = []domain.LeaseResource{}
	}
	x.c.Scope = normalizedFilmScope(x.c.Scope)
	out = normalizeResearchPackagePlan(ResearchMethodPackagePlanV1{SchemaVersion: 1, Kind: "research-method-package-plan", Request: in, Manifest: m, PackageID: packageID, AssetID: assetID, TakeID: takeID, SHA256: sum, Size: size, LocalOperations: 1, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases})
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewResearchMethodPackage(ctx context.Context, p Principal, project string, in domain.ResearchMethodPackageRequestV1) (ResearchMethodPackagePlanV1, error) {
	var out ResearchMethodPackagePlanV1
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if e = researchMethodProjectLock(ctx, tx, p, project, in.Action.BranchID); e != nil {
		return out, e
	}
	row, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	br, e := branchRow(ctx, tx, project, in.Action.BranchID)
	if e != nil {
		return out, e
	}
	return compileResearchMethodPackage(ctx, tx, p, branchContext(row, br), in)
}

// Only a previously received original request can prepare its content-addressed
// bytes. Preparing a file does not insert an Asset, Take or fixed package row.
func (s *Store) ResearchMethodPackageMaterial(ctx context.Context, p Principal, project string, plan ResearchMethodPackagePlanV1) (domain.ResearchMethodPackageManifestV1, map[string][]byte, error) {
	var empty domain.ResearchMethodPackageManifestV1
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, nil, e
	}
	defer tx.Rollback(ctx)
	receipt, e := scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, plan.Request.Action.MessageID))
	if e != nil {
		return empty, nil, e
	}
	canonical, hash := researchPackageCanonical(p, project, plan)
	if receipt.State != "received" || receipt.CanonicalRequest != canonical || receipt.RequestHash != hash {
		return empty, nil, domain.E("research_action_conflict", "只能按原已收到请求准备固定包")
	}
	_, m, files, e := researchPackageMaterial(ctx, tx, p, project, plan.Request)
	if e != nil {
		return empty, nil, e
	}
	sum, size, e := domain.ResearchMethodPackageBytesV1(ctx, m, files)
	if e != nil {
		return empty, nil, e
	}
	if !reflect.DeepEqual(m, plan.Manifest) || sum != plan.SHA256 || size != plan.Size {
		return empty, nil, domain.E("research_action_changed", "原固定包清单或实际文件内容已变化")
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, nil, e
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, plan.Request.Action.BranchID, plan.Request.Action.InvocationID, true); e != nil {
		return empty, nil, e
	}
	return m, files, nil
}
