package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type storyPGFixture struct {
	store   *Store
	actor   Principal
	project domain.Project
	ctx     context.Context
	request domain.StoryOutlineRequest
	source  StoryOutlineResolvedProposal
}

func storyPG(t *testing.T) storyPGFixture {
	t.Helper()
	s, p, project := fixture(t)
	ctx := context.Background()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	brief, e := ReadStoryOutlineBriefTx(ctx, tx, p, project.ID, project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	input := domain.StoryOutlineInput{SchemaVersion: 1, RunID: domain.ID(), SessionID: domain.ID(), BranchID: project.BranchID, Idea: "一个修钟人用旧钟等女儿回家。", BriefID: brief.BriefID, BriefRevision: brief.Revision, BriefDigest: BriefInputDigest(brief), ReadReferences: []string{}, Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 2000, MaxDurationSeconds: 120}}
	digest, e := domain.StoryOutlineInputDigest(input)
	if e != nil {
		t.Fatal(e)
	}
	suggestion := domain.StoryOutlineSuggestion{SchemaVersion: 1, Title: "钟声", Synopsis: "修钟人等待归家的女儿。", Scenes: []domain.StoryOutlineScene{{LocalKey: "s1", Heading: "内景 修钟铺 黄昏", ActionKey: "a1", Action: "他举起旧表。门铃响了。🕰️"}, {LocalKey: "s2", Heading: "外景 街角 夜晚", ActionKey: "a2", Action: "女儿在街角停下。"}}, Shots: []domain.StoryOutlineShot{{LocalKey: "k1", SceneKey: "s1", SourceKey: "a1", Title: "旧表", Description: "特写指针与老人双手", DurationSeconds: 4}, {LocalKey: "k2", SceneKey: "s2", SourceKey: "a2", Title: "归人", Description: "女儿走向门口", DurationSeconds: 6}}, Assumptions: []string{"女儿多年未归是创作假设"}}
	source := StoryOutlineResolvedProposal{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, Input: input, Proposal: domain.StoryOutlineProposal{SchemaVersion: 1, ID: domain.ID(), RunID: input.RunID, InputDigest: digest, Suggestion: suggestion}}
	// The transaction tests use a durable SQL fixture behind the same typed
	// resolver. Harness/provider admission is tested separately, never mocked as paid success.
	if _, e = s.Pool.Exec(ctx, `CREATE TABLE test_story_sources(id uuid PRIMARY KEY,scope jsonb NOT NULL)`); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO test_story_sources VALUES($1,$2)`, source.Proposal.ID, asRow(source)); e != nil {
		t.Fatal(e)
	}
	resolver := func(ctx context.Context, tx pgx.Tx, actor Principal, project, branch string, ref StoryOutlineProposalRef) (StoryOutlineResolvedProposal, error) {
		var raw []byte
		var out StoryOutlineResolvedProposal
		e := tx.QueryRow(ctx, `SELECT scope FROM test_story_sources WHERE id=$1`, ref.ProposalID).Scan(&raw)
		if e != nil {
			return out, e
		}
		e = json.Unmarshal(raw, &out)
		return out, e
	}
	r := domain.StoryOutlineRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: project.BranchID, Proposal: StoryOutlineProposalRef{RunID: input.RunID, ProposalID: source.Proposal.ID}, Draft: domain.StoryOutlineDraft{Revision: 1, Suggestion: suggestion, SelectedSceneKeys: []string{"s1"}, SelectedShotKeys: []string{"k1"}}}
	return storyPGFixture{s, p, project, WithStoryOutlineProposalResolver(ctx, resolver), r, source}
}
func (f storyPGFixture) snapshot(t *testing.T) domain.Snapshot {
	t.Helper()
	s, e := f.store.SnapshotBranch(f.ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func (f storyPGFixture) command(t *testing.T) (domain.Command, domain.StoryOutlinePreview) {
	t.Helper()
	p, e := f.store.PreviewStoryOutline(f.ctx, f.actor, f.project.ID, f.request)
	if e != nil {
		t.Fatal(e)
	}
	c := envelope(f.actor, f.project, domain.StoryOutlineApply, domain.Row{"request": f.request, "plan": p.Plan}, nil, p.ExpectedRevisions)
	c.CommandID = f.request.CommandID
	c.Scope = p.CommandScope
	return c, p
}
func (f storyPGFixture) undo(t *testing.T, original string) (domain.Command, domain.StoryOutlineUndoPreview) {
	t.Helper()
	r := domain.StoryOutlineUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: original}
	p, e := f.store.PreviewStoryOutlineUndo(f.ctx, f.actor, f.project.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	c := envelope(f.actor, f.project, domain.StoryOutlineUndo, domain.Row{"plan": p.Plan}, nil, p.ExpectedRevisions)
	c.CommandID = r.CommandID
	c.Scope = p.CommandScope
	return c, p
}

func TestStoryOutlinePGAtomicSubsetReplayReceiptAndUndo(t *testing.T) {
	f := storyPG(t)
	before := f.snapshot(t)
	c, p := f.command(t)
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("preview wrote business facts")
	}
	if _, e := f.store.RequiredEditLeases(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("lease trial persisted business")
	}
	result, e := f.store.Execute(f.ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	after := f.snapshot(t)
	if len(after.Entities) != len(before.Entities)+2 || len(after.BoardItems) != len(before.BoardItems)+2 || len(after.Scripts) != len(before.Scripts)+1 {
		t.Fatalf("wrong atomic object counts %d/%d/%d", len(after.Entities), len(after.BoardItems), len(after.Scripts))
	}
	if len(after.Takes) != len(before.Takes) || len(after.Assets) != len(before.Assets) || len(after.Clips) != len(before.Clips) || len(after.Captions) != len(before.Captions) {
		t.Fatal("created fabricated media")
	}
	if len(p.Plan.Document.Scenes) != 1 || len(p.Plan.Document.Proposals) != 1 || p.Plan.Document.Proposals[0].State != "applied" || len(p.Plan.Document.Confirmations) != 0 {
		t.Fatal("selection/coverage semantics")
	}
	for _, r := range p.Plan.Document.Requirements {
		if r.Anchor.SourceScriptID != p.Plan.ScriptDocumentID || !domain.ScriptAnchorCurrent(p.Plan.Document, r.Anchor) {
			t.Fatal("bad original-source anchor")
		}
	}
	var revCount int
	if e = f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM script_revisions WHERE script_id=$1 AND command_id=$2`, p.Plan.ScriptDocumentID, c.CommandID).Scan(&revCount); e != nil || revCount != 1 {
		t.Fatal("missing immutable script revision", e)
	}
	if v, e := f.store.Execute(context.Background(), f.actor, c); e != nil || !v.Replayed || v.CommandID != result.CommandID {
		t.Fatal("replay must precede resolver availability", e)
	}
	r, e := f.store.StoryOutlineCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil || r.State != "accepted" || r.Request.Type != domain.StoryOutlineApply || !sameTextRevisionJSON(r.Request.Payload, c.Payload) || len(r.Request.EditLeases) != 0 {
		t.Fatal("full semantic receipt", e)
	}
	if _, e = f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": c.CommandID}, c.Scope.EntityIDs, nil)); errorCode(e) != "story_outline_undo_required" {
		t.Fatal("generic bypass", e)
	}
	u, _ := f.undo(t, c.CommandID)
	if _, e = f.store.Execute(f.ctx, f.actor, u); e != nil {
		t.Fatal(e)
	}
	end := f.snapshot(t)
	if len(end.Entities) != len(before.Entities) || len(end.Scripts) != len(before.Scripts) || len(end.BoardItems) != len(before.BoardItems) {
		t.Fatal("undo left partial objects")
	}
	if !reflect.DeepEqual(before.Assets, end.Assets) || !reflect.DeepEqual(before.Takes, end.Takes) || !reflect.DeepEqual(before.Clips, end.Clips) {
		t.Fatal("undo touched original media")
	}
	r, e = f.store.StoryOutlineCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil || r.UndoneBy == nil || *r.UndoneBy != u.CommandID {
		t.Fatal("missing undo linkage", e)
	}
	if v, e := f.store.Execute(f.ctx, f.actor, u); e != nil || !v.Replayed {
		t.Fatal("undo replay", e)
	}
}
func TestStoryOutlinePGFaultRollsBackWholeGroupUnknown(t *testing.T) {
	f := storyPG(t)
	c, _ := f.command(t)
	before := f.snapshot(t)
	_, e := f.store.Pool.Exec(f.ctx, `CREATE FUNCTION test_story_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected after entities and items'; END $$; CREATE TRIGGER test_story_fail BEFORE INSERT ON script_documents FOR EACH ROW EXECUTE FUNCTION test_story_fail()`)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Execute(f.ctx, f.actor, c); e == nil || errorCode(e) == "story_outline_rejected" {
		t.Fatal("unknown DB failure became rejection", e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("partial script/shot persisted")
	}
	var n int
	f.store.Pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM commands WHERE id=$1)+(SELECT count(*) FROM text_revision_admissions WHERE id=$1)+(SELECT count(*) FROM entity_revisions WHERE command_id=$1)`, c.CommandID).Scan(&n)
	if n != 0 {
		t.Fatal("failed transaction leaked command/revision/admission")
	}
	if _, e = f.store.Pool.Exec(f.ctx, `DROP TRIGGER test_story_fail ON script_documents`); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal("same original retry failed", e)
	}
}
func TestStoryOutlinePGStaleDurableRejectionAndIdentity(t *testing.T) {
	f := storyPG(t)
	c, _ := f.command(t)
	if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "project.update", domain.Row{"name": "later title"}, nil, map[string]int64{f.project.ID: f.snapshot(t).Project.Revision})); e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	if _, e := f.store.RequiredEditLeases(f.ctx, f.actor, c); errorCode(e) != "story_outline_changed" {
		t.Fatal("trial stale", e)
	}
	var n int
	f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, c.CommandID).Scan(&n)
	if n != 0 {
		t.Fatal("trial persisted rejection")
	}
	for i := 0; i < 2; i++ {
		if _, e := f.store.Execute(f.ctx, f.actor, c); errorCode(e) != "story_outline_rejected" {
			t.Fatal("not durable", e)
		}
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("rejected apply changed objects")
	}
	if _, e := f.store.StoryOutlineCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID); errorCode(e) != "story_outline_rejected" {
		t.Fatal("GET durable rejection", e)
	}
	c.CorrelationID = domain.ID()
	if _, e := f.store.Execute(f.ctx, f.actor, c); errorCode(e) != "idempotency_conflict" {
		t.Fatal("altered identity", e)
	}
}
func TestStoryOutlinePGConcurrentOneCommand(t *testing.T) {
	f := storyPG(t)
	c, _ := f.command(t)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	results := make(chan domain.Result, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); r, e := f.store.Execute(f.ctx, f.actor, c); errs <- e; results <- r }()
	}
	wg.Wait()
	close(errs)
	close(results)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	replays := 0
	for r := range results {
		if r.Replayed {
			replays++
		}
	}
	if replays != 1 {
		t.Fatal("concurrency replay count", replays)
	}
	snap := f.snapshot(t)
	if len(snap.Entities) != 2 || len(snap.Scripts) != 1 {
		t.Fatal("duplicate groups")
	}
}
func TestStoryOutlinePGRejectForgedPlanAndScope(t *testing.T) {
	for _, name := range []string{"plan-content", "scope", "expected", "actor", "run", "brief"} {
		t.Run(name, func(t *testing.T) {
			f := storyPG(t)
			c, p := f.command(t)
			switch name {
			case "plan-content":
				p.Plan.Entities[1].Title = "injected"
				c.Payload, _ = json.Marshal(domain.StoryOutlineApplyPayload{Request: f.request, Plan: p.Plan})
			case "scope":
				c.Scope.EntityIDs = c.Scope.EntityIDs[:1]
			case "expected":
				c.ExpectedRevisions = map[string]int64{}
			default:
				source := f.source
				if name == "actor" {
					source.ActorID = domain.ID()
				}
				if name == "run" {
					source.Input.RunID = domain.ID()
				}
				if name == "brief" {
					source.Input.BriefDigest = Hash("changed")
				}
				if _, e := f.store.Pool.Exec(f.ctx, `UPDATE test_story_sources SET scope=$2 WHERE id=$1`, source.Proposal.ID, asRow(source)); e != nil {
					t.Fatal(e)
				}
			}
			before := f.snapshot(t)
			if _, e := f.store.Execute(f.ctx, f.actor, c); errorCode(e) != "story_outline_rejected" {
				t.Fatal("forged input accepted", e)
			}
			if !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Fatal("forged plan partial write")
			}
		})
	}
}
func TestStoryOutlinePGMissingCapabilityRemainsUnknown(t *testing.T) {
	f := storyPG(t)
	c, _ := f.command(t)
	if _, e := f.store.Execute(context.Background(), f.actor, c); errorCode(e) != "capability_unavailable" {
		t.Fatal(e)
	}
	ctx := WithStoryOutlineProposalResolver(context.Background(), func(context.Context, pgx.Tx, Principal, string, string, StoryOutlineProposalRef) (StoryOutlineResolvedProposal, error) {
		return StoryOutlineResolvedProposal{}, errors.New("source read unavailable")
	})
	if _, e := f.store.Execute(ctx, f.actor, c); e == nil || errorCode(e) == "story_outline_rejected" {
		t.Fatal(e)
	}
	var n int
	f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, c.CommandID).Scan(&n)
	if n != 0 {
		t.Fatal("transient persisted")
	}
}
func TestStoryOutlinePGUndoProtectsLaterEditAndReference(t *testing.T) {
	for _, name := range []string{"edit-aba", "new-relation", "reference-aba", "stale-undo"} {
		t.Run(name, func(t *testing.T) {
			f := storyPG(t)
			c, p := f.command(t)
			if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
				t.Fatal(e)
			}
			shot := p.Plan.Entities[1]
			var undo domain.Command
			if name == "stale-undo" {
				undo, _ = f.undo(t, c.CommandID)
			}
			if name == "edit-aba" {
				for i, title := range []string{"changed", shot.Title} {
					if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "entity.update", domain.Row{"id": shot.ID, "title": title}, []string{shot.ID}, map[string]int64{shot.ID: int64(i + 1)})); e != nil {
						t.Fatal(e)
					}
				}
			} else if name == "stale-undo" {
				if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "project.update", domain.Row{"name": "new project title"}, nil, map[string]int64{f.project.ID: f.snapshot(t).Project.Revision})); e != nil {
					t.Fatal(e)
				}
			} else {
				rel := domain.ID()
				if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "relation.create", domain.Row{"id": rel, "sourceId": p.Plan.ScriptEntityID, "targetId": shot.ID, "type": "reference"}, c.Scope.EntityIDs, nil)); e != nil {
					t.Fatal(e)
				}
				if name == "reference-aba" {
					if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "relation.delete", domain.Row{"id": rel}, c.Scope.EntityIDs, map[string]int64{rel: 1})); e != nil {
						t.Fatal(e)
					}
				}
			}
			before := f.snapshot(t)
			if name == "stale-undo" {
				if _, e := f.store.Execute(f.ctx, f.actor, undo); errorCode(e) != "story_outline_rejected" {
					t.Fatal(e)
				}
			} else {
				if _, e := f.store.PreviewStoryOutlineUndo(f.ctx, f.actor, f.project.ID, domain.StoryOutlineUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: c.CommandID}); errorCode(e) != "undo_conflict" {
					t.Fatal(e)
				}
			}
			if !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Fatal("undo conflict deleted newer work")
			}
		})
	}
}

func TestStoryOutlinePGPreservesExistingScriptAndOtherBranch(t *testing.T) {
	f := storyPG(t)
	oldEntity, oldDocument, block := domain.ID(), domain.ID(), domain.ID()
	if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "entity.create", domain.Row{"id": oldEntity, "type": "script", "title": "旧稿保留", "content": "原有剧本"}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "script.initialize", domain.Row{"id": oldDocument, "entityId": oldEntity, "blocks": []domain.ScriptBlock{{ID: block, Kind: "raw", Text: "原有剧本", ContentRevision: 1}}, "scenes": []domain.ScriptScene{}}, []string{oldEntity}, map[string]int64{oldEntity: 1})); e != nil {
		t.Fatal(e)
	}
	otherBefore, _ := forkFixture(t, f.store, f.actor, f.project)
	otherID := otherBefore.Project.BranchID
	before := f.snapshot(t)
	c, p := f.command(t)
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	after := f.snapshot(t)
	find := func(rows []domain.Row, id string) domain.Row {
		for _, r := range rows {
			if domain.String(r, "id") == id {
				return r
			}
		}
		return nil
	}
	if !reflect.DeepEqual(find(before.Entities, oldEntity), find(after.Entities, oldEntity)) || !reflect.DeepEqual(find(before.Scripts, oldDocument), find(after.Scripts, oldDocument)) {
		t.Fatal("existing script overwritten")
	}
	if p.Plan.ScriptEntityID == oldEntity || p.Plan.ScriptDocumentID == oldDocument {
		t.Fatal("reused old script identity")
	}
	u, _ := f.undo(t, c.CommandID)
	if _, e := f.store.Execute(f.ctx, f.actor, u); e != nil {
		t.Fatal(e)
	}
	end := f.snapshot(t)
	if !reflect.DeepEqual(before.Entities, end.Entities) || !reflect.DeepEqual(before.Scripts, end.Scripts) || !reflect.DeepEqual(before.BoardItems, end.BoardItems) {
		t.Fatal("undo changed old branch content")
	}
	otherAfter, e := f.store.SnapshotBranch(f.ctx, f.actor, f.project.ID, otherID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(otherBefore.Entities, otherAfter.Entities) || !reflect.DeepEqual(otherBefore.Scripts, otherAfter.Scripts) || !reflect.DeepEqual(otherBefore.BoardItems, otherAfter.BoardItems) {
		t.Fatal("other branch content changed")
	}
}

func TestStoryOutlinePGIdentityUnavailableAcrossResourceKinds(t *testing.T) {
	f := storyPG(t)
	c, p := f.command(t)
	// Initial SQL collision fixture: a track already owns the generated document
	// UUID. No product command or automatic retry can treat it as a new identity.
	_, e := f.store.Pool.Exec(f.ctx, `INSERT INTO tracks(id,workspace_id,project_id,branch_id,timeline_id,name,kind) VALUES($1,$2,$3,$4,$5,'collision fixture','video')`, p.Plan.ScriptDocumentID, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, f.project.TimelineID)
	if e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	if _, e = f.store.Execute(f.ctx, f.actor, c); errorCode(e) != "story_outline_rejected" {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("identity conflict wrote partial group")
	}
	_, e = f.store.StoryOutlineCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	var de *domain.Error
	if !errors.As(e, &de) {
		t.Fatal(e)
	}
	admission := de.Details.(domain.Row)["storyOutlineAdmission"].(TextRevisionRejectedReceipt)
	if admission.Code != "story_outline_output_conflict" {
		t.Fatal("wrong conflict", admission.Code)
	}
}

func TestStoryOutlinePGReceiptRequiresActorMembershipAndBranch(t *testing.T) {
	f := storyPG(t)
	c, _ := f.command(t)
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	other := f.actor
	other.UserID = domain.ID()
	if _, e := f.store.StoryOutlineCommandReceipt(f.ctx, other, f.project.ID, f.project.BranchID, c.CommandID); errorCode(e) != "not_found" {
		t.Fatal("other actor content", e)
	}
	if _, e := f.store.StoryOutlineCommandReceipt(f.ctx, f.actor, f.project.ID, domain.ID(), c.CommandID); errorCode(e) != "not_found" {
		t.Fatal("other branch content", e)
	}
	if _, e := f.store.Pool.Exec(f.ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	viewer := f.actor
	viewer.Role = "viewer"
	if r, e := f.store.StoryOutlineCommandReceipt(f.ctx, viewer, f.project.ID, f.project.BranchID, c.CommandID); e != nil || r.State != "accepted" {
		t.Fatal("viewer original receipt", e)
	}
	if _, e := f.store.Execute(f.ctx, f.actor, c); errorCode(e) != "forbidden" {
		t.Fatal("stale cached role replay authorization", e)
	}
	if _, e := f.store.Pool.Exec(f.ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.StoryOutlineCommandReceipt(f.ctx, viewer, f.project.ID, f.project.BranchID, c.CommandID); errorCode(e) != "not_found" {
		t.Fatal("revoked read leaked", e)
	}
}

func TestStoryOutlinePGIncompleteStoredReceiptRemainsUnknown(t *testing.T) {
	for _, field := range []string{"request", "result"} {
		t.Run(field, func(t *testing.T) {
			f := storyPG(t)
			c, _ := f.command(t)
			if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
				t.Fatal(e)
			}
			var e error
			if field == "request" {
				_, e = f.store.Pool.Exec(f.ctx, `UPDATE commands SET semantic_request=jsonb_set(semantic_request,'{correlationId}','"corrupted"') WHERE id=$1`, c.CommandID)
			} else {
				_, e = f.store.Pool.Exec(f.ctx, `UPDATE commands SET result=jsonb_set(result,'{commandId}',to_jsonb($2::text)) WHERE id=$1`, c.CommandID, domain.ID())
			}
			if e != nil {
				t.Fatal(e)
			}
			if _, e = f.store.StoryOutlineCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID); errorCode(e) != "story_outline_receipt_unavailable" {
				t.Fatal("corrupt receipt falsely terminal", e)
			}
		})
	}
}

func TestStoryOutlinePGUndoProtectsPendingRunRevisionMap(t *testing.T) {
	f := storyPG(t)
	c, p := f.command(t)
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	// Explicit SQL fixture: a pending production Run has already frozen the new
	// shot in a revision map, whose reference is a JSON object key rather than value.
	input := domain.Row{"inputRevisions": domain.Row{p.Plan.Entities[1].ID: 1}}
	_, e := f.store.Pool.Exec(f.ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, domain.ID(), f.actor.WorkspaceID, f.project.ID, f.actor.UserID, domain.ID(), input)
	if e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	if _, e = f.store.PreviewStoryOutlineUndo(f.ctx, f.actor, f.project.ID, domain.StoryOutlineUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: c.CommandID}); errorCode(e) != "undo_conflict" {
		t.Fatal("pending frozen reference ignored", e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("pending run guard mutated story")
	}
}
