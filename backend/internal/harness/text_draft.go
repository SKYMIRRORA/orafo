package harness

import "strings"

// A poster or film plan has no target card. Keeping a markdown draft would
// register a new text entity and the canvas would treat that file as the story.
// The run still keeps result.text.
func keepTextDraft(run Run) bool {
	if run.CouncilReportID != "" || run.CanvasAgent != nil || run.PersonalAgent != nil || run.NodeConversation != nil || strings.Contains(run.Goal, "[[xiaopai-assistant:v1]]") {
		return false
	}
	if run.Modality == "text" && len(run.Scope.ObjectIDs) == 0 && (strings.Contains(run.Goal, "[[poster-plan:") || strings.Contains(run.Goal, "[[film-plan:")) {
		return false
	}
	return true
}
