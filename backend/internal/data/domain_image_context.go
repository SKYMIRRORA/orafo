package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

// Called only after the original domain parent scope and source checks. The
// request never chooses this policy; definition and dependency lock must agree.
func domainImageContextTx(ctx context.Context, tx pgx.Tx, id, kind string) (string, error) {
	var query string
	switch kind {
	case "character-package":
		query = `SELECT definition,dependency_lock FROM character_method_invocations WHERE invocation_id=$1`
	case "story-short":
		query = `SELECT definition,dependency_lock FROM story_method_invocations WHERE invocation_id=$1`
	default:
		return "", domain.E("method_image_context_invalid", "没有对应的图像材料执行入口")
	}
	var raw, lock []byte
	if e := tx.QueryRow(ctx, query, id).Scan(&raw, &lock); e != nil {
		return "", e
	}
	var option struct {
		ImageContext string `json:"imageContext"`
	}
	if e := json.Unmarshal(raw, &option); e != nil {
		return "", e
	}
	validate := domain.ValidateDomainImageContext
	if kind == "story-short" {
		validate = domain.ValidateStoryImageContext
	}
	if e := validate(option.ImageContext); e != nil {
		return "", e
	}
	// Validate the saved lock even for an empty policy so removing a new fixed
	// declaration cannot downgrade a previously admitted invocation to legacy.
	// A valid old declaration still produces the same omitted empty source field.
	var pin struct {
		Skill struct {
			DomainExecution *domain.MethodDomainExecutionV1 `json:"domainExecution"`
		} `json:"skill"`
	}
	if e := json.Unmarshal(lock, &pin); e != nil {
		return "", e
	}
	envelope := pin.Skill.DomainExecution
	invalid := func() (string, error) {
		return "", domain.E("method_image_context_invalid", "原图像材料范围与已固定方法不一致")
	}
	if envelope == nil || envelope.Kind != kind || envelope.Validate() != nil {
		return invalid()
	}
	if kind == "character-package" {
		var definition domain.CharacterMethodExecutionV1
		if e := json.Unmarshal(raw, &definition); e != nil {
			return "", e
		}
		if !reflect.DeepEqual(&definition, envelope.Character) {
			return invalid()
		}
	} else {
		var definition domain.StoryMethodExecutionV1
		if e := json.Unmarshal(raw, &definition); e != nil {
			return "", e
		}
		if !reflect.DeepEqual(&definition, envelope.Story) {
			return invalid()
		}
	}
	return option.ImageContext, nil
}
