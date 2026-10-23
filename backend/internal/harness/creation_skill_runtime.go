package harness

import (
	"encoding/json"
	"github.com/google/uuid"
	"reflect"
	"strings"
	"unicode/utf8"
)

const CreationSkillTaskQueue = "orafo-creation-skills-v1"
const CreationSkillGoalMarker = "[[creation-skill:v1]]"

// This marker selects an execution queue, never authority. Authentication,
// project access, provider admission and adoption still use their original gates.
func ValidateCreationSkillRun(run Run) error {
	invalid := func() error {
		return &RuntimeError{Code: "CREATION_SKILL_PROTOCOL_INVALID", Message: "创作技能运行范围或协议不符，没有进入专用文字执行队列。"}
	}
	first, body, found := strings.Cut(run.Goal, "\n")
	if !found || first != CreationSkillGoalMarker || strings.TrimSpace(body) == "" || len(run.Goal) > 32000 || !utf8.ValidString(run.Goal) || strings.ContainsRune(run.Goal, '\x00') {
		return invalid()
	}
	if run.Modality != "text" || run.Mode != "delegate" || run.Budget != (Budget{MaxSteps: 1, MaxOutputTokens: 8192, MaxDurationSeconds: 900}) || run.Step < 0 || run.Step > 1 {
		return invalid()
	}
	if run.SessionID != run.ID || !run.Scope.AllowGeneration || len(run.Scope.ObjectIDs) != 1 {
		return invalid()
	}
	for _, id := range []string{run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID, run.Scope.ObjectIDs[0]} {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || parsed.String() != strings.ToLower(id) {
			return invalid()
		}
	}
	if run.TargetSnapshot == nil || run.TargetSnapshot.SchemaVersion != 1 || run.TargetSnapshot.EntityID != run.Scope.ObjectIDs[0] || run.TargetSnapshot.Revision < 1 {
		return invalid()
	}
	seen := map[string]bool{}
	// Older persisted v1 Runs used the ordinary read-tool defaults. Keep their
	// metadata/control readable; new HTTP admissions store no tools, and the
	// activity boundary suppresses tool schemas for all creation-protocol Runs.
	for _, name := range run.Scope.AllowedTools {
		if seen[name] || (name != "memory.search" && name != "skill.load") {
			return invalid()
		}
		seen[name] = true
	}
	if !reflect.DeepEqual(run.Prompt, PromptDefinition{}) {
		return invalid()
	}
	// Fail closed for every specialized binding and future nonempty extension.
	// Brief and TargetSnapshot are generic server-frozen inputs, not new powers.
	allowed := map[string]bool{
		"id": true, "sessionId": true, "scope": true, "goal": true,
		"modality": true, "mode": true, "state": true, "revision": true,
		"planRevision": true, "budget": true, "control": true, "reason": true,
		"step": true, "result": true, "createdAt": true, "updatedAt": true,
		"prompt": true, "brief": true, "targetSnapshot": true,
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return invalid()
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return invalid()
	}
	for field := range fields {
		if !allowed[field] {
			return invalid()
		}
	}
	return nil
}

// IsCreationSkillRun means the full bounded protocol passed, not a substring hit.
func IsCreationSkillRun(run Run) bool { return ValidateCreationSkillRun(run) == nil }

// QueueForRun preserves existing ordinary and sandbox queues for every other Run.
// Namespace selection remains with the existing Temporal client configuration.
func QueueForRun(run Run) string {
	if run.SandboxInspection != nil {
		return SandboxTaskQueue
	}
	if IsCreationSkillRun(run) {
		return CreationSkillTaskQueue
	}
	return "orafo-creative"
}

func claimsCreationSkillProtocol(goal string) bool {
	return strings.HasPrefix(goal, "[[creation-skill:")
}
