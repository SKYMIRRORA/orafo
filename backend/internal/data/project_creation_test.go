package data

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
)

func TestProjectCreationInputBoundaries(t *testing.T) {
	for _, key := range []string{"", " leading", "trailing ", "-first", "with/slash", "中文", "x\n", strings.Repeat("a", 129)} {
		if ValidateProjectCreationOperation(key) == nil {
			t.Fatal("accepted key", key)
		}
	}
	for _, key := range []string{domain.ID(), "legacy.v1:stable_key", strings.Repeat("a", 128)} {
		if e := ValidateProjectCreationOperation(key); e != nil {
			t.Fatal(e)
		}
	}
	for _, tc := range []struct {
		name, desc string
		ok         bool
	}{
		{"  ", "", false}, {strings.Repeat("界", 100), strings.Repeat("a", 16000), true}, {strings.Repeat("界", 101), "", false},
		{"ok", strings.Repeat("a", 16001), false}, {"a\x00", "", false}, {"a", "\x00", false}, {"\xff", "", false}, {"a", "\xff", false}, {"  原题  ", "  原说明  ", true},
	} {
		r, e := normalizeProjectCreation(tc.name, "blank", tc.desc)
		if (e == nil) != tc.ok {
			t.Fatalf("boundary: %q %v", tc.name, e)
		}
		if e == nil && (r.Name != strings.TrimSpace(tc.name) || r.Description != tc.desc) {
			t.Fatal("normalization differs")
		}
	}
}

func creationCounts(t *testing.T, s *Store) string {
	t.Helper()
	var b []byte
	e := s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('projects',(SELECT count(*) FROM projects),'commands',(SELECT count(*) FROM commands),'events',(SELECT count(*) FROM domain_events),'outbox',(SELECT count(*) FROM outbox),'entities',(SELECT count(*) FROM creative_entities),'tracks',(SELECT count(*) FROM tracks))`).Scan(&b)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}

func TestProjectCreationReceiptOriginalAndReadOnly(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	op := domain.ID()
	proj, e := s.CreateProjectOperation(ctx, p, "  初稿  ", "narrative", "说明", op)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := s.ProjectCreationReceipt(ctx, p, op)
	if e != nil || !reflect.DeepEqual(receipt.Project, proj) || receipt.Request.Name != "初稿" || receipt.Project.Revision != 1 || receipt.Project.BranchHeadRevision != 1 || receipt.Project.DefaultBranchID != proj.BranchID {
		t.Fatalf("original receipt: %+v %v", receipt, e)
	}
	_, e = s.Execute(ctx, p, envelope(p, proj, "project.update", domain.Row{"name": "后来改名"}, nil, map[string]int64{proj.ID: 1}))
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Execute(ctx, p, envelope(p, proj, "project.archive", domain.Row{"archived": true}, nil, map[string]int64{proj.ID: 2}))
	if e != nil {
		t.Fatal(e)
	}
	before := creationCounts(t, s)
	got, e := s.ProjectCreationReceipt(ctx, p, op)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("mutated receipt", e, got)
	}
	replay, e := s.CreateProjectOperation(ctx, p, "初稿", "narrative", "说明", op)
	if e != nil || !reflect.DeepEqual(replay, proj) {
		t.Fatal("replay depended on current archived project", e, replay)
	}
	if creationCounts(t, s) != before {
		t.Fatal("receipt/replay wrote")
	}
	if _, e = s.CreateProjectOperation(ctx, p, "different", "narrative", "说明", op); errorCode(e) != "idempotency_conflict" {
		t.Fatal(e)
	}
	if _, e = s.ProjectCreationReceipt(ctx, p, domain.ID()); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	viewer := p
	viewer.Role = "viewer"
	viewer.TokenScope = "read"
	if got, e = s.ProjectCreationReceipt(ctx, viewer, op); e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("readonly could not recover", e)
	}
	if _, e = s.CreateProjectOperation(ctx, viewer, "初稿", "narrative", "说明", op); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e = s.CreateProjectOperation(ctx, p, "stale owner", "blank", "", domain.ID()); errorCode(e) != "forbidden" {
		t.Fatal("stale role created", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProjectCreationReceipt(ctx, p, op); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if creationCounts(t, s) != before {
		t.Fatal("denials wrote")
	}
}

func TestProjectCreationConcurrentAndInFlightRecovery(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	op := domain.ID()
	before := creationCounts(t, s)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, projectCreationCommandID(p, op)); e != nil {
		t.Fatal(e)
	}
	type answer struct {
		p domain.Project
		e error
	}
	ch := make(chan answer, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			v, e := s.CreateProjectOperation(ctx, p, "同一个任务", "visual", "说明", op)
			ch <- answer{v, e}
		}()
	}
	close(start)
	if _, e = s.ProjectCreationReceipt(ctx, p, op); errorCode(e) != "not_found" {
		t.Fatal("uncommitted create visible", e)
	}
	if creationCounts(t, s) != before {
		t.Fatal("in-flight receipt wrote")
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	wg.Wait()
	close(ch)
	var first domain.Project
	for a := range ch {
		if a.e != nil {
			t.Fatal(a.e)
		}
		if first.ID == "" {
			first = a.p
		} else if !reflect.DeepEqual(first, a.p) {
			t.Fatal("concurrent receipts differ")
		}
	}
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE workspace_id=$1 AND actor_id=$2 AND type='project.create' AND correlation_id=$3`, p.WorkspaceID, p.UserID, op).Scan(&n); e != nil || n != 1 {
		t.Fatal("duplicate command", n, e)
	}
	for table, condition := range map[string]string{"projects": "id", "domain_events": "project_id"} {
		if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE `+condition+`=$1`, first.ID).Scan(&n); e != nil || n != 1 {
			t.Fatal(table, n, e)
		}
	}
	var entities, tracks, events int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM creative_entities WHERE project_id=$1),(SELECT count(*) FROM tracks WHERE project_id=$1),(SELECT count(*) FROM outbox o JOIN domain_events d ON d.seq=o.event_seq WHERE d.project_id=$1)`, first.ID).Scan(&entities, &tracks, &events); e != nil || entities != 1 || tracks != 3 || events != 1 {
		t.Fatal("partial or duplicate template", e, entities, tracks, events)
	}
}

