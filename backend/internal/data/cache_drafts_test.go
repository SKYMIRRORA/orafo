package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
)

func draftInput(bootstrap CacheBootstrap, scope DraftScope, text string) SaveUserDraftInput {
	return SaveUserDraftInput{AuthorityID: bootstrap.AuthorityID, DataEpoch: bootstrap.DataEpoch, RequestID: domain.ID(), ExpectedRevision: "0", DeviceID: domain.ID(), Scope: scope, Text: text, Classification: "user_input"}
}
func TestCacheDraftValidation(t *testing.T) {
	good := draftInput(CacheBootstrap{AuthorityID: domain.ID(), DataEpoch: "1"}, DraftScope{Kind: "personal"}, "  原话\n尾部  ")
	if err := validateSaveUserDraft(&good); err != nil || good.Text != "  原话\n尾部  " || good.SourceRefs == nil {
		t.Fatal(good, err)
	}
	empty := good
	empty.Text = ""
	if err := validateSaveUserDraft(&empty); err != nil {
		t.Fatal("explicit clear rejected", err)
	}
	for _, change := range []func(*SaveUserDraftInput){
		func(v *SaveUserDraftInput) { v.RequestID = strings.ToUpper(v.RequestID) }, func(v *SaveUserDraftInput) { v.AuthorityID = "00000000-0000-0000-0000-000000000000" }, func(v *SaveUserDraftInput) { v.ExpectedRevision = "01" }, func(v *SaveUserDraftInput) { v.ExpectedRevision = "-1" }, func(v *SaveUserDraftInput) { v.DataEpoch = "0" }, func(v *SaveUserDraftInput) { v.Scope.Kind = "message" }, func(v *SaveUserDraftInput) { v.Scope.ProjectID = domain.ID() }, func(v *SaveUserDraftInput) {
			v.Scope = DraftScope{Kind: "node", ProjectID: domain.ID(), BranchID: domain.ID()}
		}, func(v *SaveUserDraftInput) { v.Text = "\x00" }, func(v *SaveUserDraftInput) { v.Text = string([]byte{0xff}) }, func(v *SaveUserDraftInput) { v.Text = strings.Repeat("😀", 32001) }, func(v *SaveUserDraftInput) { v.Classification = "export_approved" }, func(v *SaveUserDraftInput) { v.SourceRefs = []DraftSourceRef{{Kind: "document", ID: domain.ID()}} },
	} {
		next := good
		change(&next)
		if err := validateSaveUserDraft(&next); errorCode(err) != "invalid_argument" {
			t.Fatal("invalid accepted", err)
		}
	}
	maximum := good
	maximum.Text = strings.Repeat("😀", 32000)
	if err := validateSaveUserDraft(&maximum); err != nil {
		t.Fatal("valid scalar bound rejected", err)
	}
}

