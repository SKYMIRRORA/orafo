package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type CharacterMethodImageVerifier func(context.Context, Principal, domain.CharacterMethodImagePinV1) error
type characterMethodVerifierKey struct{}

func WithCharacterMethodImageVerifier(ctx context.Context, v CharacterMethodImageVerifier) context.Context {
	return context.WithValue(ctx, characterMethodVerifierKey{}, v)
}
func characterMethodSourceAccess(ctx context.Context, q querier, p Principal, project, branch string) error {
	if !domain.ValidProjectRecipeID(p.UserID) || !domain.ValidProjectRecipeID(p.WorkspaceID) || !domain.ValidProjectRecipeID(project) || !domain.ValidProjectRecipeID(branch) {
		return domain.E("character_method_source_invalid", "角色来源范围无效")
	}
	m, e := collaborationAccess(ctx, q, p, project, false, false)
	if e != nil {
		return e
	}
	if !in(m.Role, "owner", "editor", "reviewer", "viewer") {
		return domain.E("not_found", "当前成员不能读取本项目")
	}
	_, e = branchRow(ctx, q, project, branch)
	return e
}
func characterMethodImagePin(ctx context.Context, q querier, project, branch, entity, take string) (domain.CharacterMethodImagePinV1, error) {
	var p domain.CharacterMethodImagePinV1
	e := q.QueryRow(ctx, `SELECT t.entity_id::text,t.id::text,t.revision,a.id::text,a.sha256,a.size,a.mime_type,a.width,a.height FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND e.project_id=$3 AND e.branch_id=$4 AND a.project_id=$3`, take, entity, project, branch).Scan(&p.EntityID, &p.TakeID, &p.TakeRevision, &p.AssetID, &p.SHA256, &p.Size, &p.MIMEType, &p.Width, &p.Height)
	if errors.Is(e, pgx.ErrNoRows) {
		return p, domain.E("character_method_source_unavailable", "角色原图或候选不属于当前项目方案")
	}
	if e != nil {
		return p, e
	}
	return p, p.Validate()
}
func characterMethodSourceIdentity(ctx context.Context, q querier, project, branch, entity, id string) (*domain.CharacterMethodIdentityV1, error) {
	if _, e := resolveDetailPin(ctx, q, project, branch, entity, domain.DetailPin{IdentityVersionID: id, StateVersionIDs: []string{}}); e != nil {
		return nil, e
	}
	row, e := detailVersion(ctx, q, project, branch, id)
	if e != nil {
		return nil, e
	}
	body, e := detailBody(row)
	if e != nil {
		return nil, e
	}
	v := &domain.CharacterMethodIdentityV1{DocumentID: domain.String(row, "document_id"), VersionID: id, VersionNumber: int64(domain.Number(row, "version_number")), ContentHash: domain.String(row, "content_hash"), Body: body}
	if e = q.QueryRow(ctx, `SELECT id::text,decision_number,action FROM entity_detail_decisions WHERE project_id=$1 AND branch_id=$2 AND version_id=$3 ORDER BY decision_number DESC LIMIT 1`, project, branch, id).Scan(&v.DecisionID, &v.DecisionNumber, &v.Decision); e != nil {
		return nil, e
	}
	if body.SourceTakeID != "" {
		image, e := characterMethodImagePin(ctx, q, project, branch, entity, body.SourceTakeID)
		if e != nil {
			return nil, e
		}
		v.SourceImage = &image
	}
	return v, v.Validate(entity)
}
func characterMethodSourceReference(ctx context.Context, q querier, project, branch, character string, selected domain.CharacterMethodReferenceSelectionV1) (*domain.CharacterMethodReferenceV1, error) {
	var raw, frozenRaw []byte
	var revision int64
	e := q.QueryRow(ctx, `SELECT revision,spec,source_snapshot FROM reference_bindings WHERE id=$1 AND project_id=$2 AND branch_id=$3`, selected.BindingID, project, branch).Scan(&revision, &raw, &frozenRaw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("character_method_source_unavailable", "原身份参考绑定暂不可读取")
	}
	if e != nil {
		return nil, e
	}
	if revision != selected.ExpectedRevision {
		return nil, domain.E("character_method_source_changed", "原身份参考已经修改，请核对实际版本")
	}
	var spec domain.ReferenceSpec
	if e = json.Unmarshal(raw, &spec); e != nil {
		return nil, e
	}
	if e = validReference(spec); e != nil {
		return nil, e
	}
	if spec.Role != "identity" || spec.Status != "confirmed" || spec.VersionPolicy != "fixed" || spec.Polarity != "include" || spec.Range.Kind != "whole" || spec.TakeID == "" || (spec.TargetEntityID != "" && spec.TargetEntityID != character) {
		return nil, domain.E("character_method_reference_invalid", "只能使用本角色或项目级明确确认的完整固定人物身份图")
	}
	actual, e := referenceSource(ctx, q, project, branch, spec)
	if e != nil {
		return nil, e
	}
	if _, e = validateDetailBinding(ctx, q, project, branch, spec); e != nil {
		return nil, e
	}
	var frozen domain.Row
	if e = json.Unmarshal(frozenRaw, &frozen); e != nil {
		return nil, e
	}
	asset := domain.DecodeRow(actual["asset"])
	original := domain.DecodeRow(frozen["asset"])
	if domain.String(actual, "takeId") != domain.String(frozen, "takeId") || domain.Number(actual, "takeRevision") != domain.Number(frozen, "takeRevision") {
		return nil, domain.E("character_method_source_changed", "参考固定候选已经变化")
	}
	for _, field := range []string{"id", "sha256", "size", "mimeType", "width", "height"} {
		if !reflect.DeepEqual(asset[field], original[field]) {
			return nil, domain.E("character_method_source_changed", "参考固定素材元数据与原绑定不一致")
		}
	}
	image, e := characterMethodImagePin(ctx, q, project, branch, spec.SourceEntityID, spec.TakeID)
	if e != nil {
		return nil, e
	}
	v := &domain.CharacterMethodReferenceV1{BindingID: selected.BindingID, Revision: revision, Role: spec.Role, VersionPolicy: spec.VersionPolicy, Status: spec.Status, Image: image}
	return v, v.Validate()
}

