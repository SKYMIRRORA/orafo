package domain

func (v *ResearchMethodEditPlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodEditPlanV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "request", "beforeDigest", "after", "afterDigest", "stage", "localOperations", "effects", "digest"}, nil)
}
func (v *ResearchMethodEditEffectV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodEditEffectV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"kind", "message"}, nil)
}
func (v *ResearchMethodWorkingStateV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodWorkingStateV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "claims", "claimReviews", "translations", "translationReviews"}, []string{"outline", "outlineReview", "draft", "draftReview"})
}
func (v *ResearchMethodClaimReviewV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimReviewV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claimId", "claimDigest", "sourcesDigest", "verdict", "reason", "actorId"}, nil)
}
func (v *ResearchMethodOutlineReviewV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodOutlineReviewV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"outlineDigest", "actorId", "confirmed", "reason"}, nil)
}
func (v *ResearchMethodTextPinV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTextPinV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"scriptId", "branchId", "revision", "document", "sha256"}, nil)
}
func (v *ResearchMethodDraftV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodDraftV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "outlineDigest", "text", "sections", "claims", "omittedClaims"}, nil)
}
func (v *ResearchMethodSectionBlocksV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodSectionBlocksV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"sectionId", "blockIds"}, nil)
}
func (v *ResearchMethodClaimPlacementV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimPlacementV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claimId", "anchor"}, nil)
}
func (v *ResearchMethodDraftReviewV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodDraftReviewV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"draftDigest", "claimsCheckDigest", "actorId", "coverageReviewed", "limitsReviewed", "reason"}, nil)
}
func (v *ResearchMethodTranslationV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "kind", "sourceDraftDigest", "text", "mappings"}, nil)
}
func (v *ResearchMethodTranslationMappingV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationMappingV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"sourceBlockId", "sourceRevision", "sourceSha256", "targetBlockIds", "reason"}, nil)
}
func (v *ResearchMethodTranslationReviewV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationReviewV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"translationDigest", "actorId", "meaningReviewed", "uncertaintyReviewed", "omissionsReviewed", "reason"}, nil)
}
func (v *ResearchMethodBudgetUsageV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodBudgetUsageV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"providerOperations", "reservedOutputTokens", "localOperations", "redo"}, nil)
}
