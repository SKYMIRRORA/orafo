package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Clothing, scene and performance deliberately belong to each generated work.
type CharacterIdentityInvariants struct {
	Face  string `json:"face"`
	Hair  string `json:"hair"`
	Body  string `json:"body"`
	Marks string `json:"marks"`
}
type CharacterIdentitySource struct {
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
	EntityID  string `json:"entityId"`
	TakeID    string `json:"takeId"`
	AssetID   string `json:"assetId"`
	SHA256    string `json:"sha256"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}
type CharacterIdentityVersion struct {
	ID         string                      `json:"id"`
	IdentityID string                      `json:"identityId"`
	Number     int64                       `json:"number"`
	Name       string                      `json:"name"`
	Invariants CharacterIdentityInvariants `json:"invariants"`
	Source     CharacterIdentitySource     `json:"source"`
	ReviewNote string                      `json:"reviewNote"`
	CreatedAt  time.Time                   `json:"createdAt"`
}
type CharacterIdentity struct {
	ID              string                     `json:"id"`
	Name            string                     `json:"name"`
	Revision        int64                      `json:"revision"`
	LatestVersionID string                     `json:"latestVersionId"`
	Versions        []CharacterIdentityVersion `json:"versions"`
}
type CharacterIdentitySave struct {
	RequestID        string                      `json:"requestId"`
	IdentityID       string                      `json:"identityId"`
	ExpectedRevision int64                       `json:"expectedRevision"`
	Name             string                      `json:"name"`
	SourceProjectID  string                      `json:"sourceProjectId"`
	SourceBranchID   string                      `json:"sourceBranchId"`
	SourceEntityID   string                      `json:"sourceEntityId"`
	SourceTakeID     string                      `json:"sourceTakeId"`
	Invariants       CharacterIdentityInvariants `json:"invariants"`
	ReviewConfirmed  bool                        `json:"reviewConfirmed"`
	ReviewNote       string                      `json:"reviewNote"`
}

func (in CharacterIdentitySave) Validate() error {
	for _, id := range []string{in.RequestID, in.IdentityID, in.SourceProjectID, in.SourceBranchID, in.SourceEntityID, in.SourceTakeID} {
		if !ValidProjectRecipeID(id) {
			return E("invalid_argument", "人物基准需要完整原件、人物及请求UUID")
		}
	}
	if in.ExpectedRevision < 0 || !in.ReviewConfirmed || strings.TrimSpace(in.Name) == "" || utf8.RuneCountInString(in.Name) > 100 || strings.TrimSpace(in.ReviewNote) == "" || utf8.RuneCountInString(in.ReviewNote) > 1000 {
		return E("invalid_argument", "先人工核对原图，填写人物名称与核对说明，再明确保存固定基准")
	}
	for _, v := range []string{in.Invariants.Face, in.Invariants.Hair, in.Invariants.Body, in.Invariants.Marks} {
		if strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 1000 {
			return E("invalid_argument", "脸、发型、体态和标志均需明确填写；没有标志请填写无")
		}
	}
	return nil
}

type CharacterIdentityBind struct {
	RequestID         string `json:"requestId"`
	VersionID         string `json:"versionId"`
	ProjectID         string `json:"projectId"`
	BranchID          string `json:"branchId"`
	TargetEntityID    string `json:"targetEntityId"`
	ExpectedBindingID string `json:"expectedBindingId,omitempty"`
}

func (in CharacterIdentityBind) Validate() error {
	for _, id := range []string{in.RequestID, in.VersionID, in.ProjectID, in.BranchID, in.TargetEntityID} {
		if !ValidProjectRecipeID(id) {
			return E("invalid_argument", "绑定需固定版本、工程、角色与请求UUID")
		}
	}
	if in.ExpectedBindingID != "" && !ValidProjectRecipeID(in.ExpectedBindingID) {
		return E("invalid_argument", "原绑定身份无效")
	}
	return nil
}

type CharacterIdentityBinding struct {
	ID               string                   `json:"id"`
	IdentityID       string                   `json:"identityId"`
	VersionID        string                   `json:"versionId"`
	ProjectID        string                   `json:"projectId"`
	BranchID         string                   `json:"branchId"`
	TargetEntityID   string                   `json:"targetEntityId"`
	Number           int64                    `json:"number"`
	ReferenceAssetID string                   `json:"referenceAssetId"`
	ReferenceTakeID  string                   `json:"referenceTakeId"`
	ReuseRequestID   string                   `json:"reuseRequestId,omitempty"`
	RegisteredBytes  int64                    `json:"registeredBytes"`
	GenerationPrefix string                   `json:"generationPrefix"`
	Version          CharacterIdentityVersion `json:"version"`
	CreatedAt        time.Time                `json:"createdAt"`
}

func CharacterIdentityGenerationPrefix(v CharacterIdentityVersion) string {
	return fmt.Sprintf("[人物固定基准 %s / 版本 %s]\n参考图1为已人工核对的同一人物基准。保持脸部、发型、体态与识别标志，不改变人物身份。\n脸部：%s\n发型：%s\n体态：%s\n识别标志：%s\n本作品的服装、表演、姿势、灯光与场景可按下面要求变化。输出仍须人工核对，不能宣称身份一致性已自动验收。\n[/人物固定基准]\n", v.IdentityID, v.ID, v.Invariants.Face, v.Invariants.Hair, v.Invariants.Body, v.Invariants.Marks)
}