// A read-only current projection. It neither saves identity fields nor confirms
// a version. Source/admission callers must keep the same explicit selection.
func ResolveCharacterMethodSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.CharacterMethodSourceRequestV1) (domain.CharacterMethodSourcePreviewV1, error) {
	out := domain.CharacterMethodSourcePreviewV1{SchemaVersion: 1, Kind: "character-method-source-preview", ByteChecks: []domain.CharacterMethodByteCheckV1{}}
	if e := r.Validate(); e != nil {
		return out, e
	}
	if e := characterMethodSourceAccess(ctx, tx, p, project, r.BranchID); e != nil {
		return out, e
	}
	row, e := filmRow(ctx, tx, "creative_entities", r.EntityID, project, r.BranchID)
	if e != nil {
		return out, e
	}
	if domain.String(row, "type") != "character" || int64(domain.Number(row, "revision")) != r.ExpectedRevision {
		return out, domain.E("character_method_source_changed", "原角色类型或版本已经变化")
	}
	source := domain.CharacterMethodSourceV1{SchemaVersion: 1, Kind: "character-method-source", Scope: domain.CharacterMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: r.BranchID, ActorID: p.UserID}, Character: domain.CharacterMethodEntityV1{ID: r.EntityID, Revision: r.ExpectedRevision, Type: "character", Title: domain.String(row, "title")}, Description: r.Description, SourceNature: r.SourceNature}
	if r.IdentityVersionID != "" {
		source.Identity, e = characterMethodSourceIdentity(ctx, tx, project, r.BranchID, r.EntityID, r.IdentityVersionID)
		if e != nil {
			return out, e
		}
	}
	if r.Reference != nil {
		source.Reference, e = characterMethodSourceReference(ctx, tx, project, r.BranchID, r.EntityID, *r.Reference)
		if e != nil {
			return out, e
		}
	}
	images := []domain.CharacterMethodImagePinV1{}
	if source.Identity != nil && source.Identity.SourceImage != nil {
		images = append(images, *source.Identity.SourceImage)
	}
	if source.Reference != nil {
		images = append(images, source.Reference.Image)
	}
	checked := map[string]bool{}
	verify, _ := ctx.Value(characterMethodVerifierKey{}).(CharacterMethodImageVerifier)
	for _, image := range images {
		if checked[image.AssetID] {
			continue
		}
		if verify == nil {
			return out, domain.E("character_method_source_unverified", "原图片字节核验服务暂不可用，尚未证明来源完整")
		}
		if e = verify(ctx, p, image); e != nil {
			return out, e
		}
		checked[image.AssetID] = true
		out.ByteChecks = append(out.ByteChecks, domain.CharacterMethodByteCheckV1{AssetID: image.AssetID, SHA256: image.SHA256, Size: image.Size, Width: image.Width, Height: image.Height, Evidence: "original-byte-hash-and-full-image-decode"})
	}
	digest, e := domain.CharacterMethodSourceDigest(source)
	if e != nil {
		return out, e
	}
	out.Source, out.SourceDigest, out.IdentityConfirmed = source, digest, source.Identity != nil
	return out, nil
}
func (s *Store) PreviewCharacterMethodSource(ctx context.Context, p Principal, project string, r domain.CharacterMethodSourceRequestV1) (domain.CharacterMethodSourcePreviewV1, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var out domain.CharacterMethodSourcePreviewV1
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = ResolveCharacterMethodSourceTx(ctx, tx, p, project, r)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = characterMethodSourceAccess(ctx, s.Pool, p, project, r.BranchID); e != nil {
		return domain.CharacterMethodSourcePreviewV1{}, e
	}
	return out, nil
}
