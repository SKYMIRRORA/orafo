package data

import (
	"encoding/json"
	"math"
	"math/big"
	"strconv"
)

type AudioDeliveryTargetResult struct {
	Status    string   `json:"status"`
	Measured  *float64 `json:"measured"`
	Target    *float64 `json:"target"`
	Tolerance *float64 `json:"tolerance"`
}
type AudioDeliveryTargetCheck struct {
	Overall        string                    `json:"overall"`
	IntegratedLUFS AudioDeliveryTargetResult `json:"integratedLufs"`
	TruePeakDBTP   AudioDeliveryTargetResult `json:"truePeakDbtp"`
}

// Compare actual measurement decimals without display rounding or an epsilon.
// A configured target never passes an absent or unmeasurable result.
func CheckAudioDeliveryTargets(target AudioDeliveryTargets, state string, raw json.RawMessage) AudioDeliveryTargetCheck {
	out := AudioDeliveryTargetCheck{Overall: "not-configured", IntegratedLUFS: AudioDeliveryTargetResult{Status: "not-configured", Target: target.IntegratedLUFS, Tolerance: target.ToleranceLU}, TruePeakDBTP: AudioDeliveryTargetResult{Status: "not-configured", Target: target.MaxTruePeakDBTP}}
	var report struct {
		Loudness struct {
			IntegratedLUFS   *float64 `json:"integratedLufs"`
			TruePeakDBTP     *float64 `json:"truePeakDbtp"`
			IntegratedStatus string   `json:"integratedStatus"`
			PeakStatus       string   `json:"peakStatus"`
		} `json:"loudness"`
	}
	valid := json.Unmarshal(raw, &report) == nil
	rational := func(v float64) *big.Rat {
		r, _ := new(big.Rat).SetString(strconv.FormatFloat(v, 'g', -1, 64))
		return r
	}
	check := func(result *AudioDeliveryTargetResult, value *float64, measured bool) {
		if result.Target == nil {
			return
		}
		result.Status = "pending"
		if state != "succeeded" {
			if state != "queued" && state != "running" {
				result.Status = "indeterminate"
			}
			return
		}
		result.Status = "indeterminate"
		if !valid || !measured || value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
			return
		}
		result.Measured = value
		actual, want := rational(*value), rational(*result.Target)
		if actual == nil || want == nil {
			return
		}
		pass := actual.Cmp(want) <= 0
		if result.Tolerance != nil {
			difference := new(big.Rat).Abs(new(big.Rat).Sub(actual, want))
			tolerance := rational(*result.Tolerance)
			if tolerance == nil {
				return
			}
			pass = difference.Cmp(tolerance) <= 0
		}
		if pass {
			result.Status = "pass"
		} else {
			result.Status = "fail"
		}
	}
	check(&out.IntegratedLUFS, report.Loudness.IntegratedLUFS, report.Loudness.IntegratedStatus == "measured")
	check(&out.TruePeakDBTP, report.Loudness.TruePeakDBTP, report.Loudness.PeakStatus == "measured")
	states := []string{out.IntegratedLUFS.Status, out.TruePeakDBTP.Status}
	for _, priority := range []string{"fail", "indeterminate", "pending", "pass"} {
		for _, s := range states {
			if s == priority {
				out.Overall = priority
				return out
			}
		}
	}
	return out
}
