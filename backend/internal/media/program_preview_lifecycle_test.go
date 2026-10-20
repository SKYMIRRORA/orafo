package media

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func silentPreviewPlan(t *testing.T, svc *PlanService, scope domain.RenderScope) domain.RenderPlan {
	t.Helper()
	profile, e := svc.Compiler.Profile(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	audio := PlanAudioPolicy()
	audio.PolicyDigest = domain.RenderAudioDigest(audio)
	p := domain.RenderPlan{SchemaVersion: 2, CompilerVersion: domain.RenderCompilerVersion, Scope: scope, ExecutionProfile: profile, Output: domain.RenderOutput{Mode: "final", Width: 160, Height: 160, FrameRate: domain.RenderRational{Numerator: 25, Denominator: 1}, PixelFormat: "yuv420p", Container: "mp4", VideoCodec: "h264", ProgramDurationTick: 1000, Timebase: 1000, FrameCount: 25, OutputDurationTick: 1000, AudioSampleCount: 48000}, Tracks: []domain.RenderTrack{}, Sources: []domain.RenderSource{}, Usages: []domain.RenderUsage{}, Visuals: []domain.RenderVisual{}, Audio: audio, Captions: []domain.RenderCaption{}, Fonts: []domain.RenderFont{}, Placeholders: []domain.RenderPlaceholder{}}
	p.PlanDigest = domain.RenderPlanDigest(p)
	if e = domain.ValidateRenderPlanIdentity(p); e != nil {
		t.Fatal(e)
	}
	svc.remember(p)
	return p
}

func TestProgramPreviewSharedActualManagerConcurrencyCancelAndNoDomainWrites(t *testing.T) {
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
	program, e := m.PrepareProgram(ctx, actor, scope.ProjectID, scope.BranchID, plans[0].PlanDigest, request)
	if e != nil || program.Status != "preparing" {
		t.Fatal(e, program)
	}
	_, e = m.Prepare(ctx, actor, scope.ProjectID, scope.BranchID, plans[0].PlanDigest, domain.ID())
	wantPreviewCode(t, e, "render_preview_busy")
	audio, e := m.Prepare(ctx, actors[1], scopes[1].ProjectID, scopes[1].BranchID, plans[1].PlanDigest, domain.ID())
	if e != nil || audio.Status != "preparing" {
		t.Fatal(e, audio)
	}
	_, e = m.PrepareProgram(ctx, actors[2], scopes[2].ProjectID, scopes[2].BranchID, plans[2].PlanDigest, domain.ID())
	wantPreviewCode(t, e, "render_preview_busy")
	m.mu.Lock()
	running, reserved := m.running, m.reserved
	m.mu.Unlock()
	if running != 2 || reserved != previewReservation("program", plans[0])+previewReservation("audio", plans[1]) {
		t.Fatal("shared slots or reservation differ", running, reserved)
	}
	cancelled, e := m.CancelProgram(ctx, actor, scope.ProjectID, scope.BranchID, request, true)
	if e != nil || cancelled.TicketID != program.TicketID || cancelled.Status != "cancelled" {
		t.Fatal(e, cancelled)
	}
	// Cancelling does not release the encoder slot until computation exits.
	_, e = m.PrepareProgram(ctx, actors[2], scopes[2].ProjectID, scopes[2].BranchID, plans[2].PlanDigest, domain.ID())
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
	_, e = m.ReadProgram(ctx, actors[1], scopes[1].ProjectID, scopes[1].BranchID, audio.TicketID, false)
	wantPreviewCode(t, e, "render_preview_not_found")
	replay, e := m.PrepareProgram(ctx, actor, scope.ProjectID, scope.BranchID, plans[0].PlanDigest, request)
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

func wantPreviewCode(t *testing.T, e error, code string) {
	t.Helper()
	if de, ok := e.(*domain.Error); !ok || de.Code != code {
		t.Fatalf("wanted %s, got %v", code, e)
	}
}

func TestProgramPreviewCancelsActualEncoderAndRemovesPartialFile(t *testing.T) {
	svc, actor, scope := previewPG(t)
	p := silentPreviewPlan(t, svc, scope)
	// A deliberately long, high-resolution, source-free synthetic program keeps
	// the real encoder busy without importing or generating any domain object.
	p.Output.Width = 1920
	p.Output.Height = 1080
	p.Output.ProgramDurationTick = 60000
	p.Output.OutputDurationTick = 60000
	p.Output.FrameCount = 1500
	p.Output.AudioSampleCount = 2880000
	p.PlanDigest = domain.RenderPlanDigest(p)
	svc.remember(p)
	ctx := context.Background()
	m := svc.Preview
	v, e := m.PrepareProgram(ctx, actor, scope.ProjectID, scope.BranchID, p.PlanDigest, domain.ID())
	if e != nil {
		t.Fatal(e)
	}
	m.mu.Lock()
	output := m.tickets[v.TicketID].entry.path
	m.mu.Unlock()
	deadline := time.Now().Add(10 * time.Second)
	var size int64
	for {
		info, err := os.Stat(output)
		if err == nil && info.Size() > 0 {
			size = info.Size()
			break
		}
		m.mu.Lock()
		state := m.tickets[v.TicketID].entry.state
		m.mu.Unlock()
		if state != "preparing" || time.Now().After(deadline) {
			t.Fatal("real encoder did not open output", state, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	start := time.Now()
	cancelled, e := m.CancelProgram(ctx, actor, scope.ProjectID, scope.BranchID, v.TicketID, false)
	if e != nil || cancelled.Status != "cancelled" {
		t.Fatal(e, cancelled)
	}
	for {
		m.mu.Lock()
		running := m.running
		state := m.tickets[v.TicketID].entry.state
		m.mu.Unlock()
		if running == 0 {
			if state != "cancelled" {
				t.Fatal("cancelled encoder published", state)
			}
			break
		}
		if time.Since(start) > 5*time.Second {
			t.Fatal("cancelled FFmpeg failed to exit")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("partial MP4 retained", err)
	}
	disk, err := m.diskUsage()
	if err != nil || disk != 0 {
		t.Fatal("encoder work/partial bytes retained", disk, err)
	}
	t.Logf("real FFmpeg opened %d output bytes; cancellation killed and reaped encoder, cleared work and output in %s", size, time.Since(start))
}

func TestProgramPreviewDiskAdmissionIncludesWorkFontsAndCrashRemnants(t *testing.T) {
	m := NewPreviewManager(&PlanService{Assets: &assets.Service{Root: t.TempDir()}})
	defer m.Close()
	if e := m.initRoot(); e != nil {
		t.Fatal(e)
	}
	work := filepath.Join(m.root, "plan-render-owned-orphan")
	if e := os.MkdirAll(filepath.Join(work, "fonts"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(work, "fonts", "fixed.ttf"), make([]byte, 4096), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(work, "filter.txt"), []byte("filter"), 0600); e != nil {
		t.Fatal(e)
	}
	orphan := filepath.Join(m.root, domain.ID()+".mp4")
	f, e := os.Create(orphan)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(2 << 30); e != nil {
		t.Fatal(e)
	}
	f.Close()
	disk, e := m.diskUsage()
	if e != nil || disk != (2<<30)+4096+6 {
		t.Fatal("actual work/orphan bytes missing", disk, e)
	}
	wantPreviewCode(t, m.evictUnused(previewReservation("program", domain.RenderPlan{})), "render_preview_budget")
	old := time.Now().Add(-16 * time.Minute)
	if e = os.Chtimes(orphan, old, old); e != nil {
		t.Fatal(e)
	}
	if e = os.Chtimes(work, old, old); e != nil {
		t.Fatal(e)
	}
	m.collect(time.Now())
	disk, e = m.diskUsage()
	if e != nil || disk != 0 {
		t.Fatal("owned expired remnants not removed", disk, e)
	}
	p := domain.RenderPlan{Fonts: []domain.RenderFont{{ID: "font-a"}, {ID: "font-a"}, {ID: "font-b"}}}
	if previewWorkAllowance("program", p)-previewWorkAllowance("audio", p) != 64<<20 {
		t.Fatal("font reservations not deduplicated")
	}
	// Neither a file outside the cache nor a symlink can become a cleanup target.
	outside := filepath.Join(filepath.Dir(m.root), "original.mp4")
	os.WriteFile(outside, []byte("original"), 0600)
	m.safeRemove(outside)
	if b, e := os.ReadFile(outside); e != nil || string(b) != "original" {
		t.Fatal("original removed")
	}
	unknown := filepath.Join(m.root, "not-owned-directory")
	os.Mkdir(unknown, 0700)
	if _, e = m.diskUsage(); e == nil {
		t.Fatal("unknown directory accepted")
	}
	m.collect(time.Now())
	if _, e = os.Stat(unknown); e != nil {
		t.Fatal("unknown directory removed")
	}
}

func TestProgramPreviewResponseDoesNotChangeAudioContract(t *testing.T) {
	p := data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID()}
	project, branch, request := domain.ID(), domain.ID(), domain.ID()
	if previewRequestKey("audio", p, project, branch, request) == previewRequestKey("program", p, project, branch, request) {
		t.Fatal("request kind collision")
	}
	m := NewPreviewManager(nil)
	now := time.Now()
	entry := &previewEntry{state: "ready", plan: domain.RenderPlan{Output: domain.RenderOutput{Width: 160, Height: 160, FrameRate: domain.RenderRational{Numerator: 25, Denominator: 1}, PixelFormat: "yuv420p", Timebase: 1000, OutputDurationTick: 1000}}, proof: &PlanReport{Report: Report{Width: 160, Height: 160, Frames: 25}, Audio: PlanAudioReport{IntendedSamples: 48000}, Output: PlanOutputProof{SHA256: strings.Repeat("a", 64), Size: 123}}}
	ticket := &previewTicket{id: domain.ID(), request: request, scope: domain.PreviewScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID, ProjectID: project, BranchID: branch}, entry: entry, created: now, expires: now.Add(time.Minute)}
	audio := m.response(ticket).AudioPreviewResponse
	b, _ := json.Marshal(audio)
	if bytesContainAny(b, `"kind"`, `"rendition"`, `video/mp4`, `"videoCodec"`) || audio.Proxy.MIMEType != "audio/mp4" {
		t.Fatal("audio contract changed", string(b))
	}
	entry.kind = "program"
	program := m.response(ticket).program()
	b, _ = json.Marshal(program)
	if program.Kind != "program" || program.Rendition != domain.ProgramPreviewRendition || program.Proxy.MIMEType != "video/mp4" || program.Proxy.FrameCount != 25 || !program.Proxy.CaptionsBurnedIn || !strings.Contains(program.StatusURL, "/program/tickets/") {
		t.Fatal("program response mismatch", string(b))
	}
	ticket.cancelled = true
	if v := m.response(ticket).program(); v.Proxy != nil || v.Status != "cancelled" {
		t.Fatal("cancelled program leaked playable proxy")
	}
}
func bytesContainAny(b []byte, values ...string) bool {
	for _, v := range values {
		if strings.Contains(string(b), v) {
			return true
		}
	}
	return false
}