func TestCacheDraftPGCASOriginalReceiptAndConcurrentSaves(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	boot, err := s.CacheBootstrap(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.CacheBootstrap(ctx, p)
	if err != nil || boot.AuthorityID != again.AuthorityID || boot.DataEpoch != "1" || boot.ActorID != p.UserID || boot.SchemaVersion != 1 {
		t.Fatal(boot, again, err)
	}
	scope := DraftScope{Kind: "personal"}
	first := draftInput(boot, scope, "  保留空白\n😀  ")
	missing, err := s.UserDraft(ctx, p, boot.AuthorityID, boot.DataEpoch, scope)
	if err != nil || missing != nil {
		t.Fatal(missing, err)
	}
	original, err := s.SaveUserDraft(ctx, p, first)
	if err != nil || original.Revision != "1" || original.Text != first.Text {
		t.Fatal(original, err)
	}
	second := first
	second.RequestID = domain.ID()
	second.ExpectedRevision = "1"
	second.Text = "另一个设备的新稿"
	latest, err := s.SaveUserDraft(ctx, p, second)
	if err != nil || latest.Revision != "2" || latest.ID != original.ID {
		t.Fatal(latest, err)
	}
	replay, err := s.SaveUserDraft(ctx, p, first)
	if err != nil || !reflect.DeepEqual(replay, original) {
		t.Fatal("same-request replay lost original receipt", replay, original, err)
	}
	receipt, err := s.UserDraftRequest(ctx, p, boot.AuthorityID, boot.DataEpoch, first.RequestID)
	if err != nil || !reflect.DeepEqual(receipt, original) {
		t.Fatal(receipt, err)
	}
	current, err := s.UserDraft(ctx, p, boot.AuthorityID, boot.DataEpoch, scope)
	if err != nil || !reflect.DeepEqual(current, latest) {
		t.Fatal("replay overwrote current", current, err)
	}
	changed := first
	changed.Text = "不准复用请求号"
	if _, err = s.SaveUserDraft(ctx, p, changed); errorCode(err) != "idempotency_conflict" {
		t.Fatal(err)
	}
	stale := first
	stale.RequestID = domain.ID()
	if _, err = s.SaveUserDraft(ctx, p, stale); errorCode(err) != "draft_revision_conflict" {
		t.Fatal(err)
	}
	var requests int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM user_draft_requests`).Scan(&requests); err != nil || requests != 2 {
		t.Fatal("rejected requests committed", requests, err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for n := range 2 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			<-start
			in := second
			in.RequestID = domain.ID()
			in.ExpectedRevision = "2"
			in.Text = []string{"设备甲", "设备乙"}[n]
			_, e := s.SaveUserDraft(ctx, p, in)
			results <- e
		}(n)
	}
	close(start)
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errorCode(e) == "draft_revision_conflict" {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal(success, conflict)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE cache_authority SET data_epoch=data_epoch+1`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UserDraft(ctx, p, boot.AuthorityID, boot.DataEpoch, scope); errorCode(err) != "cache_authority_changed" {
		t.Fatal("old epoch read", err)
	}
	if _, err = s.SaveUserDraft(ctx, p, first); errorCode(err) != "cache_authority_changed" {
		t.Fatal("old epoch replay", err)
	}
	if _, err = s.UserDraftRequest(ctx, p, boot.AuthorityID, boot.DataEpoch, first.RequestID); errorCode(err) != "cache_authority_changed" {
		t.Fatal("old epoch receipt", err)
	}
	newBoot, err := s.CacheBootstrap(ctx, p)
	if err != nil || newBoot.DataEpoch != "2" {
		t.Fatal(newBoot, err)
	}
	isolated, err := s.UserDraft(ctx, p, newBoot.AuthorityID, newBoot.DataEpoch, scope)
	if err != nil || isolated != nil {
		t.Fatal("restored namespace reused old drafts", isolated, err)
	}
}

func TestCacheDraftPGAuthorScopeRemovedTargetAndRevocation(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	target := createEntity(t, s, p, project)
	boot, err := s.CacheBootstrap(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	thread, personal := domain.ID(), domain.ID()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO node_conversations(id,workspace_id,actor_id,project_id,branch_id,target_object_id,target_title,target_kind) VALUES($1,$2,$3,$4,$5,$6,'原节点','note')`, thread, p.WorkspaceID, p.UserID, project.ID, project.BranchID, target); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO personal_agent_conversations(id,workspace_id,actor_id,title) VALUES($1,$2,$3,'本人原话题')`, personal, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	scope := DraftScope{Kind: "node", ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, ThreadID: thread}
	in := draftInput(boot, scope, "节点私有未发送输入")
	saved, err := s.SaveUserDraft(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	home := draftInput(boot, DraftScope{Kind: "personal", ThreadID: personal}, "个人稿")
	if _, err = s.SaveUserDraft(ctx, p, home); err != nil {
		t.Fatal(err)
	}
	unbound := draftInput(boot, DraftScope{Kind: "node", ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target}, "尚未建话题的节点稿")
	if _, err = s.SaveUserDraft(ctx, p, unbound); err != nil {
		t.Fatal(err)
	}
	other := p
	other.UserID = domain.ID()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'other-cache-owner','not-a-login')`, other.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), p.WorkspaceID, other.UserID); err != nil {
		t.Fatal(err)
	}
	ownBoot, err := s.CacheBootstrap(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UserDraft(ctx, other, ownBoot.AuthorityID, ownBoot.DataEpoch, scope); errorCode(err) != "not_found" {
		t.Fatal("other actor read thread", err)
	}
	if _, err = s.UserDraftRequest(ctx, other, ownBoot.AuthorityID, ownBoot.DataEpoch, in.RequestID); errorCode(err) != "not_found" {
		t.Fatal("other actor got receipt", err)
	}
	otherScope := home.Scope
	if _, err = s.UserDraft(ctx, other, ownBoot.AuthorityID, ownBoot.DataEpoch, otherScope); errorCode(err) != "not_found" {
		t.Fatal("other actor read personal", err)
	}
	foreign := p
	foreign.WorkspaceID = domain.ID()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other-cache-workspace')`, foreign.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), foreign.WorkspaceID, foreign.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UserDraft(ctx, foreign, boot.AuthorityID, boot.DataEpoch, scope); errorCode(err) != "not_found" {
		t.Fatal("same actor read other workspace node draft", err)
	}
	if _, err = s.UserDraft(ctx, foreign, boot.AuthorityID, boot.DataEpoch, home.Scope); errorCode(err) != "not_found" {
		t.Fatal("same actor read other workspace personal thread", err)
	}
	if _, err = s.UserDraftRequest(ctx, foreign, boot.AuthorityID, boot.DataEpoch, in.RequestID); errorCode(err) != "not_found" {
		t.Fatal("same actor read other workspace receipt", err)
	}
	sameTarget := scope
	sameTarget.ThreadID = ""
	notTheirDraft, err := s.UserDraft(ctx, other, ownBoot.AuthorityID, ownBoot.DataEpoch, sameTarget)
	if err != nil || notTheirDraft != nil {
		t.Fatal("unbound draft leaked", notTheirDraft, err)
	}
	wrongScope := scope
	wrongScope.BranchID = domain.ID()
	if _, err = s.UserDraft(ctx, p, boot.AuthorityID, boot.DataEpoch, wrongScope); errorCode(err) != "not_found" {
		t.Fatal(err)
	}
	readonly := p
	readonly.TokenScope = "read"
	if _, err = s.SaveUserDraft(ctx, readonly, in); errorCode(err) != "forbidden" {
		t.Fatal("read token saved", err)
	}
	if _, err = s.Pool.Exec(ctx, `DELETE FROM board_items WHERE entity_id=$1`, target); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `DELETE FROM creative_entities WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	removed, err := s.UserDraft(ctx, p, boot.AuthorityID, boot.DataEpoch, scope)
	if err != nil || removed.ID != saved.ID || removed.Text != saved.Text {
		t.Fatal("removed source lost owned draft", removed, err)
	}
	if replay, err := s.SaveUserDraft(ctx, p, unbound); err != nil || replay.Text != unbound.Text {
		t.Fatal("accepted save could not recover after target removal", replay, err)
	}
	if receipt, err := s.UserDraftRequest(ctx, p, boot.AuthorityID, boot.DataEpoch, unbound.RequestID); err != nil || receipt.Text != unbound.Text {
		t.Fatal("removed target lost original save receipt", receipt, err)
	}
	newWrite := unbound
	newWrite.RequestID, newWrite.ExpectedRevision = domain.ID(), "1"
	if _, err := s.SaveUserDraft(ctx, p, newWrite); errorCode(err) != "not_found" {
		t.Fatal("new unbound write accepted after target removal", err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	revised, err := s.CacheBootstrap(ctx, p)
	if err != nil || revised.AccessEpoch == boot.AccessEpoch {
		t.Fatal("membership change missing", revised, err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CacheBootstrap(ctx, p); errorCode(err) != "forbidden" {
		t.Fatal(err)
	}
	if _, err = s.UserDraftRequest(ctx, p, boot.AuthorityID, boot.DataEpoch, in.RequestID); errorCode(err) != "forbidden" {
		t.Fatal("revoked receipt leaked", err)
	}
	if _, err = s.SaveUserDraft(ctx, p, in); errorCode(err) != "forbidden" {
		t.Fatal("revoked replay leaked", err)
	}
	var runs, outbox int
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox)`).Scan(&runs, &outbox); err != nil || runs != 0 || outbox != 0 {
		t.Fatal("drafts dispatched", runs, outbox, err)
	}
}

