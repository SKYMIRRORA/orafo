package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

// This is a project-readable fixed publication, not the author's action receipt.
type CharacterMethodPublishedPackageV1 struct {
	SchemaVersion  int                                     `json:"schemaVersion"`
	PackageID      string                                  `json:"packageId"`
	InvocationID   string                                  `json:"invocationId"`
	BranchID       string                                  `json:"branchId"`
	CharacterID    string                                  `json:"characterId"`
	Name           string                                  `json:"name"`
	Version        string                                  `json:"version"`
	Manifest       domain.CharacterMethodPackageManifestV1 `json:"manifest"`
	ManifestDigest string                                  `json:"manifestDigest"`
	AssetID        string                                  `json:"assetId"`
	SHA256         string                                  `json:"sha256"`
	Size           int64                                   `json:"size"`
	PublishedAt    time.Time                               `json:"publishedAt"`
}

func characterPublishedPackage(ctx context.Context, q querier, p Principal, project, branch, id string) (CharacterMethodPublishedPackageV1, error) {
	out := CharacterMethodPublishedPackageV1{SchemaVersion: 1}
	if !domain.ValidProjectRecipeID(id) {
		return out, domain.E("invalid_argument", "固定包身份无效")
	}
	if e := characterMethodSourceAccess(ctx, q, p, project, branch); e != nil {
		return out, e
	}
	return characterPublishedPackageRecord(ctx, q, p.WorkspaceID, project, branch, id)
}

func characterPublishedPackageRecord(ctx context.Context, q querier, workspace, project, branch, id string) (CharacterMethodPublishedPackageV1, error) {
	out := CharacterMethodPublishedPackageV1{SchemaVersion: 1}
	var raw, planRaw []byte
	var assetSum, mime string
	var assetSize int64
	e := q.QueryRow(ctx, `SELECT k.id,k.invocation_id,k.branch_id,k.character_id::text,k.name,k.version,k.manifest,k.manifest_digest,k.asset_id::text,k.sha256,k.size,k.published_at,v.plan,a.sha256,a.size,a.mime_type FROM character_method_packages k JOIN character_method_view_plans v ON v.invocation_id=k.invocation_id JOIN character_method_invocations i ON i.invocation_id=k.invocation_id AND i.stage='complete' JOIN character_method_actions action ON action.message_id=k.action_id AND action.invocation_id=k.invocation_id AND action.kind='package.publish' AND action.state='applied' AND action.receipt->>'packageId'=k.id AND action.receipt->>'manifestDigest'=k.manifest_digest JOIN assets a ON a.id=k.asset_id AND a.project_id::text=k.project_id AND a.workspace_id::text=k.workspace_id WHERE k.id=$1 AND k.workspace_id=$2 AND k.project_id=$3 AND k.branch_id=$4`, id, workspace, project, branch).Scan(&out.PackageID, &out.InvocationID, &out.BranchID, &out.CharacterID, &out.Name, &out.Version, &raw, &out.ManifestDigest, &out.AssetID, &out.SHA256, &out.Size, &out.PublishedAt, &planRaw, &assetSum, &assetSize, &mime)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "固定包或原ZIP已不可读取")
	}
	if e != nil {
		return out, e
	}
	var plan domain.CharacterMethodViewPlanV1
	if e = json.Unmarshal(raw, &out.Manifest); e != nil {
		return out, e
	}
	if e = json.Unmarshal(planRaw, &plan); e != nil {
		return out, e
	}
	compiledPlan, e := domain.CompileCharacterMethodViewPlanV1(plan.Source, plan.Request)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(compiledPlan, plan) {
		return out, domain.E("character_method_package_unverifiable", "原视图计划无法核对")
	}
	candidates := []domain.CharacterMethodCandidateV1{}
	reviews := []domain.CharacterMethodReviewV1{}
	for _, entry := range out.Manifest.Entries {
		candidates = append(candidates, entry.Candidate)
		reviews = append(reviews, entry.Review)
	}
	compiled, e := domain.CompileCharacterMethodPackageV1(plan, out.Name, out.Version, candidates, reviews)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(compiled, out.Manifest) || out.Manifest.Digest != out.ManifestDigest || out.Manifest.Source.Character.ID != out.CharacterID || plan.Request.InvocationID != out.InvocationID || assetSum != out.SHA256 || assetSize != out.Size || mime != "application/zip" {
		return out, domain.E("character_method_package_unverifiable", "原固定清单、图片检查或ZIP登记无法完整核对")
	}
	return out, nil
}

