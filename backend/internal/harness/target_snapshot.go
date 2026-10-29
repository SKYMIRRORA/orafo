package harness

import "orafo/internal/domain"

// TargetSnapshot is the target revision observed by ordinary HTTP admission.
// It is provenance only: changing the target must not invalidate a paid result.
// It is deliberately independent of Brief revision fences and omitted for legacy
// or project-scoped Runs where no target revision was observed.
type TargetSnapshot struct {
	SchemaVersion int    `json:"schemaVersion"`
	EntityID      string `json:"entityId"`
	Revision      int64  `json:"revision"`
}

// ArtifactProvenance attaches server-owned run identity and target evidence.
// Copy both inputs so a sink cannot mutate a spooled artifact or frozen Run.
func ArtifactProvenance(run Run, source map[string]any) domain.Row {
	out := domain.Row{}
	for key, value := range source {
		out[key] = value
	}
	out["runId"], out["branchId"] = run.ID, run.Scope.BranchID
	if binding := run.AgentMedia; binding != nil {
		out["agentMedia"] = map[string]any{"schemaVersion": 1, "kind": AgentMediaKindV1, "personaId": binding.PersonaID, "operationId": binding.OperationID, "definitionRef": binding.DefinitionRef, "prepareCommandId": binding.PrepareCommandID, "inputDigest": binding.InputDigest, "sourceDigest": binding.SourceDigest, "quoteDigest": binding.QuoteDigest}
	}
	// The admitted caller goal and the provider's actual compiled prompt can
	// differ. Preserve both: imports have no runtime history to recover Goal.
	out["requestGoal"] = run.Goal
	// Keep the explicitly selected and frozen route with the offline artifact.
	// This is execution provenance, not part of the creative source fingerprint.
	for _, key := range []string{"imageCapabilityId", "imageCapabilityModel", "imageCapabilityConfigurationId"} {
		delete(out, key)
	}
	if run.ImageCapabilityID != "" {
		out["imageCapabilityId"] = run.ImageCapabilityID
		out["imageCapabilityModel"] = run.ImageCapabilityModel
		out["imageCapabilityConfigurationId"] = run.ImageCapabilityConfigurationID
	}
	delete(out, "referenceInputs")
	if len(run.ReferenceInputs) > 0 {
		out["referenceInputs"] = append([]FrozenReferenceInput{}, run.ReferenceInputs...)
	}
	delete(out, "targetSnapshot")
	if target := run.TargetSnapshot; target != nil && target.SchemaVersion == 1 && target.Revision > 0 && len(run.Scope.ObjectIDs) == 1 && target.EntityID == run.Scope.ObjectIDs[0] {
		out["targetSnapshot"] = *target
	}
	return domain.Row(characterIdentityProvenance(run, out))
}
