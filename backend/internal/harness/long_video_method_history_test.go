package harness

import (
	"orafo/internal/domain"
	"testing"
	"time"
)

func TestLongVideoHistoryAvailabilityUsesParentAndCurrentAuthority(t *testing.T) {
	base := LongVideoHistoryItemV1{AdmissionState: "accepted", ParentState: WaitingInput, ModelState: Succeeded, IsOriginalActor: true, InstallEnabled: true}
	cases := []struct {
		name, want, role string
		within           bool
		change           func(*LongVideoHistoryItemV1)
	}{
		{"successful suggestion is not parent completion", "available", "editor", true, func(v *LongVideoHistoryItemV1) {}},
		{"current readonly role", "read-only", "viewer", true, func(v *LongVideoHistoryItemV1) {}},
		{"another author", "read-only", "editor", true, func(v *LongVideoHistoryItemV1) { v.IsOriginalActor = false }},
		{"disabled install", "install-disabled", "editor", true, func(v *LongVideoHistoryItemV1) { v.InstallEnabled = false }},
		{"expired parent", "expired", "editor", false, func(v *LongVideoHistoryItemV1) {}},
		{"pause retains original", "paused", "editor", true, func(v *LongVideoHistoryItemV1) { v.Control = "pause" }},
		{"ending cannot start", "ending", "editor", true, func(v *LongVideoHistoryItemV1) { v.Control = "cancel" }},
		{"failed parent", "ended", "editor", true, func(v *LongVideoHistoryItemV1) { v.ParentState = Failed }},
		{"actual complete package", "complete", "editor", true, func(v *LongVideoHistoryItemV1) { v.HasPackage = true; v.ParentState = Succeeded }},
		{"durable original rejection", "rejected", "editor", true, func(v *LongVideoHistoryItemV1) { v.AdmissionState = "rejected" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := base
			tc.change(&v)
			if got := longVideoHistoryAvailability(v, tc.role, tc.within, "active"); got != tc.want {
				t.Fatal(got, tc.want)
			}
		})
	}
}
func TestLongVideoHistoryArchivedProjectCannotContinue(t *testing.T) {
	v := LongVideoHistoryItemV1{AdmissionState: "accepted", ParentState: WaitingInput, IsOriginalActor: true, InstallEnabled: true}
	for _, control := range []string{"", "pause"} {
		v.Control = control
		if got := longVideoHistoryAvailability(v, "owner", true, "archived"); got != "read-only" {
			t.Fatal("archived history offers new work", got)
		}
	}
	v.HasPackage = true
	if got := longVideoHistoryAvailability(v, "owner", true, "archived"); got != "complete" {
		t.Fatal("archive hid complete package", got)
	}
}

func TestLongVideoHistoryCursorBindsCurrentActorAndBranch(t *testing.T) {
	s := Scope{WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), ActorID: domain.ID()}
	c := storyHistoryCursor{Identity: storyHistoryIdentity(s), Parent: "long-video-history:" + s.ActorID, At: time.Now().UTC(), ID: domain.ID()}
	raw := storyHistoryCursorWrite(c)
	if _, e := storyHistoryCursorRead(raw, storyHistoryIdentity(s), c.Parent, 0); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Scope){func(v *Scope) { v.ActorID = domain.ID() }, func(v *Scope) { v.BranchID = domain.ID() }, func(v *Scope) { v.ProjectID = domain.ID() }} {
		other := s
		change(&other)
		if _, e := storyHistoryCursorRead(raw, storyHistoryIdentity(other), "long-video-history:"+other.ActorID, 0); e == nil {
			t.Fatal("cursor crossed current authority")
		}
	}
}