func TestCacheDraftPGExcludedFromProjectArchiveAndBranchCopy(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	target, thread := createEntity(t, s, p, project), domain.ID()
	const privateTitle = "private canonical conversation marker"
	const privateText = "private unsent draft marker\n  never project content  "
	if _, err := s.Pool.Exec(ctx, `INSERT INTO node_conversations(id,workspace_id,actor_id,project_id,branch_id,target_object_id,target_title,target_kind) VALUES($1,$2,$3,$4,$5,$6,$7,'note')`, thread, p.WorkspaceID, p.UserID, project.ID, project.BranchID, target, privateTitle); err != nil {
		t.Fatal(err)
	}
	boot, err := s.CacheBootstrap(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	in := draftInput(boot, DraftScope{Kind: "node", ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, ThreadID: thread}, privateText)
	if _, err := s.SaveUserDraft(ctx, p, in); err != nil {
		t.Fatal(err)
	}
	snapshot, audit, err := s.ArchiveSnapshot(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(domain.Row{"snapshot": snapshot, "audit": audit})
	if err != nil || strings.Contains(string(raw), privateTitle) || strings.Contains(string(raw), "private unsent draft marker") || strings.Contains(string(raw), thread) {
		t.Fatal("private canonical conversation or unsent draft entered project archive", err)
	}
	fork, _ := forkFixture(t, s, p, project)
	var copiedThreads, copiedDrafts int
	if err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM node_conversations WHERE project_id=$1 AND branch_id=$2),(SELECT count(*) FROM user_drafts WHERE scope->>'projectId'=$1::text AND scope->>'branchId'=$2::text)`, project.ID, fork.Project.BranchID).Scan(&copiedThreads, &copiedDrafts); err != nil || copiedThreads != 0 || copiedDrafts != 0 {
		t.Fatal("private conversation/draft copied into another branch", copiedThreads, copiedDrafts, err)
	}
}