func TestProjectCreationIdentityIsolationAndCorruptReceipt(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	op := "legacy.project-key"
	a, e := s.CreateProjectOperation(ctx, p, "本人", "blank", "", op)
	if e != nil {
		t.Fatal(e)
	}
	other := p
	other.UserID = domain.ID()
	if _, e = s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'other','not-used');`, other.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, domain.ID(), p.WorkspaceID, other.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProjectCreationReceipt(ctx, other, op); errorCode(e) != "not_found" {
		t.Fatal("actor leak", e)
	}
	b, e := s.CreateProjectOperation(ctx, other, "他人", "blank", "", op)
	if e != nil || a.ID == b.ID {
		t.Fatal("actor identity collision", e)
	}
	foreign := p
	foreign.WorkspaceID = domain.ID()
	if _, e = s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other workspace')`, foreign.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), foreign.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProjectCreationReceipt(ctx, foreign, op); errorCode(e) != "not_found" {
		t.Fatal("workspace leak", e)
	}
	c, e := s.CreateProjectOperation(ctx, foreign, "另一工作区", "blank", "", op)
	if e != nil || c.ID == a.ID {
		t.Fatal("workspace identity collision", e)
	}
	for _, scope := range []string{"project:elsewhere", "read"} {
		restricted := p
		restricted.TokenScope = scope
		if _, e = s.CreateProjectOperation(ctx, restricted, "restricted", "blank", "", domain.ID()); errorCode(e) != "forbidden" {
			t.Fatal(e)
		}
	}
	bad := p
	bad.TokenScope = "project:elsewhere"
	if _, e = s.ProjectCreationReceipt(ctx, bad, op); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	receipt, e := s.ProjectCreationReceipt(ctx, p, op)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE commands SET changes='[]' WHERE id=$1`, receipt.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProjectCreationReceipt(ctx, p, op); errorCode(e) != "creation_receipt_invalid" {
		t.Fatal("corrupt receipt accepted", e)
	}
	if _, e = s.CreateProjectOperation(ctx, p, "本人", "blank", "", op); errorCode(e) != "creation_receipt_invalid" {
		t.Fatal("corrupt replay accepted", e)
	}
}

func TestProjectCreationHistoricalReceiptWithoutNewLengthLimit(t *testing.T) {
	p := Principal{UserID: domain.ID(), WorkspaceID: domain.ID()}
	op := domain.ID()
	command := projectCreationCommandID(p, op)
	// Historical valid commands can exceed the new request limit; recovery must
	// validate their recorded identity, not retroactively reject old payloads.
	projectID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":project")).String()
	branchID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":branch")).String()
	req := domain.Row{"name": "旧操作", "kind": "blank", "description": strings.Repeat("a", 16001)}
	payload, _ := json.Marshal(req)
	row := domain.Row{"id": projectID, "workspace_id": p.WorkspaceID, "branch_id": branchID, "revision": 1, "name": req["name"], "kind": req["kind"], "description": req["description"]}
	changes, _ := json.Marshal([]domain.Change{{ResourceType: "project", ResourceID: projectID, After: row}})
	if _, e := decodeProjectCreationReceipt(p, op, projectID, branchID, Hash(string(payload)), payload, changes); e != nil {
		t.Fatal(e)
	}
}
