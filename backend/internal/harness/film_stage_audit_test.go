package harness

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

// Opt-in, offline audit of an actual planner receipt. No API/DB/provider calls,
// no mutation of the input or project. A failing report is retained verbatim.
func TestFilmStageReadOnlyPlannerReceiptAudit(t *testing.T) {
	path := os.Getenv("ORAFO_FILM_READONLY_PLAN")
	if path == "" {
		t.Skip("explicit planner receipt required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope domain.Row
	if json.Unmarshal(raw, &envelope) != nil {
		t.Fatal("receipt JSON invalid")
	}
	plan := envelope
	if text := domain.String(domain.DecodeRow(envelope["result"]), "text"); text != "" {
		text = strings.TrimSpace(text)
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimSuffix(text, "```")
		if json.Unmarshal([]byte(strings.TrimSpace(text)), &plan) != nil {
			t.Fatal("planner result is not JSON")
		}
	}
	ids := map[string]string{}
	for _, key := range []string{"characters", "scenes"} {
		for _, card := range filmRows(plan[key]) {
			name := domain.String(card, "name")
			ids[name] = uuid.NewSHA1(uuid.NameSpaceURL, []byte("offline-audit:"+key+":"+name)).String()
		}
	}
	var remap func(any) any
	remap = func(value any) any {
		switch v := value.(type) {
		case map[string]any:
			return remap(domain.Row(v))
		case domain.Row:
			out := domain.Row{}
			for key, item := range v {
				if (key == "sceneId" || key == "actorId") && ids[item.(string)] != "" {
					out[key] = ids[item.(string)]
				} else if key == "target" {
					target := domain.DecodeRow(item)
					if target["kind"] == "actor" {
						target["id"] = ids[domain.String(target, "id")]
					}
					out[key] = target
				} else {
					out[key] = remap(item)
				}
			}
			return out
		case []any:
			out := []any{}
			for _, item := range v {
				out = append(out, remap(item))
			}
			return out
		default:
			return v
		}
	}
	subjects := map[string]filmContinuityEntity{}
	issues := []string{}
	stages := []domain.Row{}
	for _, key := range []string{"characters", "scenes"} {
		for _, card := range filmRows(plan[key]) {
			name, kind := domain.String(card, "name"), "character"
			if key == "scenes" {
				kind = "location"
			}
			design := domain.DecodeRow(remap(card["filmContinuity"]))
			if err := domain.ValidateFilmContinuity(kind, design); err != nil {
				issues = append(issues, name+": "+err.Error())
			}
			entity := filmContinuityEntity{ID: ids[name], Kind: kind, Title: name, Design: design}
			subjects[name] = entity
			material, policy, _ := filmStageMaterial(entity, nil, "image")
			length := utf8.RuneCountInString(canonicalFilmPrompt(material, policy))
			stages = append(stages, domain.Row{"name": name, "stage": policy, "characters": length, "limit": 1500})
			if length > 1500 {
				issues = append(issues, name+": image prompt >1500")
			}
		}
	}
	lineCount, duration := 0, 0
	for index, shot := range filmRows(plan["shots"]) {
		name := domain.String(shot, "title")
		design := domain.DecodeRow(remap(shot["filmContinuity"]))
		if err := domain.ValidateFilmContinuity("shot", design); err != nil {
			issues = append(issues, name+": "+err.Error())
		}
		selected := []filmContinuityEntity{}
		order := []string{}
		for _, key := range []string{"characters", "scenes"} {
			for _, rawName := range shot[key].([]any) {
				if entity, ok := subjects[rawName.(string)]; ok {
					selected = append(selected, entity)
					order = append(order, entity.ID)
				}
			}
		}
		for _, entity := range selected {
			if entity.Kind == "location" {
				if err := domain.ValidateFilmContinuityScene(design, entity.Design); err != nil {
					issues = append(issues, name+": scene: "+err.Error())
				}
			}
		}
		for _, modality := range []string{"image", "video"} {
			entity := filmContinuityEntity{ID: uuid.NewSHA1(uuid.NameSpaceURL, []byte(name)).String(), Kind: "shot", Title: name, Design: design}
			material, policy, err := filmStageMaterial(entity, selected, modality)
			if err != nil {
				issues = append(issues, name+": "+err.Error())
				continue
			}
			length := utf8.RuneCountInString(canonicalFilmPrompt(material, policy, order))
			limit := 1500
			if modality == "video" {
				limit = 7000
			}
			stages = append(stages, domain.Row{"shot": index + 1, "name": name, "stage": policy, "characters": length, "limit": limit})
			if length > limit {
				issues = append(issues, name+": "+policy+" prompt too long")
			}
		}
		if strings.TrimSpace(domain.String(shot, "line")) != "" {
			lineCount++
		}
		duration += int(domain.Number(shot, "duration"))
	}
	report := domain.Row{"source": path, "readOnly": true, "providerCalls": 0, "projectWrites": 0, "lineCount": lineCount, "durationSeconds": duration, "issues": issues, "stages": stages}
	if output := os.Getenv("ORAFO_FILM_AUDIT_REPORT"); output != "" {
		data, _ := json.MarshalIndent(report, "", "  ")
		if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, stage := range stages {
		t.Logf("%v", stage)
	}
	for _, issue := range issues {
		t.Error(issue)
	}
}
