package httpapi

import (
	"testing"

	"orafo/internal/domain"
	"orafo/internal/drama"
)

func TestProfessionalContextOpenAPIExactlyRegisteredTextTasks(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	allowed := map[string]bool{}
	for _, task := range []string{"episode.draft", "episode.revise", "script.audit", "script.recheck", "shot.plan", "shot.revise"} {
		allowed[task] = true
	}
	for _, task := range drama.ProfessionalTasks() {
		allowed[task.TaskType] = true
	}
	for _, name := range []string{"DramaMemoryPreviewRequest", "DramaKnowledgePreviewRequest", "DramaKnowledgeSourcePage", "DramaKnowledgePreview", "DramaKnowledgePreviewMetadata"} {
		t.Run(name, func(t *testing.T) {
			schema := schemas[name].(domain.Row)["properties"].(domain.Row)["taskType"].(domain.Row)
			validator := dramaProductionValidator(t, schemas, schema)
			for task := range allowed {
				if err := validator.Validate(task); err != nil {
					t.Fatal("registered text task rejected", task, err)
				}
			}
			for _, task := range []string{"professional.fake", "professional", "professional.episode_writer.extra", "drama.media.image.create", "media.video", "episode.draft ", ""} {
				if validator.Validate(task) == nil {
					t.Fatal("unregistered/media input admitted", task)
				}
			}
		})
	}
}
