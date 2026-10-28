package harness

import (
	"testing"

	"github.com/google/uuid"
)

func TestDramaCoordinationAllocationBounds(t *testing.T) {
	base := Budget{MaxSteps: 22, MaxOutputTokens: 20480, MaxDurationSeconds: 600}
	if err := validateDramaCoordinationAllocation(base); err != nil {
		t.Fatal(err)
	}
	if err := validateDramaCoordinationAllocation(Budget{MaxSteps: 32, MaxOutputTokens: 32 * 16384, MaxDurationSeconds: 86400}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*Budget)
	}{
		{"zero steps", func(b *Budget) { b.MaxSteps = 0 }},
		{"above32 steps", func(b *Budget) { b.MaxSteps = 33 }},
		{"zero output", func(b *Budget) { b.MaxOutputTokens = 0 }},
		{"negative output", func(b *Budget) { b.MaxOutputTokens = -1 }},
		{"above bounded sum", func(b *Budget) { b.MaxOutputTokens = b.MaxSteps*16384 + 1 }},
		{"negative deadline", func(b *Budget) { b.MaxDurationSeconds = -1 }},
		{"above86400 deadline", func(b *Budget) { b.MaxDurationSeconds = 86401 }},
		{"image allocation", func(b *Budget) { b.MaxImages = 1 }},
		{"audio allocation", func(b *Budget) { b.MaxAudio = 1 }},
		{"video allocation", func(b *Budget) { b.MaxVideos = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := base
			tc.change(&bad)
			if validateDramaCoordinationAllocation(bad) == nil {
				t.Fatal("invalid coordinator allocation admitted", bad)
			}
		})
	}
}

func TestDramaCoordinationAllocationDoesNotExpandSingleRunOrGenericPlan(t *testing.T) {
	child := Budget{MaxSteps: 8, MaxOutputTokens: 16384, MaxDurationSeconds: 600}
	if err := child.Validate(); err != nil {
		t.Fatal(err)
	}
	child.MaxOutputTokens++
	if child.Validate() == nil {
		t.Fatal("single Run output ceiling expanded")
	}
	request := dramaE2EPrepare(uuid.NewString(), "episode.draft")
	request.Budget.MaxSteps, request.Limits["maxModelSteps"] = 9, 9
	if _, err := validateDramaPrepare(request); err == nil {
		t.Fatal("single drama Run above8 admitted")
	}
	request.Budget.MaxSteps, request.Limits["maxModelSteps"] = 8, 8
	request.Budget.MaxOutputTokens, request.Limits["outputTokenLimit"] = 16385, 16385
	if _, err := validateDramaPrepare(request); err == nil {
		t.Fatal("single drama call above16384 admitted")
	}
	generic := ProductionSpec{Goal: "same existing generic plan boundary", MaxConcurrent: 1, Budget: Budget{MaxSteps: 22, MaxOutputTokens: 20480, MaxDurationSeconds: 600}, Tasks: []ProductionTaskSpec{{LocalID: "existing", RoleID: "script_editor", RoleRevision: 1, Recipe: "text.prepare", TargetObjectID: uuid.NewString(), Goal: "existing text", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 600}}}}
	if generic.Validate() == nil {
		t.Fatal("generic production admission expanded")
	}
}
