package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"
)

const AssetOrganizationLimit = 2000

type AssetMetadataValues struct {
	DisplayName string   `json:"displayName"`
	Tags        []string `json:"tags"`
	Purpose     string   `json:"purpose"`
}
type AssetNameRule struct {
	Mode   string `json:"mode"`
	Text   string `json:"text"`
	Start  int    `json:"start"`
	Digits int    `json:"digits"`
}
type AssetTagsRule struct {
	Mode   string   `json:"mode"`
	Values []string `json:"values"`
}
type AssetPurposeRule struct {
	Mode  string `json:"mode"`
	Value string `json:"value"`
}
type AssetCollectionRule struct {
	Mode string `json:"mode"`
	ID   string `json:"id"`
}
type AssetOrganizationRules struct {
	Name       AssetNameRule       `json:"name"`
	Tags       AssetTagsRule       `json:"tags"`
	Purpose    AssetPurposeRule    `json:"purpose"`
	Collection AssetCollectionRule `json:"collection"`
}
type AssetOrganizationInput struct {
	BranchID string                 `json:"branchId"`
	AssetIDs []string               `json:"assetIds"`
	Rules    AssetOrganizationRules `json:"rules"`
}
type AssetOrganizationItem struct {
	AssetID       string              `json:"assetId"`
	OriginalName  string              `json:"originalName"`
	MetadataID    string              `json:"metadataId"`
	Revision      int64               `json:"revision"`
	Before        AssetMetadataValues `json:"before"`
	After         AssetMetadataValues `json:"after"`
	ChangedFields []string            `json:"changedFields"`
}
type AssetCollectionChange struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Revision   int64    `json:"revision"`
	BeforeIDs  []string `json:"beforeIds"`
	AfterIDs   []string `json:"afterIds"`
	AddedIDs   []string `json:"addedIds"`
	RemovedIDs []string `json:"removedIds"`
}
type AssetOrganizationPreview struct {
	BranchID          string                  `json:"branchId"`
	AssetIDs          []string                `json:"assetIds"`
	Rules             AssetOrganizationRules  `json:"rules"`
	Items             []AssetOrganizationItem `json:"items"`
	Collection        *AssetCollectionChange  `json:"collection"`
	Digest            string                  `json:"digest"`
	ExpectedRevisions map[string]int64        `json:"expectedRevisions"`
	ChangedCount      int                     `json:"changedCount"`
	NoChange          bool                    `json:"noChange"`
	Warnings          []string                `json:"warnings"`
}
type AssetOrganizationConflict struct {
	AssetID      string `json:"assetId,omitempty"`
	CollectionID string `json:"collectionId,omitempty"`
	Field        string `json:"field"`
	Reason       string `json:"reason"`
}
type AssetOrganizationUndoPreview struct {
	CommandID         string                      `json:"commandId"`
	BranchID          string                      `json:"branchId"`
	AssetIDs          []string                    `json:"assetIds"`
	Items             []AssetOrganizationItem     `json:"items"`
	Collection        *AssetCollectionChange      `json:"collection"`
	Conflicts         []AssetOrganizationConflict `json:"conflicts"`
	CanUndo           bool                        `json:"canUndo"`
	Digest            string                      `json:"digest"`
	ExpectedRevisions map[string]int64            `json:"expectedRevisions"`
}