func (s *Store) CharacterMethodPublishedPackage(ctx context.Context, p Principal, project, branch, id string) (CharacterMethodPublishedPackageV1, error) {
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return CharacterMethodPublishedPackageV1{}, e
	}
	defer tx.Rollback(ctx)
	out, e := characterPublishedPackage(ctx, tx, p, project, branch, id)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = characterMethodSourceAccess(ctx, s.Pool, p, project, branch); e != nil {
		return CharacterMethodPublishedPackageV1{}, e
	}
	return out, nil
}

type CharacterMethodReuseRequestV1 struct {
	SchemaVersion  int                     `json:"schemaVersion"`
	CommandID      string                  `json:"commandId"`
	BranchID       string                  `json:"branchId"`
	PackageID      string                  `json:"packageId"`
	ManifestDigest string                  `json:"manifestDigest"`
	ImageTakeID    string                  `json:"imageTakeId"`
	SourceRevision int64                   `json:"sourceRevision"`
	TargetEntityID string                  `json:"targetEntityId"`
	TargetRevision int64                   `json:"targetRevision"`
	Reason         string                  `json:"reason"`
	EditLeases     []domain.EditLeaseProof `json:"editLeases,omitempty"`
}

func (v *CharacterMethodReuseRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodReuseRequestV1
	var x plain
	if e := domain.StrictFilmJSON(raw, &x, []string{"schemaVersion", "commandId", "branchId", "packageId", "manifestDigest", "imageTakeId", "sourceRevision", "targetEntityId", "targetRevision", "reason"}); e != nil {
		return e
	}
	*v = CharacterMethodReuseRequestV1(x)
	return v.Validate()
}
func (v CharacterMethodReuseRequestV1) Validate() error {
	for _, id := range []string{v.CommandID, v.BranchID, v.PackageID, v.ImageTakeID, v.TargetEntityID} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("character_method_reuse_invalid", "复用需要原包、图片候选、目标与命令身份")
		}
	}
	if v.SchemaVersion != 1 || !domain.ValidSHA256(v.ManifestDigest) || v.SourceRevision < 1 || v.TargetRevision < 1 || len([]rune(v.Reason)) < 1 || len([]rune(v.Reason)) > 1000 {
		return domain.E("character_method_reuse_invalid", "请核对固定包、源与目标修订号，并写明复用用途")
	}
	return nil
}
func characterPackageReuseCommand(p Principal, project string, in CharacterMethodReuseRequestV1, k CharacterMethodPublishedPackageV1) domain.Command {
	spec := domain.ReferenceSpec{DetailPin: &domain.DetailPin{IdentityVersionID: k.Manifest.Source.Identity.VersionID, StateVersionIDs: []string{}}, CharacterPackagePin: &domain.CharacterMethodReferencePinV1{SchemaVersion: 1, PackageID: k.PackageID, ManifestDigest: k.ManifestDigest}, SourceEntityID: k.CharacterID, TargetEntityID: in.TargetEntityID, Name: k.Name + " " + k.Version, Role: "identity", VersionPolicy: "fixed", TakeID: in.ImageTakeID, SourceRevision: in.SourceRevision, Polarity: "include", Origin: "manual", Status: "confirmed", Explanation: in.Reason + "\n固定角色包 " + k.PackageID + "；清单 " + in.ManifestDigest, Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	return domain.Command{SchemaVersion: 1, CommandID: in.CommandID, CorrelationID: in.CommandID, Type: "reference.bind", WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{k.CharacterID, in.TargetEntityID}}, ExpectedRevisions: map[string]int64{k.CharacterID: in.SourceRevision, in.TargetEntityID: in.TargetRevision}, EditLeases: in.EditLeases, Payload: marshalJSON(domain.Row{"id": domain.CharacterMethodDerivedID(in.CommandID, "reference", "fixed-package"), "spec": spec})}
}
func characterPackageReusePin(k CharacterMethodPublishedPackageV1, take string) (domain.CharacterMethodImagePinV1, error) {
	for _, v := range k.Manifest.Entries {
		if v.Candidate.Image.TakeID == take {
			return v.Candidate.Image, nil
		}
	}
	return domain.CharacterMethodImagePinV1{}, domain.E("character_method_reuse_invalid", "只能复用此固定包中已完成六项逐图检查并接收的原图")
}

