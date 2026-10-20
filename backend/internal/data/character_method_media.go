package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type CharacterMethodItemV1 struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Key        string `json:"key"`
	Generation int    `json:"generation"`
	Revision   int64  `json:"revision"`
	State      string `json:"state"`
	Reason     string `json:"reason"`
}
type CharacterMethodMediaSourceV1 struct {
	ImageContext       string                               `json:"imageContext,omitempty"`
	RedoNote           string                               `json:"redoNote"`
	SchemaVersion      int                                  `json:"schemaVersion"`
	InvocationID       string                               `json:"invocationId"`
	ItemID             string                               `json:"itemId"`
	Kind               string                               `json:"kind"`
	Generation         int                                  `json:"generation"`
	Source             domain.CharacterMethodSourceV1       `json:"source"`
	SourceDigest       string                               `json:"sourceDigest"`
	Direction          *domain.CharacterMethodDirectionV1   `json:"direction,omitempty"`
	Slot               *domain.CharacterMethodPlannedSlotV1 `json:"slot,omitempty"`
	Plan               *domain.CharacterMethodViewPlanV1    `json:"plan,omitempty"`
	Image              *domain.CharacterMethodImagePinV1    `json:"image,omitempty"`
	MaxOutputTokens    int                                  `json:"maxOutputTokens"`
	MaxDurationSeconds int                                  `json:"maxDurationSeconds"`
	Digest             string                               `json:"digest"`
}

