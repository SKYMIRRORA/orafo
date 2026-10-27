package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/gateway"
)

func TestRunTracePGProofPrivateScopeAndCurrentReplyFence(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("PRIVATE BODY MUST NEVER APPEAR")
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}, AllowGeneration: true}, Goal: "PRIVATE GOAL MUST NEVER APPEAR", Modality: "image", Mode: "tool", State: Queued, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 32, MaxDurationSeconds: 300}}
	if err := a.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	run, err := a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	run, err = a.Repo.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	request := gateway.Request{Modality: "image", Count: 1, MaxOutputTokens: 1}
	attempt := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1, Request: request}
	owned, err := a.Repo.PrepareAttempt(ctx, run, attempt)
	if err != nil || !owned {
		t.Fatal(err)
	}
	var pngBytes bytes.Buffer
	if err = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	ref, err := a.Sink(ctx, run, attempt.OperationID+"-output-0", gateway.Artifact{Name: "original.png", MIME: "image/png", Data: pngBytes.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	attempt.Status = "succeeded"
	attempt.Result = gateway.Result{ArtifactRefs: []string{ref}}
	if err = a.Repo.Settle(ctx, attempt); err != nil {
		t.Fatal(err)
	}
	run, err = a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	trace, err := a.Repo.RunTrace(ctx, run)
	if err != nil || len(trace.Outputs) != 1 {
		t.Fatalf("actual attempt/sink registration missing: %+v %v", trace, err)
	}
	output := trace.Outputs[0]
	if output.Selected || output.Adoption != nil || len(output.Usages) != 0 {
		t.Fatal("candidate was falsely adopted or used", output)
	}
	raw, _ := json.Marshal(trace)
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "provenance") || strings.Contains(string(raw), "storage_key") {
		t.Fatal("private body leaked", string(raw))
	}
	t.Run("provenance-is-not-authority", func(t *testing.T) {
		if _, err := store.Pool.Exec(ctx, `UPDATE takes SET provenance=jsonb_build_object('runId',$2::text,'requestGoal','PRIVATE FORGED TEXT') WHERE id=$1`, output.TakeID, uuid.NewString()); err != nil {
			t.Fatal(err)
		}
		v, err := a.Repo.RunTrace(ctx, run)
		if err != nil || len(v.Outputs) != 1 || v.Outputs[0].TakeID != output.TakeID {
			t.Fatal(v, err)
		}
	})
	t.Run("foreign-operation-cannot-become-this-run-output", func(t *testing.T) {
		fake, err := a.Sink(ctx, run, "unrelated-output-0", gateway.Artifact{Name: "unrelated.png", MIME: "image/png", Data: pngBytes.Bytes(), Provenance: map[string]any{"runId": run.ID}})
		if err != nil {
			t.Fatal(err)
		}
		var before []byte
		if err = store.Pool.QueryRow(ctx, `SELECT result FROM runtime_attempts WHERE operation_id=$1`, attempt.OperationID).Scan(&before); err != nil {
			t.Fatal(err)
		}
		if _, err = store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=jsonb_set(result,'{artifactRefs}',$2::jsonb) WHERE operation_id=$1`, attempt.OperationID, marshal([]string{ref, fake})); err != nil {
			t.Fatal(err)
		}
		v, err := a.Repo.RunTrace(ctx, run)
		if err != nil || len(v.Outputs) != 1 || v.Outputs[0].TakeID != output.TakeID || len(v.Omissions) == 0 {
			t.Fatal("unrelated registration/provenance was treated as original sink", v, err)
		}
		if _, err = store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=$2 WHERE operation_id=$1`, attempt.OperationID, before); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("registration-event-tamper", func(t *testing.T) {
		var before []byte
		if err := store.Pool.QueryRow(ctx, `SELECT payload FROM domain_events WHERE seq=$1`, output.Registration.EventID).Scan(&before); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Pool.Exec(ctx, `UPDATE domain_events SET payload=jsonb_set(payload,'{commandId}',to_jsonb($2::text)) WHERE seq=$1`, output.Registration.EventID, uuid.NewString()); err != nil {
			t.Fatal(err)
		}
		v, err := a.Repo.RunTrace(ctx, run)
		if err != nil || len(v.Outputs) != 0 || len(v.Omissions) == 0 {
			t.Fatal("unproved registration exposed", v, err)
		}
		if _, err = store.Pool.Exec(ctx, `UPDATE domain_events SET payload=$2 WHERE seq=$1`, output.Registration.EventID, before); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("same-member-is-not-private-author", func(t *testing.T) {
		other := uuid.NewString()
		if _, err := store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash)VALUES($1,'other trace member','unused')`, other); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role)VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, other); err != nil {
			t.Fatal(err)
		}
		s := personalTestService(t, a, p)
		path := "/runs/" + run.ID + "/trace?" + url.Values{"projectId": {project.ID}, "branchId": {project.BranchID}}.Encode()
		get := func(path, actor string) *httptest.ResponseRecorder {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("X-Test-Actor", actor)
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)
			return w
		}
		if w := get(path, p.UserID); w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
		if w := get(path, other); w.Code != 404 || strings.Contains(w.Body.String(), output.TakeID) {
			t.Fatal("foreign author trace", w.Code, w.Body.String())
		}
		if w := get(strings.Replace(path, project.BranchID, uuid.NewString(), 1), p.UserID); w.Code != 404 {
			t.Fatal("cross branch", w.Code, w.Body.String())
		}
	})
	t.Run("take-watermark-changed-after-read", func(t *testing.T) {
		if _, err := store.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, output.TakeID); err != nil {
			t.Fatal(err)
		}
		if err := traceCurrent(ctx, store.Pool, run, trace); err == nil {
			t.Fatal("tail returned old Take revision")
		}
		if _, err := store.Pool.Exec(ctx, `UPDATE takes SET revision=revision-1 WHERE id=$1`, output.TakeID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("run-header-changed-after-read", func(t *testing.T) {
		if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET revision=revision+1 WHERE id=$1`, run.ID); err != nil {
			t.Fatal(err)
		}
		if err := traceCurrent(ctx, store.Pool, run, trace); err == nil {
			t.Fatal("tail returned an old Run header with newer output facts")
		}
		if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET revision=revision-1 WHERE id=$1`, run.ID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("clip-set-changed-after-read", func(t *testing.T) {
		// This negative-only DB interleave tests the production tail comparator.
		// Actual command-created usage is covered by the independent HTTP fixture.
		var track string
		if err := store.Pool.QueryRow(ctx, `SELECT id::text FROM tracks WHERE project_id=$1 AND branch_id=$2 AND kind='video' LIMIT 1`, project.ID, project.BranchID).Scan(&track); err != nil {
			t.Fatal(err)
		}
		id := uuid.NewString()
		if _, err := store.Pool.Exec(ctx, `INSERT INTO clips(id,workspace_id,project_id,branch_id,timeline_id,entity_id,take_id,kind,track_id,start_tick,duration_tick)VALUES($1,$2,$3,$4,$5,$6,$7,'media',$8,0,1000)`, id, p.WorkspaceID, project.ID, project.BranchID, project.TimelineID, target, output.TakeID, track); err != nil {
			t.Fatal(err)
		}
		if err := traceCurrent(ctx, store.Pool, run, trace); err == nil {
			t.Fatal("tail omitted a new actual clip")
		}
		if _, err := store.Pool.Exec(ctx, `DELETE FROM clips WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("archive-and-revocation-after-read", func(t *testing.T) {
		if _, err := store.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, project.ID); err != nil {
			t.Fatal(err)
		}
		if err := traceCurrent(ctx, store.Pool, run, trace); err == nil {
			t.Fatal("archive passed reply fence")
		}
		v, err := a.Repo.RunTrace(ctx, run)
		if err != nil || v.Source.Available || len(v.Outputs) != 0 || len(v.Source.Targets) != 0 || v.NodeConversation != nil || v.Production != nil {
			t.Fatal("archived source navigation retained", v, err)
		}
		if _, err = store.Pool.Exec(ctx, `UPDATE projects SET status='active' WHERE id=$1`, project.ID); err != nil {
			t.Fatal(err)
		}
		if _, err = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
			t.Fatal(err)
		}
		if err := traceCurrent(ctx, store.Pool, run, trace); err == nil {
			t.Fatal("revocation passed reply fence")
		}
		if _, err = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("one-connection-no-nested-pool", func(t *testing.T) {
		cfg := store.Pool.Config().Copy()
		cfg.MaxConns = 1
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		deadline, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		v, err := NewRepository(pool).RunTrace(deadline, run)
		if err != nil || len(v.Outputs) != 1 {
			t.Fatal(v, err)
		}
	})
}

func TestRunTracePGOriginalNodeAndProductionPointers(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("original private node")
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, target)
	w := personalHTTP(t, s, "POST", "/canvas-agent/runs", nodeTestCanvas(c, uuid.NewString(), "do not copy this instruction", "0"), "")
	var run Run
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &run) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	trace, err := a.Repo.RunTrace(ctx, run)
	if err != nil || trace.NodeConversation == nil || trace.NodeConversation.ThreadID != c.ID || trace.NodeConversation.TurnID != run.NodeConversation.TurnID {
		t.Fatal(trace, err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE node_conversations SET archived=true WHERE id=$1`, c.ID); err != nil {
		t.Fatal(err)
	}
	if err = traceCurrent(ctx, store.Pool, run, trace); err == nil {
		t.Fatal("node archive passed reply fence")
	}
	v, err := a.Repo.RunTrace(ctx, run)
	if err != nil || v.NodeConversation != nil {
		t.Fatal("archived node pointer", v, err)
	}
	plan, err := a.Repo.CreateProduction(ctx, uuid.NewString(), Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}}, productionSpec(target))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := a.Repo.Get(ctx, plan.RunID)
	if err != nil {
		t.Fatal(err)
	}
	v, err = a.Repo.RunTrace(ctx, parent)
	if err != nil || v.Production == nil || v.Production.PlanID != plan.ID || v.Production.RunID != plan.RunID || v.Production.TaskID != "" {
		t.Fatal("parent proof", v, err)
	}
	child, err := a.Repo.Get(ctx, plan.Tasks[0].RunID)
	if err != nil {
		t.Fatal(err)
	}
	v, err = a.Repo.RunTrace(ctx, child)
	if err != nil || v.Production == nil || v.Production.TaskID != plan.Tasks[0].ID || v.Production.Generation != plan.Tasks[0].Generation {
		t.Fatal("original task/generation proof", v, err)
	}
	if _, err = store.Pool.Exec(ctx, `DELETE FROM production_task_runs WHERE run_id=$1`, child.ID); err != nil {
		t.Fatal(err)
	}
	if err = traceCurrent(ctx, store.Pool, child, v); err == nil {
		t.Fatal("removed original generation passed reply fence")
	}
}
