package data

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"orafo/internal/domain"
)

func knowledgeFixtureInput() KnowledgeMemeInput {
	now := time.Now().UTC()
	return KnowledgeMemeInput{ID: domain.ID(), Title: "验收夹具：误会反转", Summary: "仅用于自动化测试", ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano), ExpiresAt: now.Add(23 * time.Hour).Format(time.RFC3339Nano), Tags: []string{"测试"}, Mechanism: "信息差让角色做出相反判断", Characters: []string{"谨慎的主角", "误会主角的同事"}, Uses: []string{"先让观众看到关键证据，再让角色误会"}, Pitfalls: []string{"避免仅靠热词而没有人物动机"}, Sources: []MemeSource{{Title: "自动化测试原件", URL: "https://example.com/knowledge-test-fixture"}}}
}

func TestKnowledgeMemeLifecyclePermissionsAndExpiry(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	in := knowledgeFixtureInput()
	created, e := s.ImportKnowledgeMeme(ctx, p, in)
	if e != nil || created.Status != "candidate" || created.Revision != 1 || created.VerifiedAt != "" {
		t.Fatal(created, e)
	}
	replay, e := s.ImportKnowledgeMeme(ctx, p, in)
	if e != nil || replay.ID != created.ID {
		t.Fatal(replay, e)
	}
	changed := in
	changed.Title = "different"
	if _, e = s.ImportKnowledgeMeme(ctx, p, changed); errorCode(e) != "revision_conflict" {
		t.Fatal("conflicting stable ID accepted", e)
	}
	verified, e := s.PatchKnowledgeMeme(ctx, p, in.ID, 1, "verified", nil)
	if e != nil || verified.Status != "verified" || verified.Revision != 2 || verified.VerifiedAt == "" || verified.Sources[0].CheckedAt != verified.VerifiedAt {
		t.Fatal(verified, e)
	}
	if _, e = s.PatchKnowledgeMeme(ctx, p, in.ID, 1, "archived", nil); errorCode(e) != "revision_conflict" {
		t.Fatal("CAS failed", e)
	}
	past := time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano)
	if _, e = s.Pool.Exec(ctx, `UPDATE knowledge_memes SET document=jsonb_set(document,'{expiresAt}',to_jsonb($3::text)) WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, in.ID, past); e != nil {
		t.Fatal(e)
	}
	expired, e := s.KnowledgeMeme(ctx, p, in.ID)
	if e != nil || expired.Status != "expired" {
		t.Fatal(expired, e)
	}
	archived, e := s.PatchKnowledgeMeme(ctx, p, in.ID, 2, "archived", nil)
	if e != nil || archived.Status != "archived" {
		t.Fatal(archived, e)
	}
	if _, e = s.PatchKnowledgeMeme(ctx, p, in.ID, 3, "verified", nil); errorCode(e) != "invalid_argument" {
		t.Fatal("expired archived entry was verified", e)
	}
	other := p
	other.WorkspaceID = domain.ID()
	if _, e = s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'isolated')`, other.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), other.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.KnowledgeMeme(ctx, other, in.ID); errorCode(e) != "not_found" {
		t.Fatal("cross-workspace read", e)
	}
	readOnly := p
	readOnly.TokenScope = "read"
	if _, e = s.ImportKnowledgeMeme(ctx, readOnly, knowledgeFixtureInput()); errorCode(e) != "forbidden" {
		t.Fatal("read token wrote", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ImportKnowledgeMeme(ctx, p, knowledgeFixtureInput()); errorCode(e) != "forbidden" {
		t.Fatal("cached owner bypassed demotion", e)
	}
}

func TestKnowledgeRefreshLeaseFailureAndReviewedEntryPreservation(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	in := knowledgeFixtureInput()
	in.Sources[0].CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	lease, claimed, e := s.BeginMemeRefresh(ctx, p)
	if e != nil || !claimed {
		t.Fatal(lease, claimed, e)
	}
	if _, claimed, e = s.BeginMemeRefresh(ctx, p); e != nil || claimed {
		t.Fatal("concurrent refresh claimed", claimed, e)
	}
	feeds := []MemeFeedStatus{{ID: "test-source", Title: "测试源", URL: "https://example.com", LastSuccessAt: in.ObservedAt, Freshness: "current"}}
	if e = s.FinishMemeRefresh(ctx, p, lease, []KnowledgeMemeInput{in}, feeds); e != nil {
		t.Fatal(e)
	}
	verified, e := s.PatchKnowledgeMeme(ctx, p, in.ID, 1, "verified", nil)
	if e != nil {
		t.Fatal(e)
	}
	state, e := s.KnowledgeMemes(ctx, p, "", "", "")
	if e != nil || state.Automation.Enabled || state.Refresh.State != "completed" {
		t.Fatal(state, e)
	}
	oldSuccess := state.Refresh.LastSuccessAt
	if _, claimed, e = s.BeginMemeRefresh(ctx, p); e != nil || claimed {
		t.Fatal("one-minute throttle failed", claimed, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE knowledge_meme_refresh SET state=jsonb_set(state,'{lastAttemptAt}',to_jsonb($2::text)) WHERE workspace_id=$1`, p.WorkspaceID, time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano)); e != nil {
		t.Fatal(e)
	}
	lease, claimed, e = s.BeginMemeRefresh(ctx, p)
	if e != nil || !claimed {
		t.Fatal(claimed, e)
	}
	if e = s.FinishMemeRefresh(ctx, p, lease, nil, []MemeFeedStatus{{ID: "test-source", LastError: "failed", LastSuccessAt: feeds[0].LastSuccessAt, Freshness: "unavailable"}}); e != nil {
		t.Fatal(e)
	}
	state, e = s.KnowledgeMemes(ctx, p, "", "", "")
	if e != nil || state.Refresh.State != "failed" || state.Refresh.LastSuccessAt != oldSuccess {
		t.Fatal("failure renewed success", state, e)
	}
	got, e := s.KnowledgeMeme(ctx, p, in.ID)
	if e != nil || got.VerifiedAt != verified.VerifiedAt || got.ExpiresAt != verified.ExpiresAt || got.Revision != verified.Revision {
		t.Fatal("failure changed evidence", got, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE knowledge_meme_refresh SET state=jsonb_set(state,'{lastAttemptAt}',to_jsonb($2::text)) WHERE workspace_id=$1`, p.WorkspaceID, time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano)); e != nil {
		t.Fatal(e)
	}
	lease, claimed, e = s.BeginMemeRefresh(ctx, p)
	if e != nil || !claimed {
		t.Fatal(claimed, e)
	}
	reobserved := in
	reobserved.ID = domain.ID()
	reobserved.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
	reobserved.ExpiresAt = time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339Nano)
	if e = s.FinishMemeRefresh(ctx, p, lease, []KnowledgeMemeInput{reobserved}, feeds); e != nil {
		t.Fatal(e)
	}
	got, e = s.KnowledgeMeme(ctx, p, in.ID)
	if e != nil || got.VerifiedAt != verified.VerifiedAt || got.ExpiresAt != verified.ExpiresAt || got.ObservedAt != verified.ObservedAt || got.Revision != verified.Revision {
		t.Fatal("reobservation renewed a reviewed entry", got, e)
	}
	if e = s.SetMemeAutomation(ctx, p, true); e != nil {
		t.Fatal(e)
	}
	due, e := s.DueMemeWorkspaces(ctx)
	if e != nil || len(due) != 1 {
		t.Fatal(due, e)
	}
	if e = s.SetMemeAutomation(ctx, p, false); e != nil {
		t.Fatal(e)
	}
	due, e = s.DueMemeWorkspaces(ctx)
	if e != nil || len(due) != 0 {
		t.Fatal(due, e)
	}
}

