package media

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"testing"
	"time"
)

func TestPictureV3SharedManagerCapacityCancellationAndIsolation(t *testing.T) {
	svc, actor, scope := previewPG(t)
	ctx := context.Background()
	m := svc.Preview
	actors := []data.Principal{actor}
	scopes := []domain.RenderScope{scope}
	// Only this test's randomly named PostgreSQL schema is modified for setup.
	// Additional workspaces let one actual manager reach its two-process limit.
	for i := 0; i < 2; i++ {
		p := actor
		p.WorkspaceID = domain.ID()
		if _, e := svc.Store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'synthetic shared preview budget')`, p.WorkspaceID); e != nil {
			t.Fatal(e)
		}
		if _, e := svc.Store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), p.WorkspaceID, p.UserID); e != nil {
			t.Fatal(e)
		}
		project, e := svc.Store.CreateProject(ctx, p, "明确合成并发预算", "blank", "")
		if e != nil {
			t.Fatal(e)
		}
		s, e := svc.Store.Snapshot(ctx, p, project.ID)
		if e != nil {
			t.Fatal(e)
		}
		digest, e := domain.RenderSnapshotDigest(s)
		if e != nil {
			t.Fatal(e)
		}
		actors = append(actors, p)
		scopes = append(scopes, domain.RenderScope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, ProjectRevision: project.Revision, BranchID: project.BranchID, BranchHeadRevision: project.BranchHeadRevision, TimelineID: project.TimelineID, TimelineRevision: int64(domain.Number(s.Timeline, "revision")), SnapshotDigest: digest})
	}
	plans := []domain.RenderPlan{}
	for _, s := range scopes {
		plans = append(plans, silentPreviewPlan(t, svc, s))
	}
	businessHash := func() string {
		snaps := []domain.Snapshot{}
		for i, p := range actors {
			s, e := svc.Store.Snapshot(ctx, p, scopes[i].ProjectID)
			if e != nil {
				t.Fatal(e)
			}
			snaps = append(snaps, s)
		}
		var exports, runs, assets, takes int64
		if e := svc.Store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM media_exports),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM assets),(SELECT count(*) FROM takes)`).Scan(&exports, &runs, &assets, &takes); e != nil {
			t.Fatal(e)
		}
		return domain.RenderDigest(domain.Row{"snapshots": snaps, "exports": exports, "runs": runs, "assets": assets, "takes": takes})
	}

	synthetic, resolve, compiler, _ := pictureV3Fixture(t, t.TempDir())
	original, err := compiler.CompileV3(ctx, synthetic, Options{Mode: "final", Width: 160, Height: 160}, resolve)
	if err != nil {
		t.Fatal(err)
	}
	v3Plans := []domain.RenderPlanV3{}
	for _, scope := range scopes {
		v := clonePlanV3(original)
		v.Scope = scope
		for i := range v.Sources {
			v.Sources[i].ProjectID = scope.ProjectID
		}
		v.PlanDigest = domain.RenderPlanDigestV3(v)
		if err := domain.ValidateRenderPlanIdentityV3(v); err != nil {
			t.Fatal(err)
		}
		svc.rememberV3(v)
		v3Plans = append(v3Plans, v)
	}
	before := businessHash()
	// A deterministic barrier at real profile lookup keeps both computations
	// alive. No renderer/manager function is replaced by a test stub.
	svc.Compiler.mu.Lock()
	locked := true
	defer func() {
		if locked {
			svc.Compiler.mu.Unlock()
		}
	}()
	request := domain.ID()
	program, e := m.PrepareProgramV3(ctx, actor, scope.ProjectID, scope.BranchID, v3Plans[0].PlanDigest, request)
	if e != nil || program.Status != "preparing" {
		t.Fatal(e, program)
	}
	_, e = m.Prepare(ctx, actor, scope.ProjectID, scope.BranchID, plans[0].PlanDigest, domain.ID())
	wantPreviewCode(t, e, "render_preview_busy")
	audio, e := m.Prepare(ctx, actors[1], scopes[1].ProjectID, scopes[1].BranchID, plans[1].PlanDigest, domain.ID())
	if e != nil || audio.Status != "preparing" {
		t.Fatal(e, audio)
	}
	_, e = m.PrepareProgramV3(ctx, actors[2], scopes[2].ProjectID, scopes[2].BranchID, v3Plans[2].PlanDigest, domain.ID())
	wantPreviewCode(t, e, "render_preview_busy")
	m.mu.Lock()
	running, reserved := m.running, m.reserved
	m.mu.Unlock()
	if running != 2 || reserved != (previewOutputLimit+previewWorkAllowanceV3(v3Plans[0]))+previewReservation("audio", plans[1]) {
		t.Fatal("shared slots or reservation differ", running, reserved)
	}
	cancelled, e := m.CancelProgramV3(ctx, actor, scope.ProjectID, scope.BranchID, request, true)
	if e != nil || cancelled.TicketID != program.TicketID || cancelled.Status != "cancelled" {
		t.Fatal(e, cancelled)
	}
	// Cancelling does not release the encoder slot until computation exits.
	_, e = m.PrepareProgramV3(ctx, actors[2], scopes[2].ProjectID, scopes[2].BranchID, v3Plans[2].PlanDigest, domain.ID())
	wantPreviewCode(t, e, "render_preview_busy")
	svc.Compiler.mu.Unlock()
	locked = false
	deadline := time.Now().Add(8 * time.Second)
	for {
		m.mu.Lock()
		running = m.running
		m.mu.Unlock()
		if running == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("computations did not exit")
		}
		time.Sleep(10 * time.Millisecond)
	}
	audio, e = m.Read(ctx, actors[1], scopes[1].ProjectID, scopes[1].BranchID, audio.TicketID, false)
	if e != nil || audio.Status != "ready" || audio.Proxy == nil {
		t.Fatal("uncancelled real AAC failed", e, audio)
	}
	_, e = m.ReadProgramV3(ctx, actors[1], scopes[1].ProjectID, scopes[1].BranchID, audio.TicketID, false)
	wantPreviewCode(t, e, "render_preview_not_found")
	replay, e := m.PrepareProgramV3(ctx, actor, scope.ProjectID, scope.BranchID, v3Plans[0].PlanDigest, request)
	if e != nil || replay.Status != "cancelled" || replay.TicketID != program.TicketID {
		t.Fatal("cancelled request revived", e, replay)
	}
	m.mu.Lock()
	budgetLeaked := m.reserved != 0 || m.workspaceRunning[actor.WorkspaceID] != 0 || m.workspaceRunning[actors[1].WorkspaceID] != 0
	programPath := m.tickets[program.TicketID].entry.path
	m.mu.Unlock()
	if budgetLeaked {
		t.Fatal("computation budget leaked")
	}
	if _, e = os.Stat(programPath); !os.IsNotExist(e) {
		t.Fatal("cancelled partial output retained", e)
	}
	if before != businessHash() {
		t.Fatal("transient computations changed project/assets/takes/runs/exports")
	}
	t.Log("two real computation goroutines share 2/global and 1/workspace; cancellation retains slot until exit; audio succeeds; no domain writes")
}