// Reuse is an explicit ordinary reference.bind transaction after publication.
// It does not regenerate, copy images or reopen/expand the completed method budget.
func (s *Store) ReuseCharacterMethodPackage(ctx context.Context, p Principal, project string, in CharacterMethodReuseRequestV1) (domain.Result, error) {
	if e := in.Validate(); e != nil {
		return domain.Result{}, e
	}
	k, e := s.CharacterMethodPublishedPackage(ctx, p, project, in.BranchID, in.PackageID)
	if e != nil {
		return domain.Result{}, e
	}
	if k.ManifestDigest != in.ManifestDigest || k.CharacterID == in.TargetEntityID {
		return domain.Result{}, domain.E("character_method_reuse_invalid", "固定包摘要或复用目标不符")
	}
	pin, e := characterPackageReusePin(k, in.ImageTakeID)
	if e != nil {
		return domain.Result{}, e
	}
	c := characterPackageReuseCommand(p, project, in, k)
	return s.execute(ctx, p, c, &characterPackageReuseBridge{request: in, pin: pin, packageID: k.PackageID, expected: c})
}

type characterPackageReuseBridge struct {
	request   CharacterMethodReuseRequestV1
	pin       domain.CharacterMethodImagePinV1
	packageID string
	expected  domain.Command
}

func (b *characterPackageReuseBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	return nil
}
func (b *characterPackageReuseBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, _ domain.Row) error {
	k, e := characterPublishedPackage(ctx, tx, p, c.ProjectID, c.BranchID, b.packageID)
	if e != nil {
		return e
	}
	if k.ManifestDigest != b.request.ManifestDigest {
		return domain.E("character_method_package_unverifiable", "固定包清单已不可核对")
	}
	expected := characterPackageReuseCommand(p, c.ProjectID, b.request, k)
	if !sameTextRevisionJSON(marshalJSON(c), marshalJSON(expected)) {
		return domain.E("character_method_reuse_invalid", "复用命令超出本次固定图范围")
	}
	pin, e := CharacterMethodOriginalImageTx(ctx, tx, p, domain.CharacterMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: c.ProjectID, BranchID: c.BranchID, ActorID: p.UserID}, b.pin.TakeID)
	if e != nil {
		return e
	}
	if pin != b.pin {
		return domain.E("character_method_package_unverifiable", "原包图片版本或实际字节已变化")
	}
	return nil
}
func (b *characterPackageReuseBridge) prepare(x *commandTx) {
	var payload struct {
		Spec domain.ReferenceSpec `json:"spec"`
	}
	if json.Unmarshal(b.expected.Payload, &payload) == nil {
		x.characterPackageReference = &payload.Spec
	}
}
func (b *characterPackageReuseBridge) verifyChanges(x *commandTx) error {
	id := domain.CharacterMethodDerivedID(b.request.CommandID, "reference", "fixed-package")
	if len(x.changes) != 1 || x.changes[0].ResourceType != "referenceBinding" || x.changes[0].ResourceID != id || x.changes[0].Before != nil {
		return domain.E("character_method_reuse_invalid", "复用不得改变原包或其他对象")
	}
	return nil
}
func (b *characterPackageReuseBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	_, e := tx.Exec(ctx, `INSERT INTO character_method_reuse_requests(command_id,package_id,canonical_request) VALUES($1,$2,$3)`, c.CommandID, b.packageID, string(canonical))
	return e
}