// Parent lock is held by mutating callers before project/member locks. Read
// callers use the same actual lineage; request fields never choose the source.
func ResolveCharacterMethodMediaTx(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.CharacterMethodActionV1, item string, generation int, admission bool) (CharacterMethodMediaSourceV1, error) {
	var out CharacterMethodMediaSourceV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if !domain.ValidProjectRecipeID(item) || generation < 1 {
		return out, domain.E("character_method_media_invalid", "原图像槽与代次无效")
	}
	r, e := CharacterMethodRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true)
	if e != nil {
		return out, e
	}
	if r.SourceDigest != a.SourceDigest || admission && r.Revision != a.ExpectedRevision {
		return out, domain.E("character_method_source_changed", "原来源或计划版本已变化")
	}
	var i CharacterMethodItemV1
	var spec []byte
	var redoNote string
	e = tx.QueryRow(ctx, `SELECT id,kind,item_key,generation,revision,state,reason,spec,redo_note FROM character_method_items WHERE invocation_id=$1 AND id=$2`, a.InvocationID, item).Scan(&i.ID, &i.Kind, &i.Key, &i.Generation, &i.Revision, &i.State, &i.Reason, &spec, &redoNote)
	if e != nil {
		return out, e
	}
	if i.Generation != generation || admission && i.State != "waiting_input" {
		return out, domain.E("character_method_media_conflict", "原图像槽已有操作或代次已变化，请先核对原结果")
	}
	current, e := ResolveCharacterMethodSourceTx(ctx, tx, p, project, r.SourceRequest)
	if e != nil {
		return out, e
	}
	if current.SourceDigest != r.SourceDigest {
		return out, domain.E("character_method_source_changed", "原身份或来源已发生方法外修改")
	}
	out = CharacterMethodMediaSourceV1{SchemaVersion: 1, InvocationID: a.InvocationID, ItemID: item, Kind: i.Kind, Generation: generation, Source: r.Source, SourceDigest: r.SourceDigest, MaxOutputTokens: 1, MaxDurationSeconds: r.Input.Budget.MaxDurationSeconds}
	out.RedoNote = redoNote
	out.ImageContext, e = domainImageContextTx(ctx, tx, a.InvocationID, "character-package")
	if e != nil {
		return out, e
	}
	switch i.Kind {
	// Redo instructions remain explicit per-generation material. The original
	// identity, baseline, slot intent and earlier result are never overwritten.
	case "identity-proposal":
		if r.Stage != "identity" || r.Source.Identity != nil || r.Input.IdentityProposalTokens <= 0 || generation != 1 {
			return out, domain.E("character_method_media_conflict", "当前阶段不接受新的身份文字提案")
		}
		out.MaxOutputTokens = r.Input.IdentityProposalTokens
	case "direction":
		if r.Stage != "direction" || r.Source.Identity == nil {
			return out, domain.E("character_method_identity_required", "请先单独确认身份再制作方向图")
		}
		var d domain.CharacterMethodDirectionV1
		if e = json.Unmarshal(spec, &d); e != nil {
			return out, e
		}
		if e = d.Validate(); e != nil {
			return out, e
		}
		out.Direction = &d
		if r.Source.Reference != nil {
			image := r.Source.Reference.Image
			out.Image = &image
		} else if r.Source.Identity.SourceImage != nil {
			image := *r.Source.Identity.SourceImage
			out.Image = &image
		}
	case "view":
		if r.Stage != "images" && r.Stage != "consistency" {
			return out, domain.E("character_method_plan_required", "请先固定所选方向和完整视图计划")
		}
		var raw []byte
		var plan domain.CharacterMethodViewPlanV1
		if e = tx.QueryRow(ctx, `SELECT plan FROM character_method_view_plans WHERE invocation_id=$1`, a.InvocationID).Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &plan); e != nil {
			return out, e
		}
		compiled, err := domain.CompileCharacterMethodViewPlanV1(r.Source, plan.Request)
		if err != nil {
			return out, err
		}
		if !reflect.DeepEqual(compiled, plan) || plan.Request.InvocationID != a.InvocationID {
			return out, domain.E("character_method_unverifiable", "原视图计划无法核对")
		}
		for _, slot := range plan.Slots {
			if slot.Slot.Key == i.Key {
				v := slot
				out.Slot = &v
			}
		}
		if out.Slot == nil {
			return out, domain.E("character_method_unverifiable", "当前图像槽不在原固定计划中")
		}
		out.Plan = &plan
		image := plan.Request.Direction.Candidate
		out.Image = &image
	default:
		return out, domain.E("character_method_media_invalid", "未实现的角色候选类型")
	}
	if out.Image != nil {
		actual, err := characterMethodImagePin(ctx, tx, project, a.BranchID, out.Image.EntityID, out.Image.TakeID)
		if err != nil {
			return out, err
		}
		if actual != *out.Image {
			return out, domain.E("character_method_source_changed", "固定原图已变化")
		}
		verify, _ := ctx.Value(characterMethodVerifierKey{}).(CharacterMethodImageVerifier)
		if verify == nil {
			return out, domain.E("character_method_source_unverified", "原图字节核验暂不可用")
		}
		if e = verify(ctx, p, *out.Image); e != nil {
			return out, e
		}
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = Hash(string(raw))
	return out, nil
}

func CharacterMethodOriginalImageTx(ctx context.Context, tx pgx.Tx, p Principal, scope domain.CharacterMethodScopeV1, take string) (domain.CharacterMethodImagePinV1, error) {
	var empty domain.CharacterMethodImagePinV1
	if e := characterMethodSourceAccess(ctx, tx, p, scope.ProjectID, scope.BranchID); e != nil {
		return empty, e
	}
	var entity string
	if e := tx.QueryRow(ctx, `SELECT entity_id::text FROM takes WHERE id=$1 AND project_id=$2 AND branch_id=$3`, take, scope.ProjectID, scope.BranchID).Scan(&entity); e != nil {
		return empty, e
	}
	pin, e := characterMethodImagePin(ctx, tx, scope.ProjectID, scope.BranchID, entity, take)
	if e != nil {
		return empty, e
	}
	verify, _ := ctx.Value(characterMethodVerifierKey{}).(CharacterMethodImageVerifier)
	if verify == nil {
		return empty, domain.E("character_method_source_unverified", "原图实际字节尚不可核对")
	}
	if e = verify(ctx, p, pin); e != nil {
		return empty, e
	}
	return pin, nil
}
