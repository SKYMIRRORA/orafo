package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func TestDramaStoryContextPGLegacyAndProfessionalActualFrozenReads(t *testing.T) {
	a, store, principal, project, _ := productionFixture(t)
	ctx := context.Background()
	blocks, scenes := directorSourceTestBlocks()
	target, script, revision := directorSourceTestEntity(t, store, principal, project, "script", blocks, scenes)
	c, err := store.StoryState(ctx, principal, project.ID, project.BranchID, script)
	if err != nil {
		t.Fatal(err)
	}
	b := c.Document.Blocks[1]
	anchor := domain.ScriptAnchor{SourceScriptID: script, SourceBranchID: project.BranchID, BlockSHA256: domain.ScriptHash(b.Text), BlockID: b.ID, BlockContentRevision: b.ContentRevision, ScriptRevision: c.Revision, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
	state := domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: uuid.NewString(), Claim: "来客收到信封", Evidence: []domain.ScriptAnchor{anchor}}}, Knowledge: []domain.StoryKnowledge{}, Obligations: []domain.StoryObligation{}}
	command := domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "script.story-state.save", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{script: c.Revision}, Payload: marshal(domain.Row{"id": script, "state": state})}
	if _, err = store.Execute(ctx, principal, command); err != nil {
		t.Fatal(err)
	}
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	tx, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, sources, err := dramaSourceResourcesTx(ctx, tx, scope, target, revision)
	if err != nil {
		t.Fatal(err)
	}
	var fixed dramaBlockRead
	if err = json.Unmarshal(sources[0].Data, &fixed); err != nil || fixed.StoryStateContext == nil || fixed.StoryStateContext.Checks.Facts[0].State != "current" {
		t.Fatal("story metadata absent from fixed native input", fixed, err)
	}
	if err = drama.ValidateResult("drama.script.revision.read", sources[0].Data); err != nil {
		t.Fatal("native schema rejected story source", err)
	}
	run, binding := dramaRuntimeFixture()
	binding.Resources = sources
	read, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-source"}, "actual-story-read", nil)
	if err != nil || read.StoryStateContext == nil || !strings.Contains(read.StoryStateContext.StateJSON, state.Facts[0].Claim) || read.Coverage.ReadReceiptID == "source-read" {
		t.Fatal("actual native tool did not return fixed facts and issued receipt", read, err)
	}
	if err = drama.ValidateResult("drama.script.revision.read", marshal(read)); err != nil {
		t.Fatal(err)
	}
	render, err := compileDramaAgentPrompt(run, binding, nil)
	if err != nil || !strings.Contains(render.Messages[0].Content, "editorial facts") {
		t.Fatal("native runtime omitted editorial boundaries", err)
	}
	_, professional, err := dramaTaskSourceResourcesTx(ctx, tx, scope, target, revision, "professional.episode_writer")
	if err != nil {
		t.Fatal(err)
	}
	var source map[string]json.RawMessage
	if json.Unmarshal(professional[0].Data, &source) != nil || len(source["storyStateContext"]) == 0 || !strings.Contains(string(source["scriptDocumentJson"]), "storyState") {
		t.Fatal("professional input did not retain full story metadata", string(professional[0].Data))
	}
	// Editing after freeze does not retroactively refresh this source or its
	// anchor check. The next freeze must get the changed document and checks.
	old := string(sources[0].Data)
	if _, err = tx.Exec(ctx, `UPDATE script_documents SET document=jsonb_set(document,'{blocks,1,text}','"她没有递出信封。"'),revision=revision+1 WHERE id=$1`, script); err != nil {
		t.Fatal(err)
	}
	_, next, err := dramaSourceResourcesTx(ctx, tx, scope, target, revision)
	if err != nil {
		t.Fatal(err)
	}
	var changed dramaBlockRead
	if json.Unmarshal(next[0].Data, &changed) != nil || changed.StoryStateContext.Checks.Facts[0].State != "needs_review" || next[0].Digest == sources[0].Digest || string(sources[0].Data) != old {
		t.Fatal("source change refreshed old fact or kept current checks")
	}
	if counts := directorSourceTestCounts(t, a); counts[0] != 0 || counts[1] != 0 {
		t.Fatal("read created execution", counts)
	}
}

func TestDramaStoryContextOldRunsStayUnchangedAndInvalidMetadataFailsClosed(t *testing.T) {
	_, old := dramaRuntimeFixture()
	if dramaStoryContextInstructions(old) != "" {
		t.Fatal("old run gained context instructions")
	}
	if v, err := dramaStoryContextFor(domain.ScriptDocument{}, "", ""); err != nil || v != nil {
		t.Fatal("legacy source gained metadata", err)
	}
	if _, err := dramaStoryContextFor(domain.ScriptDocument{StoryState: &domain.StoryState{SchemaVersion: 99}}, uuid.NewString(), uuid.NewString()); err == nil {
		t.Fatal("invalid story source accepted")
	}
}
