package data

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"orafo/internal/domain"
)

func TestPersonalAgentContextTxSingleConnection(t *testing.T) {
	s, p, project := fixture(t)
	memory, e := s.CreatePersonalMemory(context.Background(), p, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "单连接个人偏好"})
	if e != nil {
		t.Fatal(e)
	}
	cfg := s.Pool.Config()
	cfg.MaxConns = 1
	cfg.MinConns = 0
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tx, e := pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if e = LockPersonalAgentContextTx(ctx, tx, p); e != nil {
		t.Fatal(e)
	}
	// The transaction already holds the only pool connection. A nested Begin or
	// pool query would time out here even for a single admission.
	limited := &Store{Pool: pool}
	material, e := limited.PersonalAgentContextTx(ctx, tx, p, project.ID, nil)
	if e != nil || len(material.Memories) != 1 || material.Memories[0].ID != memory.ID || material.MemoryEpoch != 1 {
		t.Fatal("single-connection context read failed", material, e)
	}
	excluded, e := limited.PersonalAgentContextTx(ctx, tx, p, project.ID, []string{memory.ID})
	if e != nil || len(excluded.Memories) != 0 || excluded.MemoryEpoch != 1 {
		t.Fatal("transaction context lost exclusion/scope semantics", excluded, e)
	}
	if pool.Stat().AcquiredConns() != 1 {
		t.Fatal("context helper borrowed a second connection")
	}
}

