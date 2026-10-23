package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

// Real HTTP admission and PostgreSQL reference resolution; no ExecuteStep,
// Temporal worker or provider request is started by these tests.
func TestPostgresCreationSkillAdmissionPreflightsActualReferenceScope(t *testing.T) {
	for _, name := range []string{"global object", "this target identity", "other target object", "fixed historical first frame"} {
		t.Run(name, func(t *testing.T) {
			f := newRefRuntimeFixture(t, "fixed")
			ctx := context.Background()
			oldTarget := f.target
			f.target = uuid.NewString()
			f.command(t, "entity.create", domain.Row{"id": f.target, "type": "text", "title": "真实剧本", "content": "师傅：“我一直在等你回来拿鞋。”"}, nil)
			var raw []byte
			var spec domain.ReferenceSpec
			if err := f.s.Pool.QueryRow(ctx, `SELECT spec FROM reference_bindings WHERE id=$1`, f.binding).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &spec); err != nil {
				t.Fatal(err)
			}
			spec.Role, spec.TargetEntityID = "object", ""
			switch name {
			case "this target identity":
				spec.Role, spec.TargetEntityID = "identity", f.target
			case "other target object":
				spec.TargetEntityID = oldTarget
			case "fixed historical first frame":
				spec.Role, spec.TargetEntityID = "firstFrame", f.target
			}
			// The unrelated-target case must explicitly include that original
			// target in the command scope before testing the new script's scope.
			_, err := f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "reference.update", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.source, f.target, oldTarget}}, ExpectedRevisions: map[string]int64{f.binding: 1, f.source: spec.SourceRevision}, Payload: marshal(domain.Row{"id": f.binding, "spec": spec})})
			if err != nil {
				t.Fatal("reference fixture update failed", err)
			}
			var bindingBefore string
			if err := f.s.Pool.QueryRow(ctx, `SELECT row_to_json(b)::text FROM reference_bindings b WHERE id=$1`, f.binding).Scan(&bindingBefore); err != nil {
				t.Fatal(err)
			}
			id := uuid.NewString()
			request := CreateRunRequest{ID: id, SessionID: id, ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.target, Goal: CreationSkillGoalMarker + "\n只打磨当前对白，严格输出JSON候选。", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 8192, MaxDurationSeconds: 900}}
			response := f.send(request)
			blocked := name == "global object" || name == "this target identity"
			if blocked {
				if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "CREATION_SKILL_REFERENCE_UNSUPPORTED") || !strings.Contains(response.Body.String(), "已有素材已保留") {
					t.Fatalf("non-text inputs were not clearly refused before admission: %d %s", response.Code, response.Body.String())
				}
				assertNoCreationSkillAdmission(t, f, id)
			} else {
				if response.Code != http.StatusAccepted {
					t.Fatalf("unrelated reference or original first-frame exception was incorrectly refused: %d %s", response.Code, response.Body.String())
				}
				run, err := f.a.Repo.Get(ctx, id)
				if err != nil || !IsCreationSkillRun(run) {
					t.Fatal("accepted actual UI shape did not retain the strict protocol", err)
				}
				if name == "other target object" && len(run.Brief.References) != 0 {
					t.Fatal("another target's image entered the selected script scope")
				}
				if err := f.a.Repo.checkBrief(ctx, run); err != nil {
					t.Fatal("accepted inputs cannot pass the original worker check", err)
				}
			}
			var bindingAfter string
			if err := f.s.Pool.QueryRow(ctx, `SELECT row_to_json(b)::text FROM reference_bindings b WHERE id=$1`, f.binding).Scan(&bindingAfter); err != nil || bindingAfter != bindingBefore {
				t.Fatal("preflight changed the user's reference binding", err)
			}
			if f.calls.Load() != 0 {
				t.Fatal("admission called the provider")
			}
		})
	}
}

func TestPostgresCreationSkillAdmissionRejectsMissingRequiredMaterialBeforeCreatingRun(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	// The test resolver models the already-resolved required-fact diagnostic.
	// Actual non-text reference selection is covered by the HTTP test above.
	read := f.a.Repo.LoadBrief
	f.a.Repo.LoadBrief = func(ctx context.Context, scope Scope) (domain.BriefInputSnapshot, error) {
		brief, err := read(ctx, scope)
		brief.Ready = false
		brief.Diagnostics = append(brief.Diagnostics, domain.BriefDiagnostic{Code: "required_fact_missing", Severity: "blocking", Message: "缺少必需来源"})
		return brief, err
	}
	id := uuid.NewString()
	request := CreateRunRequest{ID: id, SessionID: id, ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.target, Goal: CreationSkillGoalMarker + "\n只打磨当前对白。", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 8192, MaxDurationSeconds: 900}}
	response := f.send(request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "CREATION_SKILL_MATERIAL_REQUIRED") {
		t.Fatalf("required material was accepted or lost its controlled reason: %d %s", response.Code, response.Body.String())
	}
	assertNoCreationSkillAdmission(t, f, id)
}

func assertNoCreationSkillAdmission(t *testing.T, f *refRuntimeFixture, id string) {
	t.Helper()
	ctx := context.Background()
	for _, table := range []string{"runtime_runs", "runtime_outbox", "runtime_attempts", "runtime_budget"} {
		column := "run_id"
		if table == "runtime_runs" {
			column = "id"
		}
		var count int
		if err := f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE "+column+"=$1", id).Scan(&count); err != nil || count != 0 {
			t.Fatal("refused creation skill left a Run/outbox/attempt/budget", table, count, err)
		}
	}
	var holds int
	if err := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_holds WHERE operation_id=$1`, id+"-step-0001").Scan(&holds); err != nil || holds != 0 || f.calls.Load() != 0 {
		t.Fatal("refused creation skill caused billing or provider dispatch", holds, err)
	}
}

func TestCreationSkillPreflightKeepsOriginalTextAndFirstFrameRules(t *testing.T) {
	ctx := context.Background()
	for _, role := range []string{"text", "firstFrame"} {
		t.Run(role, func(t *testing.T) {
			spec := domain.ReferenceSpec{Role: role, VersionPolicy: "fixed", Status: "confirmed", Polarity: "include", Range: domain.ReferenceRange{Kind: "whole"}}
			brief := &domain.BriefInputSnapshot{Ready: true, References: []domain.Row{{"bindingId": "original-binding", "spec": spec}}, Revisions: map[string]int64{"original-source": 3}}
			before := string(marshal(brief))
			reads := 0
			repo := &Repository{LoadBrief: func(context.Context, Scope) (domain.BriefInputSnapshot, error) { reads++; return *brief, nil }}
			run := Run{Modality: "text", Brief: brief}
			if err := repo.checkBrief(ctx, run); err != nil || reads != 1 {
				t.Fatal("preflight changed ordinary reference consumption rules", err)
			}
			if !reflect.DeepEqual(before, string(marshal(brief))) {
				t.Fatal("preflight rewrote frozen reference evidence")
			}
		})
	}
}
