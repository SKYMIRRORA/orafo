package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"orafo/internal/domain"
	"testing"
	"time"

	"github.com/google/uuid"
)

func archiveMethodFixture(t *testing.T, f *promptFixture) {
	t.Helper()
	var revision int64
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT revision FROM projects WHERE id=$1`, f.project.ID).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	_, e := f.s.Execute(context.Background(), f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "project.archive", SchemaVersion: 1, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, ExpectedRevisions: map[string]int64{f.project.ID: revision}, Payload: marshal(map[string]any{"archived": true})})
	if e != nil {
		t.Fatal(e)
	}
}

func seedMethodMemory(t *testing.T, f *promptFixture) (Skill, MemoryEntry, PromptDefinition) {
	t.Helper()
	skill := BuiltinSkills()[0]
	skill.ID = "project.archive-fixture"
	got := f.http("POST", "/skills", map[string]any{"projectId": f.project.ID, "skill": skill})
	if got.Code != 201 {
		t.Fatalf("seed method %d %s", got.Code, got.Body.String())
	}
	var memory MemoryEntry
	got = f.http("POST", "/memories", map[string]any{"projectId": f.project.ID, "kind": "preference", "predicate": "tone", "value": "保留已确认内容", "source": "明确指定", "status": "confirmed"})
	if got.Code != 201 {
		t.Fatalf("seed memory %d %s", got.Code, got.Body.String())
	}
	if e := json.Unmarshal(got.Body.Bytes(), &memory); e != nil {
		t.Fatal(e)
	}
	prompt := PromptDefinition{ID: uuid.NewString(), Version: 1, Status: "draft", Title: "归档前提示词"}
	got = f.http("POST", "/prompts", map[string]any{"projectId": f.project.ID, "prompt": prompt})
	if got.Code != 201 {
		t.Fatalf("seed prompt %d %s", got.Code, got.Body.String())
	}
	return skill, memory, prompt
}

type authoringArchiveWrite struct {
	name, method, path string
	body               any
}

func archivedMethodWrites(f *promptFixture, skill Skill, memory MemoryEntry, prompt PromptDefinition) []authoringArchiveWrite {
	next := skill
	next.Version = "1.0.1"
	prompt.Version++
	return []authoringArchiveWrite{
		{"method revision", "POST", "/skills", map[string]any{"projectId": f.project.ID, "skill": next}},
		{"method status", "POST", "/skills/" + skill.ID + "/status", map[string]any{"projectId": f.project.ID, "version": skill.Version, "status": "revoked"}},
		{"memory create", "POST", "/memories", map[string]any{"projectId": f.project.ID, "kind": "preference", "predicate": "tone", "value": "不应保存", "source": "test", "status": "candidate"}},
		{"memory update", "PATCH", "/memories/" + memory.ID, map[string]any{"projectId": f.project.ID, "expectedRevision": memory.Revision, "status": "disabled", "value": "不应保存"}},
		{"memory delete", "PATCH", "/memories/" + memory.ID, map[string]any{"projectId": f.project.ID, "expectedRevision": memory.Revision, "status": "deleted"}},
		{"legacy prompt revision", "POST", "/prompts", map[string]any{"projectId": f.project.ID, "prompt": prompt}},
	}
}
func authoringArchiveSnapshot(t *testing.T, f *promptFixture) string {
	t.Helper()
	var snapshot string
	e := f.s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('skills',(SELECT jsonb_agg(to_jsonb(s) ORDER BY id,version) FROM runtime_skill_versions s),'memories',(SELECT jsonb_agg(to_jsonb(m) ORDER BY id) FROM runtime_memories m),'prompts',(SELECT jsonb_agg(to_jsonb(p) ORDER BY id,revision) FROM runtime_prompt_revisions p),'purges',(SELECT jsonb_agg(to_jsonb(p) ORDER BY operation_id) FROM runtime_payload_purge p))::text`).Scan(&snapshot)
	if e != nil {
		t.Fatal(e)
	}
	return snapshot
}
func assertAuthoringArchived(t *testing.T, got *httptest.ResponseRecorder) {
	t.Helper()
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if e := json.Unmarshal(got.Body.Bytes(), &response); e != nil {
		t.Fatal(e)
	}
	if got.Code != 400 || response.Error.Code != "PROJECT_ARCHIVED" {
		t.Fatalf("wanted specific archive rejection, got %d %s", got.Code, got.Body.String())
	}
}
func TestAuthoringArchivePGRejectsWritesPreservesHistoryAndReceipts(t *testing.T) {
	f := newPromptFixture(t)
	skill, memory, prompt := seedMethodMemory(t, f)
	draft := authorPromptFixture()
	command := PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: uuid.NewString(), Kind: "draft.save", Prompt: &draft}
	receipt := f.command(t, command)
	archiveMethodFixture(t, f)
	before := authoringArchiveSnapshot(t, f)
	for _, tc := range archivedMethodWrites(f, skill, memory, prompt) {
		t.Run(tc.name, func(t *testing.T) { assertAuthoringArchived(t, f.http(tc.method, tc.path, tc.body)) })
	}
	next := command
	next.ID = uuid.NewString()
	next.DefinitionID = uuid.NewString()
	assertAuthoringArchived(t, f.http("POST", "/prompt-authoring/commands", next))
	for _, path := range []string{"/skills", "/memories", "/prompts", "/prompt-authoring", "/memories/" + memory.ID + "/usage", "/prompt-authoring/commands/" + receipt.ID} {
		got := f.http("GET", path+"?projectId="+f.project.ID, nil)
		if got.Code != 200 {
			t.Fatalf("history %s %d %s", path, got.Code, got.Body.String())
		}
	}
	if got := f.http("POST", "/prompt-authoring/commands", command); got.Code != 200 {
		t.Fatalf("original receipt replay %d %s", got.Code, got.Body.String())
	}
	if after := authoringArchiveSnapshot(t, f); before != after {
		t.Fatal("archive rejection changed method/memory/prompt data or purge queue")
	}
	if f.calls.Load() != 0 {
		t.Fatal("archive checks called provider")
	}
	// Repository writes also recheck current membership even when callers had a stale role.
	if _, e := f.s.Pool.Exec(context.Background(), `UPDATE projects SET status='active' WHERE id=$1;`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	_, e := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	referenceErrorCode(t, e, "AUTH_REVOKED")
	memory.ID = ""
	_, e = f.a.Repo.CreateMemory(context.Background(), memory)
	referenceErrorCode(t, e, "AUTH_REVOKED")
	e = f.a.Repo.UpdateMemory(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, memory.ID, memory.Revision, "disabled", "")
	referenceErrorCode(t, e, "AUTH_REVOKED")
	if got := f.http("GET", "/prompt-authoring/commands/"+receipt.ID+"?projectId="+f.project.ID, nil); got.Code != 200 {
		t.Fatal("viewer lost original receipt", got.Code)
	}
}

