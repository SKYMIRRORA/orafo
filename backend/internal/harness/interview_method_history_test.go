package harness

import "testing"

func TestInterviewMethodHistoryKeepsSuggestionResultSeparateFromParent(t *testing.T) {
	base := InterviewHistoryItemV1{ParentState: Running, ModelState: Succeeded, IsOriginalActor: true, InstallEnabled: true}
	for _, state := range []State{Succeeded, Failed, Cancelled} {
		v := base
		v.ModelState = state
		if got := interviewHistoryAvailability(v, "editor", true); got != "available" {
			t.Fatal("model child ended original author work", state, got)
		}
	}
	for _, item := range []struct {
		change func(*InterviewHistoryItemV1)
		role   string
		within bool
		want   string
	}{{func(v *InterviewHistoryItemV1) { v.HasPackage = true }, "editor", true, "complete"}, {func(v *InterviewHistoryItemV1) { v.Control = "cancel" }, "editor", true, "ending"}, {func(v *InterviewHistoryItemV1) { v.ParentState = Cancelled }, "editor", true, "ended"}, {func(v *InterviewHistoryItemV1) { v.IsOriginalActor = false }, "editor", true, "read-only"}, {func(v *InterviewHistoryItemV1) {}, "viewer", true, "read-only"}, {func(v *InterviewHistoryItemV1) {}, "editor", false, "expired"}, {func(v *InterviewHistoryItemV1) { v.InstallEnabled = false }, "editor", true, "install-disabled"}, {func(v *InterviewHistoryItemV1) { v.Control = "pause" }, "editor", true, "paused"}} {
		v := base
		item.change(&v)
		if got := interviewHistoryAvailability(v, item.role, item.within); got != item.want {
			t.Fatal(got, item.want)
		}
	}
}