func TestKnowledgeSearchFiltersBeforeLimitAndCandidateNeedsCreativeReview(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	in := knowledgeFixtureInput()
	created, e := s.ImportKnowledgeMeme(ctx, p, in)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.PatchKnowledgeMeme(ctx, p, in.ID, 1, "verified", nil); e != nil {
		t.Fatal(e)
	}
	bulk := knowledgeFixtureInput()
	bulk.Title = "新候选"
	bulk.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
	bulk.Mechanism = ""
	bulk.Uses = []string{}
	bulk.Pitfalls = []string{}
	raw, _ := json.Marshal(KnowledgeMeme{KnowledgeMemeInput: bulk, Status: "candidate", Revision: 1})
	if _, e = s.Pool.Exec(ctx, `INSERT INTO knowledge_memes(workspace_id,id,author_id,origin_key,request_digest,document) SELECT $1,md5(n::text)::uuid,$2,'bulk:'||n,'test',jsonb_set($3::jsonb,'{id}',to_jsonb(md5(n::text)::uuid::text)) FROM generate_series(1,510) n`, p.WorkspaceID, p.UserID, raw); e != nil {
		t.Fatal(e)
	}
	all, e := s.KnowledgeMemes(ctx, p, "", "", "")
	if e != nil || len(all.Items) != 500 || !all.Truncated {
		t.Fatal(len(all.Items), all.Truncated, e)
	}
	selected, e := s.KnowledgeMemes(ctx, p, in.Title, "verified", "")
	if e != nil || len(selected.Items) != 1 || selected.Items[0].ID != created.ID || selected.Truncated {
		t.Fatal("old verified item hidden by new leads", selected, e)
	}
	selected, e = s.KnowledgeMemes(ctx, p, "信息差 同事", "verified", "")
	if e != nil || len(selected.Items) != 1 || selected.Items[0].ID != created.ID {
		t.Fatal("multi-term character search did not match", selected, e)
	}
	noReview := bulk
	noReview.ID = domain.ID()
	candidate, e := s.ImportKnowledgeMeme(ctx, p, noReview)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.PatchKnowledgeMeme(ctx, p, candidate.ID, 1, "verified", nil); errorCode(e) != "invalid_argument" {
		t.Fatal("rank candidate auto-verifiable without creative review", e)
	}
}

func TestKnowledgeRepeatedCandidateKeepsFirstObservationAndCanBeReviewed(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	in := knowledgeFixtureInput()
	created, e := s.ImportKnowledgeMeme(ctx, p, in)
	if e != nil {
		t.Fatal(e)
	}
	first := time.Now().UTC().Add(-10 * 24 * time.Hour).Format(time.RFC3339Nano)
	last := time.Now().UTC().Format(time.RFC3339Nano)
	if _, e = s.Pool.Exec(ctx, `UPDATE knowledge_memes SET document=jsonb_set(jsonb_set(document,'{observedAt}',to_jsonb($3::text)),'{lastObservedAt}',to_jsonb($4::text)) WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, created.ID, first, last); e != nil {
		t.Fatal(e)
	}
	in.ObservedAt = first
	reviewed, e := s.PatchKnowledgeMeme(ctx, p, in.ID, 1, "verified", &in)
	if e != nil || reviewed.ObservedAt != first || reviewed.LastObservedAt != last || reviewed.Status != "verified" {
		t.Fatal("long-running lead cannot be reviewed or first-seen was changed", reviewed, e)
	}
}
