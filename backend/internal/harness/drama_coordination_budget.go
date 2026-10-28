package harness

import "errors"

// The non-executing drama coordinator records only allocations explicitly
// admitted so far, including replaced task generations. MaxOutputTokens is the
// sum of those generations' per-call ceilings, not a single provider ceiling,
// actual token usage, or advance approval for later work. Child budgets still
// pass Budget.Validate and the dedicated eight-step/zero-media admission.
func validateDramaCoordinationAllocation(b Budget) error {
	scalars := b
	scalars.MaxOutputTokens = 1
	if err := scalars.Validate(); err != nil {
		return err
	}
	if b.MaxImages != 0 || b.MaxAudio != 0 || b.MaxVideos != 0 {
		return errors.New("DRAMA_COORDINATION_ALLOCATION_INVALID: no media allocation")
	}
	// Validate MaxSteps before multiplication, retaining its original 32 bound.
	// Each admitted generation has at least one step and at most 16384 tokens
	// per call, so the sum of generation ceilings is necessarily within this.
	if b.MaxOutputTokens < 1 || b.MaxOutputTokens > b.MaxSteps*16384 {
		return errors.New("DRAMA_COORDINATION_ALLOCATION_INVALID: accumulated per-call ceilings exceed approved steps")
	}
	return nil
}
