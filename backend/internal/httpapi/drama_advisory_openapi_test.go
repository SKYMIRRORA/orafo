package httpapi

import (
	"testing"

	"orafo/internal/domain"
)

func TestDramaWritingPlanOpenAPIPrepareIdentityContract(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	prepare := paths["/runtime/drama-agents/v1/plans/prepare"].(domain.Row)["post"].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	validator := dramaProductionValidator(t, schemas, prepare["schema"].(domain.Row))
	const id = "11111111-1111-4111-8111-111111111111"
	const reviewID = "22222222-2222-4222-8222-222222222222"
	valid := func() map[string]any {
		v := dramaProductionJSON(t, prepare["example"]).(map[string]any)
		v["taskType"], v["planId"], v["expectedPlanRevision"] = "episode.revise", id, 1
		v["writingPlanContext"] = map[string]any{"schemaVersion": 1, "artifactId": id, "reviewArtifactId": reviewID}
		return v
	}
	if err := validator.Validate(valid()); err != nil {
		t.Fatal("explicit native revision with reviewed plan rejected", err)
	}
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
	}{
		{"professional result is not canonical", func(v map[string]any) { v["taskType"] = "professional.episode_writer" }},
		{"new draft is not native revision", func(v map[string]any) { v["taskType"] = "episode.draft" }},
		{"same original plan required", func(v map[string]any) { delete(v, "planId") }},
		{"current plan revision required", func(v map[string]any) { delete(v, "expectedPlanRevision") }},
		{"no schema fallback", func(v map[string]any) { v["writingPlanContext"].(map[string]any)["schemaVersion"] = 2 }},
		{"complete review identity required", func(v map[string]any) { delete(v["writingPlanContext"].(map[string]any), "reviewArtifactId") }},
		{"no client payload or approval", func(v map[string]any) {
			v["writingPlanContext"].(map[string]any)["payload"] = map[string]any{"approved": true}
		}},
		{"candidate is an independent input", func(v map[string]any) { v["candidateArtifactId"] = id }},
		{"rework retains its original identity", func(v map[string]any) {
			v["replaceTaskId"], v["reworkReceiptId"], v["expectedTaskRevision"] = id, id, 1
		}},
		{"findings cannot change the operation", func(v map[string]any) { v["recheckFindingIds"] = []string{id} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := valid()
			tc.edit(v)
			if validator.Validate(v) == nil {
				t.Fatal("unsafe public request accepted by schema", v)
			}
		})
	}
}

func TestRuntimePlanListDocumentsRestrictedProfessionalGap(t *testing.T) {
	paths, schemas := rwfFixture()
	op := paths["/runtime/plans"].(domain.Row)["get"].(domain.Row)
	response := op["responses"].(domain.Row)["200"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	validator := dramaProductionValidator(t, schemas, response["schema"].(domain.Row))
	for _, count := range []int{0, 1, 100} {
		if err := validator.Validate(dramaProductionJSON(t, domain.Row{"plans": []any{}, "restrictedProfessionalPlans": count})); err != nil {
			t.Fatalf("bounded explicit history gap %d rejected: %v", count, err)
		}
	}
	for _, count := range []any{-1, 101, 0.5, "1"} {
		if validator.Validate(dramaProductionJSON(t, domain.Row{"plans": []any{}, "restrictedProfessionalPlans": count})) == nil {
			t.Fatalf("invalid history gap accepted: %v", count)
		}
	}
}