func TestPersonalMemoriesLifecycleIsolationAndPrivacy(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	create := CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "默认竖屏，中文交流"}
	global, e := s.CreatePersonalMemory(ctx, p, create)
	if e != nil || global.Revision != 1 || global.Status != "active" {
		t.Fatal(global, e)
	}
	replay, e := s.CreatePersonalMemory(ctx, p, create)
	if e != nil || replay.ID != global.ID || replay.Revision != 1 {
		t.Fatal("replay duplicated", replay, e)
	}
	changed := create
	changed.Text = "different"
	if _, e = s.CreatePersonalMemory(ctx, p, changed); errorCode(e) != "revision_conflict" {
		t.Fatal("same message different content", e)
	}
	scoped, e := s.CreatePersonalMemory(ctx, p, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), ProjectID: project.ID, Text: "本项目自然光"})
	if e != nil {
		t.Fatal(e)
	}
	contextGlobal, e := s.PersonalAgentContext(ctx, p, "", nil)
	if e != nil || len(contextGlobal.Memories) != 1 || contextGlobal.Memories[0].ID != global.ID {
		t.Fatal("project content leaked globally", contextGlobal, e)
	}
	contextProject, e := s.PersonalAgentContext(ctx, p, project.ID, nil)
	if e != nil || len(contextProject.Memories) != 2 {
		t.Fatal(contextProject, e)
	}
	excluded, e := s.PersonalAgentContext(ctx, p, project.ID, []string{global.ID})
	if e != nil || len(excluded.Memories) != 1 || excluded.Memories[0].ID != scoped.ID {
		t.Fatal("per-turn exclusion", excluded, e)
	}
	wrongRevision := int64(2)
	if _, e = s.CreatePersonalMemory(ctx, p, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "旧审阅值", SupersedesID: global.ID, SupersedesRevision: &wrongRevision}); errorCode(e) != "revision_conflict" {
		t.Fatal("stale reviewed correction accepted", e)
	}
	corrected, e := s.CreatePersonalMemory(ctx, p, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "默认横屏，中文交流", SupersedesID: global.ID, SupersedesRevision: &global.Revision})
	if e != nil || corrected.SupersedesID != global.ID {
		t.Fatal(corrected, e)
	}
	contextGlobal, e = s.PersonalAgentContext(ctx, p, "", nil)
	if e != nil || len(contextGlobal.Memories) != 1 || contextGlobal.Memories[0].ID != corrected.ID {
		t.Fatal("old correction remained active", contextGlobal, e)
	}
	if _, e = s.CreatePersonalMemory(ctx, p, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "并行旧更正", SupersedesID: global.ID}); errorCode(e) != "revision_conflict" {
		t.Fatal("superseded memory accepted another active correction", e)
	}
	reactivate := "active"
	if _, e = s.UpdatePersonalMemory(ctx, p, global.ID, PatchPersonalMemory{MessageID: domain.ID(), ExpectedRevision: 2, Status: &reactivate}); errorCode(e) != "revision_conflict" {
		t.Fatal("old superseded value reactivated over active correction", e)
	}
	text := "默认方形，中文交流"
	patch := PatchPersonalMemory{MessageID: domain.ID(), ExpectedRevision: 1, Text: &text}
	edited, e := s.UpdatePersonalMemory(ctx, p, corrected.ID, patch)
	if e != nil || edited.Revision != 2 {
		t.Fatal(edited, e)
	}
	if _, e = s.UpdatePersonalMemory(ctx, p, corrected.ID, PatchPersonalMemory{MessageID: domain.ID(), ExpectedRevision: 1, Text: &text}); errorCode(e) != "revision_conflict" {
		t.Fatal("stale update accepted", e)
	}
	forget := DeletePersonalMemory{MessageID: domain.ID(), ExpectedRevision: edited.Revision}
	deleted, e := s.DeletePersonalMemory(ctx, p, edited.ID, forget)
	if e != nil || deleted.Text != "" || deleted.Status != "deleted" {
		t.Fatal(deleted, e)
	}
	replay, e = s.UpdatePersonalMemory(ctx, p, edited.ID, patch)
	if e != nil || replay.Text != "" || replay.Status != "deleted" {
		t.Fatal("idempotent replay resurrected secret", replay, e)
	}
	active := "active"
	if _, e = s.UpdatePersonalMemory(ctx, p, edited.ID, PatchPersonalMemory{MessageID: domain.ID(), ExpectedRevision: deleted.Revision, Status: &active}); errorCode(e) != "not_found" {
		t.Fatal("deleted value reactivated", e)
	}
	contextGlobal, e = s.PersonalAgentContext(ctx, p, "", nil)
	if e != nil || len(contextGlobal.Memories) != 0 || contextGlobal.MemoryEpoch == 0 {
		t.Fatal("forgotten memory compiled", contextGlobal, e)
	}
	rows, e := s.Pool.Query(ctx, `SELECT request_digest FROM personal_agent_mutations WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	for rows.Next() {
		var digest string
		if e = rows.Scan(&digest); e != nil || len(digest) != 64 {
			t.Fatal(digest, e)
		}
	}
	rows.Close()
	profile, e := s.SavePersonalProfile(ctx, p, PatchPersonalProfile{MessageID: domain.ID(), ExpectedRevision: 0, Name: "我的助手", Instructions: "先简要说明"})
	if e != nil || profile.Revision != 1 {
		t.Fatal(profile, e)
	}
	if _, e = s.UpdatePersonalMemory(ctx, p, scoped.ID, PatchPersonalMemory{MessageID: domain.ID(), ExpectedRevision: 1, Status: &active}); e != nil {
		t.Fatal("profile change conflicted with memory revision", e)
	}
	other := Principal{UserID: domain.ID(), WorkspaceID: p.WorkspaceID, Role: "viewer"}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'memory-other','test-hash')`, other.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), other.WorkspaceID, other.UserID); e != nil {
		t.Fatal(e)
	}
	own, e := s.PersonalMemories(ctx, other, "", false, false)
	if e != nil || len(own) != 0 {
		t.Fatal("private memory leaked", own, e)
	}
	if _, e = s.DeletePersonalMemory(ctx, other, scoped.ID, DeletePersonalMemory{MessageID: domain.ID(), ExpectedRevision: 2}); errorCode(e) != "not_found" {
		t.Fatal("other user deleted memory", e)
	}
	viewerProfile, e := s.SavePersonalProfile(ctx, other, PatchPersonalProfile{MessageID: domain.ID(), ExpectedRevision: 0, Name: "查看者", Instructions: ""})
	if e != nil || viewerProfile.Name != "查看者" {
		t.Fatal(viewerProfile, e)
	}
	workspace := domain.ID()
	if _, e = s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'private-memory-isolation')`, workspace); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), workspace, p.UserID); e != nil {
		t.Fatal(e)
	}
	foreign := p
	foreign.WorkspaceID = workspace
	isolated, e := s.PersonalAgentContext(ctx, foreign, "", nil)
	if e != nil || len(isolated.Memories) != 0 || isolated.Profile.Revision != 0 {
		t.Fatal("same person other workspace leaked", isolated, e)
	}
	if _, e = s.CreatePersonalMemory(ctx, foreign, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), ProjectID: project.ID, Text: "foreign"}); errorCode(e) != "not_found" {
		t.Fatal("cross-workspace scope accepted", e)
	}
	readonly := p
	readonly.TokenScope = "read"
	if _, e = s.CreatePersonalMemory(ctx, readonly, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "no"}); errorCode(e) != "forbidden" {
		t.Fatal("read token wrote memory", e)
	}
	if _, e = s.CreatePersonalMemory(ctx, p, CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "no", ProjectID: domain.ID()}); errorCode(e) != "not_found" {
		t.Fatal("unknown project allowed", e)
	}
	if _, e = s.SavePersonalAgent(ctx, p, DefaultPersonalAgent()); errorCode(e) != "forbidden" {
		t.Fatal("legacy execution facts writable", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.PersonalAgentContext(ctx, p, "", nil); errorCode(e) != "forbidden" {
		t.Fatal("disabled identity read memory", e)
	}
}

func TestPersonalMemoriesConcurrentFirstWriteAndMigration(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, e := s.SavePersonalProfile(ctx, p, PatchPersonalProfile{MessageID: domain.ID(), ExpectedRevision: 0, Name: "小拍", Instructions: ""})
			results <- e
		}()
	}
	close(start)
	passed, conflicts := 0, 0
	for i := 0; i < 2; i++ {
		e := <-results
		if e == nil {
			passed++
		} else if errorCode(e) == "revision_conflict" {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if passed != 1 || conflicts != 1 {
		t.Fatal(passed, conflicts)
	}
	// Re-run only the new migration over a real legacy row to prove data moves
	// once and the old JSON no longer retains a forgotten preference.
	if _, e := s.Pool.Exec(ctx, `DROP TABLE personal_agent_mutations,personal_agent_memories,personal_agent_profiles`); e != nil {
		t.Fatal(e)
	}
	legacy := personalAgentFixtureState()
	legacy.Profile = PersonalAgentProfile{Name: "旧助手", Instructions: "旧偏好"}
	legacy.Revision = 4
	raw, _ := json.Marshal(legacy)
	if _, e := s.Pool.Exec(ctx, `INSERT INTO personal_agents(workspace_id,user_id,revision,state) VALUES($1,$2,4,$3)`, p.WorkspaceID, p.UserID, raw); e != nil {
		t.Fatal(e)
	}
	migration, e := os.ReadFile(filepath.Join("..", "..", "migrations", "084_personal_memories.sql"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, string(migration)); e != nil {
		t.Fatal(e)
	}
	profile, e := s.PersonalProfile(ctx, p)
	if e != nil || profile.Name != "旧助手" || profile.Revision != 4 {
		t.Fatal(profile, e)
	}
	memories, e := s.PersonalMemories(ctx, p, "", false, false)
	if e != nil || len(memories) != 1 || memories[0].Text != legacy.Memories[0].Text {
		t.Fatal(memories, e)
	}
	if _, e = s.DeletePersonalMemory(ctx, p, memories[0].ID, DeletePersonalMemory{MessageID: domain.ID(), ExpectedRevision: 1}); e != nil {
		t.Fatal(e)
	}
	var persisted string
	if e = s.Pool.QueryRow(ctx, `SELECT state::text FROM personal_agents WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID).Scan(&persisted); e != nil || strings.Contains(persisted, legacy.Memories[0].Text) || strings.Contains(persisted, "旧偏好") {
		t.Fatal("old JSON retained authoring copy", persisted, e)
	}
	bridged, e := s.PersonalAgent(ctx, p)
	if e != nil || len(bridged.Memories) != 0 || len(bridged.Tasks) != 1 || bridged.Profile.Name != "旧助手" {
		t.Fatal("legacy read lost data or revived memory", bridged, e)
	}
}
