package domain

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// A source is a scoped read projection, never a bearer permission. The data
// resolver must re-read current authority, resources and original bytes.
type CharacterMethodScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}

func (s CharacterMethodScopeV1) Validate() error {
	for _, id := range []string{s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID} {
		if !ValidProjectRecipeID(id) {
			return E("character_method_source_invalid", "角色包需要完整的项目、方案与作者身份")
		}
	}
	return nil
}

type CharacterMethodEntityV1 struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Type     string `json:"type"`
	Title    string `json:"title"`
}
type CharacterMethodImagePinV1 struct {
	EntityID     string `json:"entityId"`
	TakeID       string `json:"takeId"`
	TakeRevision int64  `json:"takeRevision"`
	AssetID      string `json:"assetId"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	MIMEType     string `json:"mimeType"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

func (p CharacterMethodImagePinV1) Validate() error {
	for _, id := range []string{p.EntityID, p.TakeID, p.AssetID} {
		if !ValidProjectRecipeID(id) {
			return E("character_method_image_invalid", "图像需要实际对象、候选与素材身份")
		}
	}
	if p.TakeRevision < 1 || !ValidSHA256(p.SHA256) || p.Size < 1 || p.Size >= 10_000_000 || (p.MIMEType != "image/png" && p.MIMEType != "image/jpeg") || p.Width < 1 || p.Height < 1 || p.Width > 16_777_216 || p.Height > 16_777_216 || int64(p.Width)*int64(p.Height) > 16_777_216 {
		return E("character_method_image_invalid", "角色图像需要可核对的PNG/JPEG原始字节、尺寸和版本；参考图小于10MB")
	}
	return nil
}

type CharacterMethodReferenceV1 struct {
	BindingID     string                    `json:"bindingId"`
	Revision      int64                     `json:"revision"`
	Role          string                    `json:"role"`
	VersionPolicy string                    `json:"versionPolicy"`
	Status        string                    `json:"status"`
	Image         CharacterMethodImagePinV1 `json:"image"`
}

func (r CharacterMethodReferenceV1) Validate() error {
	if !ValidProjectRecipeID(r.BindingID) || r.Revision < 1 || r.Role != "identity" || r.VersionPolicy != "fixed" || r.Status != "confirmed" {
		return E("character_method_reference_invalid", "只接受明确确认并固定候选版本的人物身份参考")
	}
	return r.Image.Validate()
}

type CharacterMethodIdentityV1 struct {
	DocumentID     string                     `json:"documentId"`
	VersionID      string                     `json:"versionId"`
	VersionNumber  int64                      `json:"versionNumber"`
	DecisionID     string                     `json:"decisionId"`
	DecisionNumber int64                      `json:"decisionNumber"`
	Decision       string                     `json:"decision"`
	ContentHash    string                     `json:"contentHash"`
	Body           DetailBody                 `json:"body"`
	SourceImage    *CharacterMethodImagePinV1 `json:"sourceImage,omitempty"`
}

func (v CharacterMethodIdentityV1) sourceRow() Row {
	if v.SourceImage == nil {
		return Row{}
	}
	p := v.SourceImage
	return Row{"sha256": p.SHA256, "mimeType": p.MIMEType, "size": p.Size}
}
func (v CharacterMethodIdentityV1) Validate(characterID string) error {
	for _, id := range []string{v.DocumentID, v.VersionID, v.DecisionID} {
		if !ValidProjectRecipeID(id) {
			return E("character_method_identity_invalid", "身份版本与确认决定身份不完整")
		}
	}
	if v.VersionNumber < 1 || v.DecisionNumber < 1 || v.Decision != "confirmed" || !ValidSHA256(v.ContentHash) {
		return E("character_method_identity_unconfirmed", "请确认实际保存的身份版本；草稿和模型提案不等于确认")
	}
	if e := ValidateDetailBody("character", "identity", v.Body); e != nil {
		return e
	}
	if v.Body.SourceNature == "unspecified" || strings.TrimSpace(v.Body.SourceNote) == "" {
		return E("character_method_identity_unconfirmed", "先明确身份资料的来源或创作意图")
	}
	if v.SourceImage != nil {
		if e := v.SourceImage.Validate(); e != nil {
			return e
		}
		if v.SourceImage.EntityID != characterID || v.Body.SourceTakeID != v.SourceImage.TakeID {
			return E("character_method_source_changed", "身份原件不属于本角色的原候选")
		}
	} else if v.Body.SourceTakeID != "" {
		return E("character_method_source_changed", "身份原件缺少实际素材证明")
	}
	if DetailContentHash("identity", v.Body, v.sourceRow()) != v.ContentHash {
		return E("character_method_source_changed", "原身份内容与字节摘要不一致")
	}
	return nil
}

type CharacterMethodSourceV1 struct {
	SchemaVersion int                         `json:"schemaVersion"`
	Kind          string                      `json:"kind"`
	Scope         CharacterMethodScopeV1      `json:"scope"`
	Character     CharacterMethodEntityV1     `json:"character"`
	Description   string                      `json:"description"`
	SourceNature  string                      `json:"sourceNature"`
	Reference     *CharacterMethodReferenceV1 `json:"reference,omitempty"`
	Identity      *CharacterMethodIdentityV1  `json:"identity,omitempty"`
}

func (s CharacterMethodSourceV1) Validate() error {
	if e := s.Scope.Validate(); e != nil {
		return e
	}
	if s.SchemaVersion != 1 || s.Kind != "character-method-source" || !ValidProjectRecipeID(s.Character.ID) || s.Character.Revision < 1 || s.Character.Type != "character" || strings.TrimSpace(s.Character.Title) == "" {
		return E("character_method_source_invalid", "请选择本方案中实际存在的角色对象")
	}
	if !utf8.ValidString(s.Description) || strings.TrimSpace(s.Description) == "" || utf8.RuneCountInString(s.Description) > 4000 || (s.SourceNature != "recorded" && s.SourceNature != "creative" && s.SourceNature != "unspecified") {
		return E("character_method_source_invalid", "提供1–4000字符的原始角色描述并明确来源性质")
	}
	if s.Reference != nil {
		if e := s.Reference.Validate(); e != nil {
			return e
		}
	}
	if s.Identity != nil {
		return s.Identity.Validate(s.Character.ID)
	}
	return nil
}
func (s *CharacterMethodSourceV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodSourceV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "kind", "scope", "character", "description", "sourceNature"}); e != nil {
		return e
	}
	*s = CharacterMethodSourceV1(p)
	return s.Validate()
}
func CharacterMethodSourceDigest(s CharacterMethodSourceV1) (string, error) {
	if e := s.Validate(); e != nil {
		return "", e
	}
	raw, e := json.Marshal(s)
	if e != nil {
		return "", e
	}
	return ScriptHash(string(raw)), nil
}
