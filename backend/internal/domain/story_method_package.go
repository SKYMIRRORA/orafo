package domain

type StoryMethodDeliverySelectionV1 struct {
	DeliveryID string `json:"deliveryId"`
	PackageID  string `json:"packageId"`
	RenderID   string `json:"renderId"`
}

func (v StoryMethodDeliverySelectionV1) Validate() error {
	for _, id := range []string{v.DeliveryID, v.PackageID, v.RenderID} {
		if !ValidProjectRecipeID(id) {
			return E("story_method_package_invalid", "请选择实际固定版本、交付包与成片")
		}
	}
	return nil
}

type StoryMethodDeliveryProofV1 struct {
	SchemaVersion          int                            `json:"schemaVersion"`
	Identity               FilmIdentityV1                 `json:"identity"`
	Selection              StoryMethodDeliverySelectionV1 `json:"selection"`
	BriefID                string                         `json:"briefId"`
	BriefRevision          int64                          `json:"briefRevision"`
	DeliveryManifestSHA256 string                         `json:"deliveryManifestSha256"`
	SealCommandID          string                         `json:"sealCommandId"`
	SealRequestHash        string                         `json:"sealRequestHash"`
	RenderVersion          int                            `json:"renderVersion"`
	RenderPlanDigest       string                         `json:"renderPlanDigest"`
	RenderSnapshotDigest   string                         `json:"renderSnapshotDigest"`
	Output                 RenderOutput                   `json:"output"`
	Editing                StoryMethodEditCheckV1         `json:"editing"`
	Files                  []DeliveryFile                 `json:"files"`
	Digest                 string                         `json:"digest"`
}