func TestAuthoringArchivePGConcurrentArchiveWaitsThenRejects(t *testing.T) {
	// Every write is tested against an uncommitted archive on another connection.
	// Observe PostgreSQL's real blocker relationship, not a timing-only assertion.
	for i, name := range []string{"method revision", "method status", "memory create", "memory update", "memory delete", "legacy prompt revision"} {
		t.Run(name, func(t *testing.T) {
			f := newPromptFixture(t)
			skill, memory, prompt := seedMethodMemory(t, f)
			tc := archivedMethodWrites(f, skill, memory, prompt)[i]
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			tx, e := f.s.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(context.Background())
			var archivePID int
			if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&archivePID); e != nil {
				t.Fatal(e)
			}
			if _, e = tx.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID); e != nil {
				t.Fatal(e)
			}
			before := authoringArchiveSnapshot(t, f)
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- f.http(tc.method, tc.path, tc.body) }()
			deadline := time.Now().Add(5 * time.Second)
			blocked := false
			for time.Now().Before(deadline) {
				if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock')`, archivePID).Scan(&blocked); e != nil {
					t.Fatal(e)
				}
				if blocked {
					break
				}
				select {
				case got := <-done:
					t.Fatalf("write bypassed in-flight archive: %d %s", got.Code, got.Body.String())
				case <-time.After(10 * time.Millisecond):
				}
			}
			if !blocked {
				t.Fatal("writer did not wait for the project archive row lock")
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			select {
			case got := <-done:
				assertAuthoringArchived(t, got)
			case <-ctx.Done():
				t.Fatal("writer failed to resolve after archive", ctx.Err())
			}
			if before != authoringArchiveSnapshot(t, f) {
				t.Fatal("concurrent archive leaked a write")
			}
			if f.calls.Load() != 0 {
				t.Fatal("concurrent archive called provider")
			}
		})
	}
}

func TestAuthoringArchivePGAuthoringLockBlocksArchiveCommand(t *testing.T) {
	f := newPromptFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if e = projectAuthoringAuthority(ctx, tx, f.scope); e != nil {
		t.Fatal(e)
	}
	var writerPID int
	if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&writerPID); e != nil {
		t.Fatal(e)
	}
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT revision FROM projects WHERE id=$1`, f.project.ID).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "project.archive", SchemaVersion: 1, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, ExpectedRevisions: map[string]int64{f.project.ID: revision}, Payload: marshal(map[string]any{"archived": true})})
		done <- e
	}()
	blocked := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock')`, writerPID).Scan(&blocked); e != nil {
			t.Fatal(e)
		}
		if blocked {
			break
		}
		select {
		case e := <-done:
			t.Fatal("archive bypassed authoring lock", e)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if !blocked {
		t.Fatal("archive did not wait for active authoring transaction")
	}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_memories(id,workspace_id,project_id,actor_id,kind,predicate,value,source,status) VALUES($1,$2,$3,$4,'preference','tone','归档前提交','test','confirmed')`, uuid.NewString(), f.p.WorkspaceID, f.project.ID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal("archive never completed", ctx.Err())
	}
	items, e := f.a.Repo.Memories(ctx, f.p.WorkspaceID, f.project.ID, true)
	if e != nil || len(items) != 1 {
		t.Fatal(fmt.Sprintf("pre-archive commit/history missing: %v", e))
	}
}
