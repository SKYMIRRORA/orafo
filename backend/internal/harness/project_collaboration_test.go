package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestProjectCollaborationInvalidScopeNeverQueriesOrAdmits(t *testing.T) {
	r := &Repository{}
	ctx := context.Background()
	valid := Scope{WorkspaceID: uuid.NewString(), ActorID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString()}
	for _, limit := range []int{-1, 51} {
		if _, err := r.ListProjectCollaborationPlans(ctx, valid, limit); err == nil {
			t.Fatal("invalid list limit reached a nil database")
		}
	}
	if _, err := r.ListProjectCollaborationPlans(ctx, Scope{}, 50); err == nil {
		t.Fatal("missing scope reached a nil database")
	}
	for _, ref := range []domain.TeamExecutionRef{{}, {PlanID: uuid.NewString(), TaskID: uuid.NewString(), Generation: 0}, {PlanID: "unknown", TaskID: uuid.NewString(), Generation: 1}} {
		if _, err := r.ResolveProjectTeamExecution(ctx, nil, data.Principal{}, valid.ProjectID, valid.BranchID, ref, ""); err == nil {
			t.Fatal("invalid original identity was accepted")
		}
	}
	if projectCollaborationSupportedProfile("arbitrary-private-profile") {
		t.Fatal("unreviewed production profile became team-bindable")
	}
}

