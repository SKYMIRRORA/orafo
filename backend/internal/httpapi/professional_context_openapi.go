package httpapi

import (
	"sort"

	"orafo/internal/domain"
	"orafo/internal/drama"
)

// Context selection is limited to the six original text adapters and the
// concrete registered professional text tasks. Media operations are separate
// bindings and cannot acquire these inputs through a persona name or prefix.
func dramaContextTaskSchema() domain.Row {
	tasks := []string{"episode.draft", "episode.revise", "script.audit", "script.recheck", "shot.plan", "shot.revise"}
	for _, task := range drama.ProfessionalTasks() {
		tasks = append(tasks, task.TaskType)
	}
	sort.Strings(tasks)
	return rwfEnum(tasks...)
}
