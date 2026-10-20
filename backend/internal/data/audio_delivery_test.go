package data

import (
	"encoding/json"
	"math"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestAudioDeliveryTargetChecksUseMeasurementsWithoutDisplayRounding(t *testing.T) {
	target := AudioDeliveryTargets{IntegratedLUFS: audioTarget(-16), ToleranceLU: audioTarget(.1), MaxTruePeakDBTP: audioTarget(-1)}
	for _, test := range []struct{ name, state, raw, want string }{
		{"exact-decimal-boundary", "succeeded", `{"loudness":{"integratedLufs":-16.1,"truePeakDbtp":-1,"integratedStatus":"measured","peakStatus":"measured"}}`, "pass"},
		{"beyond-raw-boundary", "succeeded", `{"loudness":{"integratedLufs":-16.1000001,"truePeakDbtp":-1,"integratedStatus":"measured","peakStatus":"measured"}}`, "fail"},
		{"true-peak-over", "succeeded", `{"loudness":{"integratedLufs":-16,"truePeakDbtp":-0.9999999,"integratedStatus":"measured","peakStatus":"measured"}}`, "fail"},
		{"silence-is-not-pass", "succeeded", `{"loudness":{"integratedLufs":null,"truePeakDbtp":null,"integratedStatus":"silence","peakStatus":"silence"}}`, "indeterminate"},
		{"numbers-without-measured-status", "succeeded", `{"loudness":{"integratedLufs":-16,"truePeakDbtp":-2}}`, "indeterminate"},
		{"missing-report", "succeeded", `{}`, "indeterminate"},
		{"queued-with-report-is-not-done", "queued", `{"loudness":{"integratedLufs":-16,"truePeakDbtp":-2,"integratedStatus":"measured","peakStatus":"measured"}}`, "pending"},
		{"failed-is-no-measurement", "failed", `{}`, "indeterminate"},
		{"cancelled-is-no-measurement", "cancelled", `{}`, "indeterminate"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := CheckAudioDeliveryTargets(target, test.state, json.RawMessage(test.raw))
			if got.Overall != test.want {
				t.Fatalf("%+v want %s", got, test.want)
			}
		})
	}
	if got := CheckAudioDeliveryTargets(AudioDeliveryTargets{}, "succeeded", json.RawMessage(`{}`)); got.Overall != "not-configured" {
		t.Fatal(got)
	}
}

func audioTarget(v float64) *float64 { return &v }

func TestAudioDeliveryCanonicalUUIDAndNormalizedLockKey(t *testing.T) {
	id := "abcde123-1234-4567-89ab-abcdef012345"
	key, e := audioDeliveryLockKey(id)
	if e != nil {
		t.Fatal(e)
	}
	if !ValidAudioDeliveryID(id) {
		t.Fatal("canonical UUID rejected")
	}
	for _, alias := range []string{strings.ToUpper(id), strings.ReplaceAll(id, "-", ""), "urn:uuid:" + id, "{" + id + "}"} {
		if !domain.ValidID(alias) {
			t.Fatal("fixture is not a real UUID alias")
		}
		if ValidAudioDeliveryID(alias) {
			t.Fatal("UUID alias accepted", alias)
		}
		other, err := audioDeliveryLockKey(alias)
		if err != nil || other != key {
			t.Fatal("lock key not normalized", err)
		}
	}
}
func TestAudioDeliveryTargetValidationAndCanonicalRequest(t *testing.T) {
	for _, v := range []AudioDeliveryTargets{{}, {IntegratedLUFS: audioTarget(-70), ToleranceLU: audioTarget(0), MaxTruePeakDBTP: audioTarget(-20)}, {IntegratedLUFS: audioTarget(0), ToleranceLU: audioTarget(10), MaxTruePeakDBTP: audioTarget(0)}} {
		if e := ValidateAudioDeliveryTargets(v); e != nil {
			t.Fatal(e)
		}
	}
	for _, v := range []AudioDeliveryTargets{{IntegratedLUFS: audioTarget(-16)}, {ToleranceLU: audioTarget(1)}, {IntegratedLUFS: audioTarget(-70.001), ToleranceLU: audioTarget(1)}, {IntegratedLUFS: audioTarget(0.001), ToleranceLU: audioTarget(1)}, {IntegratedLUFS: audioTarget(-16), ToleranceLU: audioTarget(-0.01)}, {IntegratedLUFS: audioTarget(-16), ToleranceLU: audioTarget(10.01)}, {MaxTruePeakDBTP: audioTarget(-20.001)}, {MaxTruePeakDBTP: audioTarget(.001)}, {MaxTruePeakDBTP: audioTarget(math.Inf(-1))}, {IntegratedLUFS: audioTarget(math.NaN()), ToleranceLU: audioTarget(1)}} {
		if ValidateAudioDeliveryTargets(v) == nil {
			t.Fatalf("invalid target accepted %+v", v)
		}
	}
	a := AudioDeliveryRequest{ID: domain.ID(), ActorID: domain.ID(), WorkspaceID: domain.ID(), BranchID: domain.ID(), ExpectedPlanDigest: Hash("plan"), ExpectedProfileDigest: Hash("profile"), ProjectRevision: 1, BranchHeadRevision: 1, TimelineRevision: 1, Targets: AudioDeliveryTargets{MaxTruePeakDBTP: audioTarget(math.Copysign(0, -1))}}
	b := a
	b.Targets.MaxTruePeakDBTP = audioTarget(0)
	if audioDeliveryRequestHash(a) != audioDeliveryRequestHash(b) {
		t.Fatal("JSONB negative zero changed identity")
	}
	if !math.Signbit(*a.Targets.MaxTruePeakDBTP) {
		t.Fatal("hash mutated caller")
	}
	p := Principal{UserID: a.ActorID, WorkspaceID: a.WorkspaceID}
	if e := ValidateAudioDeliveryRequest(p, a); e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"id", "actor", "workspace", "plan", "profile", "projectRevision", "branchRevision", "timelineRevision"} {
		c := a
		switch field {
		case "id":
			c.ID = ""
		case "actor":
			c.ActorID = domain.ID()
		case "workspace":
			c.WorkspaceID = domain.ID()
		case "plan":
			c.ExpectedPlanDigest = "bad"
		case "profile":
			c.ExpectedProfileDigest = "bad"
		case "projectRevision":
			c.ProjectRevision = 0
		case "branchRevision":
			c.BranchHeadRevision = 9007199254740992
		case "timelineRevision":
			c.TimelineRevision = -1
		}
		if ValidateAudioDeliveryRequest(p, c) == nil {
			t.Fatal("bad identity accepted", field)
		}
	}
}
