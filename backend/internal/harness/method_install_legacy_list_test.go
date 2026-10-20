package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"testing"
)

func TestMethodInstallPGLegacyPagingBeyondOrdinaryHundred(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	old := methodLegacyRun(t, f, s)
	expected := map[string]bool{old.ID: true}
	for n := 0; n < 125; n++ {
		run := old
		run.ID = uuid.NewString()
		run.SessionID = uuid.NewString()
		state := WaitingInput
		project := f.project.ID
		switch n {
		case 121:
			state = Succeeded
		case 122:
			project = "other-project"
		case 123:
			run.Method = &MethodRunBinding{Schema: 1}
		case 124:
			run.SkillRef = ""
		default:
			expected[run.ID] = true
		}
		if _, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,(SELECT enforced_after FROM runtime_method_boundary)-interval '2 minutes')`, run.ID, f.p.WorkspaceID, project, f.p.UserID, run.SessionID, state, marshal(run)); e != nil {
			t.Fatal(e)
		}
	}
	seen := map[string]bool{}
	cursor := ""
	for {
		response := f.http("GET", "/method-installs/legacy-runs?projectId="+f.project.ID+"&skillId="+s.ID+"&cursor="+cursor, nil)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		var page MethodLegacyPage
		if e := json.Unmarshal(response.Body.Bytes(), &page); e != nil {
			t.Fatal(e)
		}
		if len(page.Runs) > 50 {
			t.Fatal("unbounded page")
		}
		for _, run := range page.Runs {
			if !expected[run.ID] || seen[run.ID] {
				t.Fatal("scope/filter/cursor violation", run.ID)
			}
			seen[run.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		if page.NextCursor == cursor {
			t.Fatal("cursor stuck")
		}
		cursor = page.NextCursor
	}
	if len(seen) != len(expected) || len(seen) <= 100 {
		t.Fatal("legacy records truncated", len(seen), len(expected))
	}
	if f.calls.Load() != 0 {
		t.Fatal("legacy listing triggered model")
	}
}
