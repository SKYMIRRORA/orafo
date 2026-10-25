package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestSkillManualHTTPCreateStopsAndRecoversOriginalOperation(t *testing.T) {
	for _, lost := range []bool{false, true} {
		name := "normal"
		if lost {
			name = "lost-ack"
		}
		t.Run(name, func(t *testing.T) {
			api, s := testAPI(t)
			ctx := context.Background()
			ss, err := s.Setup(ctx, "skill-manual-test", "skill-manual-test-password")
			if err != nil {
				t.Fatal(err)
			}
			op := domain.ID()
			prompt := "# Frozen manual Skill\n\n## Stop\nCreate the project and wait for explicit work.\n\n创作需求：" + strings.Repeat("🎬", 599) + "界"
			request := domain.Row{"name": "Manual Skill", "kind": "narrative", "description": prompt, "actorId": ss.Principal.UserID, "workspaceId": ss.Principal.WorkspaceID}
			body, _ := json.Marshal(request)
			if lost {
				r := httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(body))
				r.AddCookie(&http.Cookie{Name: "orafo_session", Value: ss.Token})
				r.Header.Set("X-CSRF-Token", ss.CSRFToken)
				r.Header.Set("Idempotency-Key", op)
				w := &lostCreationResponse{header: http.Header{}}
				api.ServeHTTP(w, r)
				if w.status != 201 {
					t.Fatal("creation did not commit before lost ACK", w.status)
				}
			} else {
				asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", op, body), 201)
			}
			original := asRow(t, creationRequest(api, ss, "GET", "/api/v1/project-creation-requests/"+op, "", nil), 200)
			projectID := domain.String(original, "projectId")
			project := domain.DecodeRow(original["project"])
			if projectID == "" || domain.String(project, "description") != prompt || domain.String(original, "operationId") != op || domain.String(original, "actorId") != ss.Principal.UserID || domain.String(original, "workspaceId") != ss.Principal.WorkspaceID {
				t.Fatal("original operation lost its exact input/scope", original)
			}
			for i := 0; i < 2; i++ {
				got := asRow(t, creationRequest(api, ss, "GET", "/api/v1/project-creation-requests/"+op, "", nil), 200)
				if !reflect.DeepEqual(got, original) {
					t.Fatal("refresh changed the original receipt", got, original)
				}
			}
			if got := asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", op, body), 201); !reflect.DeepEqual(got, project) {
				t.Fatal("original key replay changed project", got, project)
			}
			snapshot := asRow(t, creationRequest(api, ss, "GET", "/api/v1/projects/"+projectID, "", nil), 200)
			if domain.String(domain.DecodeRow(snapshot["project"]), "description") != prompt {
				t.Fatal("snapshot truncated manual input", snapshot)
			}
			request["description"] = prompt + " altered"
			changed, _ := json.Marshal(request)
			asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", op, changed), 409)
			var projects, commands, runs, attempts, holds, usage, takes, assets, adoptions int
			err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM projects),(SELECT count(*) FROM commands),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM billing_holds),(SELECT count(*) FROM provider_usage),(SELECT count(*) FROM takes),(SELECT count(*) FROM assets),(SELECT count(*) FROM commands WHERE type='take.select')`).Scan(&projects, &commands, &runs, &attempts, &holds, &usage, &takes, &assets, &adoptions)
			if err != nil || projects != 1 || commands != 1 || runs != 0 || attempts != 0 || holds != 0 || usage != 0 || takes != 0 || assets != 0 || adoptions != 0 {
				t.Fatal("manual creation dispatched or adopted work", projects, commands, runs, attempts, holds, usage, takes, assets, adoptions, err)
			}
			if !lost && os.Getenv("ORAFO_SKILL_MANUAL_SNAPSHOT_OUT") != "" {
				raw, _ := json.MarshalIndent(snapshot, "", "  ")
				if err = os.WriteFile(os.Getenv("ORAFO_SKILL_MANUAL_SNAPSHOT_OUT"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
