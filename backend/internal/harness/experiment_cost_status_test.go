package harness

import "testing"

func TestExperimentCostStatusDerivation(t *testing.T) {
	for _, tc := range []struct {
		held, settled, released int
		want                    string
	}{
		{0, 0, 0, "unreported"},
		{1, 0, 0, "pending"},
		{2, 1, 3, "pending"},
		{0, 1, 0, "reported"},
		{0, 1, 4, "reported"},
		{0, 0, 1, "released"},
	} {
		if got := experimentCostStatusFromCounts(tc.held, tc.settled, tc.released); got != tc.want {
			t.Errorf("experimentCostStatusFromCounts(%d,%d,%d) = %q, want %q", tc.held, tc.settled, tc.released, got, tc.want)
		}
	}
}
