package drama

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOptionalCreativeProposalEvidenceAccepted(t *testing.T) {
	cases := []struct {
		name     string
		taskType string
		mutate   func(map[string]any)
		wantOK   bool
	}{
		{
			name:     "episode.revise accepts optional evidence",
			taskType: "episode.revise",
			mutate: func(p map[string]any) {
				p["evidence"] = map[string]any{
					"sourceRefIds":   []any{"script-source"},
					"readReceiptIds": []any{"read-1"},
				}
			},
			wantOK: true,
		},
		{
			name:     "shot.plan accepts optional evidence",
			taskType: "shot.plan",
			mutate: func(p map[string]any) {
				p["evidence"] = map[string]any{
					"sourceRefIds":   []any{"script-source"},
					"readReceiptIds": []any{"read-2"},
				}
			},
			wantOK: true,
		},
		{
			name:     "episode.revise rejects empty evidence arrays",
			taskType: "episode.revise",
			mutate: func(p map[string]any) {
				p["evidence"] = map[string]any{
					"sourceRefIds":   []any{},
					"readReceiptIds": []any{"read-1"},
				}
			},
			wantOK: false,
		},
		{
			name:     "shot.plan rejects evidence without readReceiptIds",
			taskType: "shot.plan",
			mutate: func(p map[string]any) {
				p["evidence"] = map[string]any{
					"sourceRefIds": []any{"script-source"},
				}
			},
			wantOK: false,
		},
		{
			name:     "episode.revise still valid without evidence",
			taskType: "episode.revise",
			mutate:   func(p map[string]any) {},
			wantOK:   true,
		},
	}

	fixturesRaw, err := contractFS.ReadFile("contracts/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Name, TaskType string
		Payload        json.RawMessage
		ExpectedValid  bool
	}
	if err := json.Unmarshal(fixturesRaw, &fixtures); err != nil {
		t.Fatal(err)
	}
	base := map[string]json.RawMessage{}
	for _, f := range fixtures {
		if f.ExpectedValid && (f.TaskType == "episode.revise" || f.TaskType == "shot.plan") {
			if _, ok := base[f.TaskType]; !ok {
				base[f.TaskType] = f.Payload
			}
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rawPayload, ok := base[tc.taskType]
			if !ok {
				t.Fatalf("missing base fixture for %s", tc.taskType)
			}
			var payload map[string]any
			if err := json.Unmarshal(rawPayload, &payload); err != nil {
				t.Fatal(err)
			}
			tc.mutate(payload)
			body, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			result := RoleResult{
				SchemaVersion: 1,
				TaskType:      tc.taskType,
				InputDigest:   strings.Repeat("a", 64),
				Payload:       body,
				Unresolved:    []string{},
			}
			raw, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			err = ValidatePayload(tc.taskType, raw)
			if tc.wantOK && err != nil {
				t.Fatalf("expected valid: %v", err)
			}
			if !tc.wantOK && err == nil {
				t.Fatal("expected invalid evidence shape accepted")
			}
		})
	}
}
