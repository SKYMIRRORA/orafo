package domain

import "testing"

func TestChangeSetClosedRequestAndDigest(t *testing.T) {
	r := ChangeSetRequestV1{SchemaVersion: 1, Kind: ChangeSetUsageReplaceV1, BranchID: ID(), UsageID: ID(), NewTakeID: ID(), Evidence: "只替换这一处，保留独立音轨"}
	if e := r.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*ChangeSetRequestV1){func(v *ChangeSetRequestV1) { v.Kind = "arbitrary-path" }, func(v *ChangeSetRequestV1) { v.Evidence = " " }, func(v *ChangeSetRequestV1) { v.UsageID = "third shot" }} {
		copy := r
		mutate(&copy)
		if copy.Validate() == nil {
			t.Fatal("invalid request accepted")
		}
	}
	p := ChangeSetPlanV1{SchemaVersion: 1, Kind: "change-set-proposal", Request: r}
	p.Digest = ChangeSetDigest(p)
	if !p.ValidDigest() {
		t.Fatal("complete proposal did not bind")
	}
	p.Request.Evidence = "换了范围"
	if p.ValidDigest() {
		t.Fatal("changed proposal kept old digest")
	}
}
