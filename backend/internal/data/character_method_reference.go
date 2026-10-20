package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
)

func (x *commandTx) checkCharacterPackageReferenceTransition(before domain.Row, next domain.ReferenceSpec) error {
	var old domain.ReferenceSpec
	if before != nil {
		if e := strictValue(before["spec"], &old); e != nil {
			return e
		}
	}
	if old.CharacterPackagePin == nil && next.CharacterPackagePin == nil {
		return nil
	}
	if before == nil && x.characterPackageReference != nil && reflect.DeepEqual(*x.characterPackageReference, next) {
		return nil
	}
	// Existing references may be disabled, removed, renamed or reprioritized;
	// their fixed source, destination and reviewed lineage may not be swapped.
	if before != nil && old.CharacterPackagePin != nil {
		copy := next
		copy.Name, copy.Explanation, copy.Priority, copy.Status = old.Name, old.Explanation, old.Priority, old.Status
		if reflect.DeepEqual(copy, old) {
			return nil
		}
	}
	return domain.E("character_method_reuse_required", "已审核派生图关联只能从原固定角色包明确复用；普通引用不能新增或更换该来源")
}

// Every Brief resolution and runtime reference preparation reaches this check.
// The caller already proves project/branch access; all provenance below comes
// from server-published rows, original accepted generations and saved reviews.
func validateCharacterPackageBinding(ctx context.Context, q querier, project, branch string, spec domain.ReferenceSpec) error {
	p := spec.CharacterPackagePin
	if p == nil {
		return nil
	}
	if p.SchemaVersion != 1 || !domain.ValidProjectRecipeID(p.PackageID) || !domain.ValidSHA256(p.ManifestDigest) || spec.DetailPin == nil || len(spec.DetailPin.StateVersionIDs) != 0 || len(spec.DetailPin.Overrides) != 0 || spec.Role != "identity" || spec.VersionPolicy != "fixed" || spec.Polarity != "include" || spec.Origin != "manual" || spec.Range.Kind != "whole" {
		return domain.E("character_method_package_unverifiable", "已审核派生图必须固定原角色包、已确认身份与完整原图")
	}
	var workspace string
	if e := q.QueryRow(ctx, `SELECT workspace_id::text FROM projects WHERE id=$1 AND status='active'`, project).Scan(&workspace); e != nil {
		return e
	}
	k, e := characterPublishedPackageRecord(ctx, q, workspace, project, branch, p.PackageID)
	if e != nil {
		return e
	}
	identity := k.Manifest.Source.Identity
	if identity == nil || k.ManifestDigest != p.ManifestDigest || k.CharacterID != spec.SourceEntityID || identity.VersionID != spec.DetailPin.IdentityVersionID {
		return domain.E("character_method_package_unverifiable", "固定角色包、身份版本或来源范围不符")
	}
	// Check the saved version, including its original plate. resolveDetailPin
	// subsequently proves its current confirmation and original source integrity.
	version, e := detailVersion(ctx, q, project, branch, identity.VersionID)
	if e != nil {
		return e
	}
	if domain.String(version, "content_hash") != identity.ContentHash || domain.String(version, "document_id") != identity.DocumentID {
		return domain.E("character_method_package_unverifiable", "包内固定身份版本已经变化")
	}
	image, e := characterPackageReusePin(k, spec.TakeID)
	if e != nil {
		return e
	}
	actual, e := characterMethodImagePin(ctx, q, project, branch, spec.SourceEntityID, spec.TakeID)
	if e != nil {
		return e
	}
	if actual != image {
		return domain.E("character_method_package_unverifiable", "已审核原图的素材、版本或字节校验已变化")
	}
	// The immutable manifest alone is insufficient: all of its accepted views
	// must still have their original durable candidate and human review records.
	for _, entry := range k.Manifest.Entries {
		var candidateRaw, reviewRaw []byte
		e = q.QueryRow(ctx, `SELECT g.candidate,r.review FROM character_method_items i JOIN character_method_generations g ON g.item_id=i.id AND g.generation=i.generation JOIN character_method_reviews r ON r.item_id=i.id AND r.generation=i.generation WHERE i.invocation_id=$1 AND i.id=$2 AND i.kind='view' AND i.state='accepted' AND g.state='accepted' AND r.decision='accepted'`, k.InvocationID, domain.CharacterMethodDerivedID(k.InvocationID, "item/view", entry.Slot.Slot.Key)).Scan(&candidateRaw, &reviewRaw)
		if e != nil {
			return e
		}
		var c struct {
			Candidate *domain.CharacterMethodCandidateV1 `json:"candidate"`
		}
		var r domain.CharacterMethodReviewV1
		if json.Unmarshal(candidateRaw, &c) != nil || c.Candidate == nil || json.Unmarshal(reviewRaw, &r) != nil || !reflect.DeepEqual(*c.Candidate, entry.Candidate) || !reflect.DeepEqual(r, entry.Review) {
			return domain.E("character_method_package_unverifiable", "原固定包的人工作品检查或候选证明已不一致")
		}
	}
	return nil
}
