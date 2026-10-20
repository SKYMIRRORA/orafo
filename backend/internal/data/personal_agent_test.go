package data

import (
	"strings"
	"testing"

	"orafo/internal/domain"
)

func personalAgentFixtureState() PersonalAgentState {
	out := DefaultPersonalAgent()
	out.Memories = []PersonalAgentMemory{{ID: domain.ID(), Text: "偏好简练中文", CreatedAt: "2026-10-18T08:00:00.000Z"}}
	out.Tasks = []PersonalAgentTask{{ID: domain.ID(), Instruction: "整理创作需求", State: "needs_attention", RunIDs: []string{domain.ID()}, Receipts: []string{"已读取项目"}, Reply: "等待选择项目", CreatedAt: "2026-10-18T08:00:00.000Z", UpdatedAt: "2026-10-18T08:01:00.000Z"}}
	return out
}

func TestPersonalAgentValidation(t *testing.T) {
	if e := ValidatePersonalAgent(DefaultPersonalAgent()); e != nil {
		t.Fatal("valid empty state rejected", e)
	}
	if e := ValidatePersonalAgent(personalAgentFixtureState()); e != nil {
		t.Fatal("valid full state rejected", e)
	}
	for _, tc := range []struct {
		name string
		edit func(*PersonalAgentState)
	}{
		{"negative revision", func(s *PersonalAgentState) { s.Revision = -1 }},
		{"unsafe revision", func(s *PersonalAgentState) { s.Revision = 9007199254740991 }},
		{"empty name", func(s *PersonalAgentState) { s.Profile.Name = " " }},
		{"name length", func(s *PersonalAgentState) { s.Profile.Name = strings.Repeat("人", 41) }},
		{"instructions length", func(s *PersonalAgentState) { s.Profile.Instructions = strings.Repeat("人", 2001) }},
		{"invalid UTF8", func(s *PersonalAgentState) { s.Profile.Name = string([]byte{255}) }},
		{"NUL text", func(s *PersonalAgentState) { s.Profile.Name = "a\x00b" }},
		{"null memories", func(s *PersonalAgentState) { s.Memories = nil }},
		{"null tasks", func(s *PersonalAgentState) { s.Tasks = nil }},
		{"memory ID", func(s *PersonalAgentState) { s.Memories[0].ID = "not-a-uuid" }},
		{"duplicate memory", func(s *PersonalAgentState) { s.Memories = append(s.Memories, s.Memories[0]) }},
		{"memory text", func(s *PersonalAgentState) { s.Memories[0].Text = strings.Repeat("人", 501) }},
		{"memory timestamp", func(s *PersonalAgentState) { s.Memories[0].CreatedAt = "2026-10-18" }},
		{"memory count", func(s *PersonalAgentState) { s.Memories = make([]PersonalAgentMemory, 33) }},
		{"task count", func(s *PersonalAgentState) { s.Tasks = make([]PersonalAgentTask, 25) }},
		{"task state", func(s *PersonalAgentState) { s.Tasks[0].State = "success" }},
		{"duplicate task", func(s *PersonalAgentState) { s.Tasks = append(s.Tasks, s.Tasks[0]) }},
		{"task instruction", func(s *PersonalAgentState) { s.Tasks[0].Instruction = strings.Repeat("人", 4001) }},
		{"task reply", func(s *PersonalAgentState) { s.Tasks[0].Reply = strings.Repeat("人", 4001) }},
		{"task project", func(s *PersonalAgentState) { s.Tasks[0].ProjectID = "not-a-uuid" }},
		{"task chronology", func(s *PersonalAgentState) { s.Tasks[0].UpdatedAt = "2026-10-18T07:00:00Z" }},
		{"null run IDs", func(s *PersonalAgentState) { s.Tasks[0].RunIDs = nil }},
		{"duplicate run", func(s *PersonalAgentState) { s.Tasks[0].RunIDs = append(s.Tasks[0].RunIDs, s.Tasks[0].RunIDs[0]) }},
		{"run count", func(s *PersonalAgentState) { s.Tasks[0].RunIDs = make([]string, 13) }},
		{"run ID", func(s *PersonalAgentState) { s.Tasks[0].RunIDs[0] = "not-a-uuid" }},
		{"null receipts", func(s *PersonalAgentState) { s.Tasks[0].Receipts = nil }},
		{"receipt count", func(s *PersonalAgentState) { s.Tasks[0].Receipts = make([]string, 13) }},
		{"receipt text", func(s *PersonalAgentState) { s.Tasks[0].Receipts[0] = strings.Repeat("人", 501) }},
		{"total bytes", func(s *PersonalAgentState) {
			s.Tasks = []PersonalAgentTask{}
			for i := 0; i < 12; i++ {
				task := personalAgentFixtureState().Tasks[0]
				task.Instruction = strings.Repeat("人", 4000)
				s.Tasks = append(s.Tasks, task)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := personalAgentFixtureState()
			tc.edit(&state)
			if code := errorCode(ValidatePersonalAgent(state)); code != "invalid_argument" {
				t.Fatalf("got %q", code)
			}
		})
	}
	maxUnicode := DefaultPersonalAgent()
	maxUnicode.Profile.Name = strings.Repeat("人", 40)
	maxUnicode.Profile.Instructions = strings.Repeat("人", 2000)
	if e := ValidatePersonalAgent(maxUnicode); e != nil {
		t.Fatal("limits should count Unicode code points", e)
	}
}