func AssetOrganizationLimits() Row {
	return Row{"maxAssets": AssetOrganizationLimit, "maxDisplayName": 300, "maxTags": 50, "maxTagLength": 80, "maxPurpose": 500, "maxNumberDigits": 9, "maxStartNumber": 999999999}
}
func assetText(s string, n int, empty bool) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= n && (empty || strings.TrimSpace(s) != "")
}
func ValidateAssetMetadata(v AssetMetadataValues) error {
	if !assetText(v.DisplayName, 300, false) || !assetText(v.Purpose, 500, true) || v.Tags == nil || len(v.Tags) > 50 {
		return E("invalid_asset_metadata", "显示名称、用途或标签不符合长度要求")
	}
	seen := map[string]bool{}
	for _, tag := range v.Tags {
		if !assetText(tag, 80, false) || tag != strings.TrimSpace(tag) || seen[tag] {
			return E("invalid_asset_metadata", "标签需为去除首尾空白的不重复文字")
		}
		seen[tag] = true
	}
	return nil
}
func (r AssetOrganizationRules) Validate() error {
	if !oneOf(r.Name.Mode, "keep", "prefix", "suffix", "number") || !assetText(r.Name.Text, 300, true) || r.Name.Start < 0 || r.Name.Start > 999999999 || r.Name.Digits < 1 || r.Name.Digits > 9 {
		return E("invalid_asset_rule", "名称规则无效")
	}
	if !oneOf(r.Tags.Mode, "keep", "add", "remove", "replace") || r.Tags.Values == nil || len(r.Tags.Values) > 50 {
		return E("invalid_asset_rule", "标签规则无效")
	}
	if e := ValidateAssetMetadata(AssetMetadataValues{DisplayName: "校验", Tags: r.Tags.Values}); e != nil {
		return e
	}
	if !oneOf(r.Purpose.Mode, "keep", "set", "clear") || !assetText(r.Purpose.Value, 500, true) || (r.Purpose.Mode == "set" && strings.TrimSpace(r.Purpose.Value) == "") {
		return E("invalid_asset_rule", "用途规则无效")
	}
	if !oneOf(r.Collection.Mode, "keep", "add", "remove") || (r.Collection.Mode != "keep" && !ValidID(r.Collection.ID)) {
		return E("invalid_asset_rule", "请指定当前方案的素材集合")
	}
	return nil
}
func oneOf(v string, choices ...string) bool {
	for _, c := range choices {
		if v == c {
			return true
		}
	}
	return false
}
func ApplyAssetRules(before AssetMetadataValues, r AssetOrganizationRules, index int) (AssetMetadataValues, []string, error) {
	after := before
	after.Tags = append([]string{}, before.Tags...)
	switch r.Name.Mode {
	case "prefix":
		after.DisplayName = r.Name.Text + before.DisplayName
	case "suffix":
		after.DisplayName = before.DisplayName + r.Name.Text
	case "number":
		if r.Name.Start+index > 999999999 {
			return after, nil, E("invalid_asset_rule", "编号超过上限")
		}
		after.DisplayName = fmt.Sprintf("%s%0*d", r.Name.Text, r.Name.Digits, r.Name.Start+index)
	}
	values := map[string]bool{}
	for _, v := range r.Tags.Values {
		values[v] = true
	}
	switch r.Tags.Mode {
	case "replace":
		after.Tags = append([]string{}, r.Tags.Values...)
	case "add":
		existing := map[string]bool{}
		for _, v := range after.Tags {
			existing[v] = true
		}
		for _, v := range r.Tags.Values {
			if !existing[v] {
				after.Tags = append(after.Tags, v)
				existing[v] = true
			}
		}
	case "remove":
		after.Tags = []string{}
		for _, v := range before.Tags {
			if !values[v] {
				after.Tags = append(after.Tags, v)
			}
		}
	}
	switch r.Purpose.Mode {
	case "set":
		after.Purpose = r.Purpose.Value
	case "clear":
		after.Purpose = ""
	}
	if e := ValidateAssetMetadata(after); e != nil {
		return after, nil, e
	}
	fields := []string{}
	if before.DisplayName != after.DisplayName {
		fields = append(fields, "displayName")
	}
	if !reflect.DeepEqual(before.Tags, after.Tags) {
		fields = append(fields, "tags")
	}
	if before.Purpose != after.Purpose {
		fields = append(fields, "purpose")
	}
	return after, fields, nil
}
func AssetDigest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