func TestProjectCollaborationPGOriginalActorProjectionAndZeroDispatch(t *testing.T) {
	a, _, media, scope := sandboxDBFixture(t)
	ctx := context.Background()
	target := uuid.NewString()
	const canary = "PROJECT_TEAM_PRIVATE_CONTEXT_MUST_NEVER_LEAK"
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content) VALUES($1,$2,$3,$4,'note','private source title',$5)`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID, canary); err != nil {
		t.Fatal(err)
	}
	scope.ObjectIDs = []string{target}
	plain, err := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, productionSpec(target))
	if err != nil {
		t.Fatal(err)
	}
	request := collaborationTestRequest()
	request.ProjectID, request.BranchID, request.TargetObjectID = scope.ProjectID, scope.BranchID, target
	request.Python.AssetIDs = media.AssetIDs
	prepared, err := a.Repo.PrepareCollaboration(ctx, scope, request, "MiniMax-M3", "explicit-team-fixture", nil)
	if err != nil {
		t.Fatal(err)
	}
	collaboration, err := a.Repo.AdmitCollaboration(ctx, scope, CollaborationAdmission{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ExpectedQuoteDigest: prepared.Quote.Digest, ApproveMaxCredits: prepared.Quote.MaxCredits}, "MiniMax-M3", "explicit-team-fixture")
	if err != nil {
		t.Fatal(err)
	}
	dramaRequest := dramaE2EPrepare(target, "episode.draft")
	dramaConfiguration := strings.Repeat("a", 64)
	dramaPrepared, err := a.Repo.PrepareDrama(ctx, scope, dramaRequest, dramaConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	dramaReceipt, err := a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: dramaPrepared.CommandID, ExpectedInputDigest: dramaPrepared.InputDigest, ApproveTextCalls: dramaRequest.Budget.MaxSteps, ApproveOutputTokensPerCall: dramaRequest.Budget.MaxOutputTokens}, dramaConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	dramaPlan, err := a.Repo.Production(ctx, dramaReceipt.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	peer := uuid.NewString()
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'team peer','unused-fixture')`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), scope.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	owner := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
	viewer := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: peer, Role: "editor"}
	read := func(p data.Principal, project, branch string, ref domain.TeamExecutionRef, publishedActor string) (domain.TeamExecutionSummary, error) {
		t.Helper()
		tx, beginErr := a.Repo.Pool.Begin(ctx)
		if beginErr != nil {
			t.Fatal(beginErr)
		}
		defer tx.Rollback(ctx)
		return a.Repo.ResolveProjectTeamExecution(ctx, tx, p, project, branch, ref, publishedActor)
	}
	fingerprint := func() string {
		t.Helper()
		var value string
		query := `SELECT jsonb_build_object('runs',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM runtime_runs x),'tasks',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM production_tasks x),'attempts',(SELECT count(*) FROM runtime_attempts),'outbox',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.id) FROM production_outbox x),'holds',(SELECT jsonb_agg(to_jsonb(x) ORDER BY x.operation_id) FROM billing_holds x),'inputs',(SELECT count(*) FROM production_inputs))::text`
		if queryErr := a.Repo.Pool.QueryRow(ctx, query).Scan(&value); queryErr != nil {
			t.Fatal(queryErr)
		}
		return value
	}
	before := fingerprint()
	t.Run("current-author-list-is-bounded-and-white-listed", func(t *testing.T) {
		list, listErr := a.Repo.ListProjectCollaborationPlans(ctx, scope, 50)
		if listErr != nil || len(list.Plans) != 3 || list.Coverage.Truncated || list.Coverage.Returned != 3 || list.Coverage.Limit != 50 {
			t.Fatalf("list=%+v err=%v", list, listErr)
		}
		profiles := map[string]int{}
		for _, plan := range list.Plans {
			profiles[plan.Profile]++
			if plan.ActorID != scope.ActorID || len(plan.Tasks) == 0 {
				t.Fatalf("wrong author/empty tasks: %+v", plan)
			}
		}
		if profiles["production-v1"] != 1 || profiles[CollaborationProfile] != 1 || profiles["drama-agents-v1"] != 1 {
			t.Fatal("existing execution profiles not retained", profiles)
		}
		raw, _ := json.Marshal(list)
		for _, forbidden := range []string{canary, target, request.Goal, request.Python.Code, "quote", "budget", "source", "spec", "frozen", "toolReceipts", "assigneeId", "targetObjectId"} {
			if strings.Contains(string(raw), forbidden) {
				t.Fatalf("private field/text leaked: %q", forbidden)
			}
		}
		limited, listErr := a.Repo.ListProjectCollaborationPlans(ctx, scope, 1)
		if listErr != nil || len(limited.Plans) != 1 || !limited.Coverage.Truncated || limited.Coverage.Returned != 1 {
			t.Fatalf("truncation not reported: %+v %v", limited, listErr)
		}
		peerScope := scope
		peerScope.ActorID = peer
		empty, listErr := a.Repo.ListProjectCollaborationPlans(ctx, peerScope, 50)
		if listErr != nil || len(empty.Plans) != 0 {
			t.Fatalf("peer discovered private original identities: %+v %v", empty, listErr)
		}
	})
	t.Run("binding-preserves-exact-original-task-and-actor", func(t *testing.T) {
		for _, plan := range []ProductionPlan{plain, collaboration, dramaPlan} {
			for _, task := range plan.Tasks {
				ref := domain.TeamExecutionRef{PlanID: plan.ID, TaskID: task.ID, Generation: task.Generation}
				meta, readErr := read(owner, scope.ProjectID, scope.BranchID, ref, "")
				if readErr != nil || !meta.Available || meta.ActorID != owner.UserID || meta.RunID != task.RunID || meta.Role != task.Spec.RoleID || meta.Name == "" || meta.State != task.State || meta.TargetObjectID != target {
					t.Fatalf("original metadata mismatch: %+v %v", meta, readErr)
				}
				raw, _ := json.Marshal(meta)
				if strings.Contains(string(raw), target) || strings.Contains(string(raw), "targetObjectId") {
					t.Fatal("server-only task target became public metadata")
				}
				if _, readErr = read(viewer, scope.ProjectID, scope.BranchID, ref, ""); !errors.Is(readErr, pgx.ErrNoRows) {
					t.Fatalf("peer bound another actor's plan: %v", readErr)
				}
				published, readErr := read(viewer, scope.ProjectID, scope.BranchID, ref, owner.UserID)
				if readErr != nil || !published.Available || published.RunID != task.RunID || published.ActorID != owner.UserID {
					t.Fatalf("server-verified published projection not refreshed: %+v %v", published, readErr)
				}
			}
		}
	})
	t.Run("missing-and-stale-identities-do-not-probe-or-rebind", func(t *testing.T) {
		task := collaboration.Tasks[0]
		for _, ref := range []domain.TeamExecutionRef{{PlanID: uuid.NewString(), TaskID: task.ID, Generation: 1}, {PlanID: collaboration.ID, TaskID: uuid.NewString(), Generation: 1}, {PlanID: collaboration.ID, TaskID: task.ID, Generation: task.Generation + 1}} {
			if _, readErr := read(owner, scope.ProjectID, scope.BranchID, ref, ""); !errors.Is(readErr, pgx.ErrNoRows) {
				t.Fatalf("unknown original identity accepted: %+v %v", ref, readErr)
			}
			meta, readErr := read(viewer, scope.ProjectID, scope.BranchID, ref, owner.UserID)
			if readErr != nil || meta.Available || meta.RunID != "" || meta.Profile != "" || meta.State != "" {
				t.Fatalf("stale published binding leaked fresh content: %+v %v", meta, readErr)
			}
		}
		ref := domain.TeamExecutionRef{PlanID: collaboration.ID, TaskID: task.ID, Generation: task.Generation}
		if _, readErr := read(owner, uuid.NewString(), scope.BranchID, ref, ""); readErr == nil {
			t.Fatal("different project accepted")
		}
		if _, readErr := read(owner, scope.ProjectID, uuid.NewString(), ref, ""); readErr == nil {
			t.Fatal("different branch accepted")
		}
		bearer := owner
		bearer.TokenScope = "write"
		if _, readErr := read(bearer, scope.ProjectID, scope.BranchID, ref, ""); readErr == nil {
			t.Fatal("access key became a human team binding author")
		}
	})
	t.Run("published-refresh-supports-read-only-team-snapshot", func(t *testing.T) {
		tx, beginErr := a.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if beginErr != nil {
			t.Fatal(beginErr)
		}
		defer tx.Rollback(ctx)
		task := collaboration.Tasks[0]
		ref := domain.TeamExecutionRef{PlanID: collaboration.ID, TaskID: task.ID, Generation: task.Generation}
		meta, readErr := a.Repo.ResolveProjectTeamExecution(ctx, tx, viewer, scope.ProjectID, scope.BranchID, ref, owner.UserID)
		if readErr != nil || !meta.Available || meta.RunID != task.RunID {
			t.Fatalf("read-only projection failed: %+v %v", meta, readErr)
		}
		readKey := viewer
		readKey.TokenScope = "read"
		meta, readErr = a.Repo.ResolveProjectTeamExecution(ctx, tx, readKey, scope.ProjectID, scope.BranchID, ref, owner.UserID)
		if readErr != nil || !meta.Available || meta.RunID != task.RunID {
			t.Fatalf("original read scope could not read a published safe summary: %+v %v", meta, readErr)
		}
	})
	t.Run("archived-team-keeps-original-reference-without-new-status-or-bind", func(t *testing.T) {
		if _, updateErr := a.Repo.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, scope.ProjectID); updateErr != nil {
			t.Fatal(updateErr)
		}
		defer a.Repo.Pool.Exec(ctx, `UPDATE projects SET status='active' WHERE id=$1`, scope.ProjectID)
		task := collaboration.Tasks[0]
		ref := domain.TeamExecutionRef{PlanID: collaboration.ID, TaskID: task.ID, Generation: task.Generation}
		meta, readErr := read(viewer, scope.ProjectID, scope.BranchID, ref, owner.UserID)
		if readErr != nil || meta.Available || meta.State != "" || meta.RunID != "" || meta.ActorID != owner.UserID {
			t.Fatalf("archived read failed or revealed fresh execution: %+v %v", meta, readErr)
		}
		if _, readErr = read(owner, scope.ProjectID, scope.BranchID, ref, ""); readErr == nil {
			t.Fatal("archived project acquired a new execution binding")
		}
	})
	if after := fingerprint(); after != before {
		t.Fatal("metadata reads mutated original Runs, tasks, assignees, attempts, outbox, holds or controls")
	}
	t.Run("producer-revocation-stops-refresh-without-impersonation", func(t *testing.T) {
		if _, updateErr := a.Repo.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, owner.UserID); updateErr != nil {
			t.Fatal(updateErr)
		}
		task := collaboration.Tasks[0]
		ref := domain.TeamExecutionRef{PlanID: collaboration.ID, TaskID: task.ID, Generation: task.Generation}
		meta, readErr := read(viewer, scope.ProjectID, scope.BranchID, ref, owner.UserID)
		if readErr != nil || meta.Available || meta.RunID != "" || meta.State != "" || meta.ActorID != owner.UserID {
			t.Fatalf("revoked producer still refreshes original execution: %+v %v", meta, readErr)
		}
		if _, listErr := a.Repo.ListProjectCollaborationPlans(ctx, scope, 50); listErr == nil {
			t.Fatal("revoked author can still discover original plans")
		}
	})
	if after := fingerprint(); after != before {
		t.Fatal("revoked metadata refresh changed original execution or budgets")
	}
	t.Run("professional-developer-plans-remain-outside-team-projection", func(t *testing.T) {
		if _, updateErr := a.Repo.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, owner.UserID); updateErr != nil {
			t.Fatal(updateErr)
		}
		// Mark the owned fixture binding as a professional task. No production
		// admission or provider execution is performed by this negative fixture.
		task := dramaPlan.Tasks[0]
		if _, updateErr := a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET task_type='professional.colorist' WHERE task_id=$1 AND generation=$2`, task.ID, task.Generation); updateErr != nil {
			t.Fatal(updateErr)
		}
		list, listErr := a.Repo.ListProjectCollaborationPlans(ctx, scope, 50)
		if listErr != nil || len(list.Plans) != 2 {
			t.Fatalf("professional plan was offered: %+v %v", list, listErr)
		}
		ref := domain.TeamExecutionRef{PlanID: dramaPlan.ID, TaskID: task.ID, Generation: task.Generation}
		if _, readErr := read(owner, scope.ProjectID, scope.BranchID, ref, ""); !errors.Is(readErr, pgx.ErrNoRows) {
			t.Fatalf("professional plan became bindable through project duties: %v", readErr)
		}
		meta, readErr := read(viewer, scope.ProjectID, scope.BranchID, ref, owner.UserID)
		if readErr != nil || meta.Available || meta.RunID != "" || meta.Role != "" || meta.State != "" {
			t.Fatalf("professional metadata became shared: %+v %v", meta, readErr)
		}
	})
	t.Log("real PG: existing three-role collaboration/drama/plain plans bound by original author; published metadata only, exact generations, revoked producer unavailable; zero new Run/attempt/outbox/hold/control/assignee mutation")
}
