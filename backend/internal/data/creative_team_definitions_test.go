package data

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

func creativeTeamTestDefinition(t *testing.T, id string) creativeteam.Definition {
	t.Helper()
	p, ok := creativeteam.PersonaByID(id)
	if !ok {
		t.Fatal(id)
	}
	return p.Definition
}
func creativeTeamTestSave(t *testing.T, s *Store, p Principal, d creativeteam.Definition, expected int64) creativeteam.CommandReceipt {
	t.Helper()
	raw, _ := json.Marshal(d)
	r, e := s.SaveCreativeTeamDocument(context.Background(), p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: d.PersonaID, ExpectedRevision: expected, Document: raw})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func creativeTeamTestAction(t *testing.T, s *Store, p Principal, ref creativeteam.Ref, action string, control int64) creativeteam.CommandReceipt {
	t.Helper()
	r, e := s.ActCreativeTeamDocument(context.Background(), p, ref.Kind, ref.ID, creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: control})
	if e != nil {
		t.Fatal(action, e)
	}
	return r
}
func creativeTeamTestPublish(t *testing.T, s *Store, p Principal, d creativeteam.Definition, head, control int64) creativeteam.CommandReceipt {
	t.Helper()
	saved := creativeTeamTestSave(t, s, p, d, head)
	creativeTeamTestAction(t, s, p, saved.Ref, "validate", control)
	stage := creativeTeamTestAction(t, s, p, saved.Ref, "stage", control)
	if stage.State != "staged" {
		t.Fatalf("not staged: %+v", stage)
	}
	return creativeTeamTestAction(t, s, p, saved.Ref, "activate", control)
}
func creativeTeamTestResolve(t *testing.T, s *Store, p Principal) creativeteam.RuntimeBinding {
	t.Helper()
	tx, e := s.Pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	b, e := ResolveCreativeTeamRuntimeTx(context.Background(), tx, p.WorkspaceID, "episode_writer", "episode.draft")
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
	return b
}
func creativeTeamTestCheck(t *testing.T, s *Store, p Principal, b creativeteam.RuntimeBinding, verify bool) error {
	t.Helper()
	tx, e := s.Pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if verify {
		return VerifyCreativeTeamRuntimeTx(context.Background(), tx, p.WorkspaceID, "episode_writer", "episode.draft", b)
	}
	return CheckCreativeTeamRuntimeEnabledTx(context.Background(), tx, p.WorkspaceID, "episode_writer", b)
}

func TestCreativeTeamPGImmutableVersionLifecycleAndFrozenRuntime(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	legacy := creativeTeamTestResolve(t, s, p)
	if !legacy.Legacy || legacy.Definition != nil {
		t.Fatal("legacy prompt not preserved", legacy)
	}
	d := creativeTeamTestDefinition(t, "episode_writer")
	first := creativeTeamTestPublish(t, s, p, d, 0, 0)
	frozen := creativeTeamTestResolve(t, s, p)
	if frozen.Legacy || frozen.DefinitionRef == nil || *frozen.DefinitionRef != first.Ref || frozen.Definition.ProfessionalPrompt != d.ProfessionalPrompt {
		t.Fatal("published professional section not consumed", frozen)
	}
	if e := creativeTeamTestCheck(t, s, p, legacy, true); errorCode(e) != "revision_conflict" {
		t.Fatal("legacy admit ignored intervening first publish", e)
	}
	d.ProfessionalPrompt += "\n本修订强调动作反应与独特口吻。"
	second := creativeTeamTestPublish(t, s, p, d, 1, 1)
	latest := creativeTeamTestResolve(t, s, p)
	if *latest.DefinitionRef != second.Ref {
		t.Fatal("new prepare not on new config")
	}
	if e := creativeTeamTestCheck(t, s, p, frozen, true); errorCode(e) != "revision_conflict" {
		t.Fatal("old prepared admit silently changed version", e)
	}
	if e := creativeTeamTestCheck(t, s, p, frozen, false); e != nil {
		t.Fatal("new active pointer stopped original admitted version", e)
	}
	var original string
	if e := s.Pool.QueryRow(ctx, `SELECT document->>'professionalPrompt' FROM creative_team_revisions WHERE workspace_id=$1 AND kind='definition' AND key='episode_writer' AND revision=1`, p.WorkspaceID).Scan(&original); e != nil || original != frozen.Definition.ProfessionalPrompt {
		t.Fatal("immutable original changed", e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE creative_team_revisions SET document=document||'{"purpose":"changed"}'::jsonb WHERE workspace_id=$1`, p.WorkspaceID); e == nil {
		t.Fatal("database allowed body rewrite")
	}
	creativeTeamTestAction(t, s, p, first.Ref, "retire", 2)
	if e := creativeTeamTestCheck(t, s, p, frozen, false); errorCode(e) != "conflict" {
		t.Fatal("retired original still executable", e)
	}
	creativeTeamTestAction(t, s, p, second.Ref, "disable", 3)
	if e := creativeTeamTestCheck(t, s, p, latest, false); errorCode(e) != "conflict" {
		t.Fatal("explicit stop ignored", e)
	}
	if e := creativeTeamTestCheck(t, s, p, legacy, false); errorCode(e) != "conflict" {
		t.Fatal("legacy bypassed explicit role stop", e)
	}
}

func TestCreativeTeamPGReadsZeroWritesOriginalReceiptsAndHeadCAS(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, e := s.CreativeTeamCatalog(ctx, p); e != nil {
			t.Fatal(e)
		}
		view, e := s.CreativeTeamDocuments(ctx, p, creativeteam.DefinitionKind, "episode_writer", "", 20)
		if e != nil || view.HeadRevision != 0 || view.ActivationRevision != 0 || len(view.Versions) != 0 {
			t.Fatal(view, e)
		}
	}
	var n int
	if e := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM creative_team_documents)+(SELECT count(*) FROM creative_team_revisions)+(SELECT count(*) FROM creative_team_commands)`).Scan(&n); e != nil || n != 0 {
		t.Fatal("read seeded configuration", n, e)
	}
	d := creativeTeamTestDefinition(t, "episode_writer")
	raw, _ := json.Marshal(d)
	input := creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: d.PersonaID, ExpectedRevision: 0, Document: raw}
	first, e := s.SaveCreativeTeamDocument(ctx, p, input)
	if e != nil {
		t.Fatal(e)
	}
	creativeTeamTestSave(t, s, p, d, 1)
	replay, e := s.SaveCreativeTeamDocument(ctx, p, input)
	if e != nil || replay != first {
		t.Fatal("original command response was recomputed", replay, e)
	}
	got, e := s.CreativeTeamCommandReceipt(ctx, p, input.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	var receipt creativeteam.CommandReceipt
	json.Unmarshal(got, &receipt)
	if receipt.Ref != first.Ref || receipt.HeadRevision != 1 {
		t.Fatal("GET not original receipt", receipt)
	}
	d.Purpose += "本意图不同"
	input.Document, _ = json.Marshal(d)
	if _, e = s.SaveCreativeTeamDocument(ctx, p, input); errorCode(e) != "idempotency_conflict" {
		t.Fatal("same ID different intent accepted", e)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: d.PersonaID, ExpectedRevision: 2, Document: raw})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	success, conflict := 0, 0
	for err := range errs {
		if err == nil {
			success++
		} else if errorCode(err) == "revision_conflict" {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("head CAS", success, conflict)
	}
	view, e := s.CreativeTeamDocuments(ctx, p, creativeteam.DefinitionKind, d.PersonaID, "", 2)
	if e != nil || len(view.Versions) != 2 || view.Coverage != "partial" || view.NextCursor != "2" {
		t.Fatal("first page", view, e)
	}
	next, e := s.CreativeTeamDocuments(ctx, p, creativeteam.DefinitionKind, d.PersonaID, view.NextCursor, 2)
	if e != nil || len(next.Versions) != 1 || next.Versions[0].Revision != 1 || next.Coverage != "complete" {
		t.Fatal("next page", next, e)
	}
}

func TestCreativeTeamPGActionIdempotencyAndIndependentActivationCAS(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	d := creativeTeamTestDefinition(t, "episode_writer")
	first := creativeTeamTestSave(t, s, p, d, 0)
	second := creativeTeamTestSave(t, s, p, d, 1)
	for _, r := range []creativeteam.CommandReceipt{first, second} {
		creativeTeamTestAction(t, s, p, r.Ref, "validate", 0)
		creativeTeamTestAction(t, s, p, r.Ref, "stage", 0)
	}
	in := creativeteam.ActionInput{CommandID: domain.ID(), Action: "activate", Revision: 1, Digest: first.Ref.Digest, ExpectedActivationRevision: 0}
	one, e := s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, d.PersonaID, in)
	if e != nil {
		t.Fatal(e)
	}
	creativeTeamTestAction(t, s, p, second.Ref, "activate", 1)
	old, e := s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, d.PersonaID, in)
	if e != nil || old.ActivationRevision != one.ActivationRevision || old.Ref != one.Ref {
		t.Fatal("action replay recomputed active", old, e)
	}
	in.Action = "disable"
	if _, e = s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, d.PersonaID, in); errorCode(e) != "idempotency_conflict" {
		t.Fatal("same ID another action accepted", e)
	}
	if _, e = s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, d.PersonaID, creativeteam.ActionInput{CommandID: domain.ID(), Action: "disable", Revision: 2, Digest: second.Ref.Digest, ExpectedActivationRevision: 1}); errorCode(e) != "revision_conflict" {
		t.Fatal("stale activation CAS accepted", e)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, r := range []creativeteam.CommandReceipt{first, second} {
		wg.Add(1)
		go func(ref creativeteam.Ref) {
			defer wg.Done()
			_, err := s.ActCreativeTeamDocument(ctx, p, ref.Kind, ref.ID, creativeteam.ActionInput{CommandID: domain.ID(), Action: "activate", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 2})
			errs <- err
		}(r.Ref)
	}
	wg.Wait()
	close(errs)
	success, conflict := 0, 0
	for err := range errs {
		if err == nil {
			success++
		} else if errorCode(err) == "revision_conflict" {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("activation CAS", success, conflict)
	}
}

func TestCreativeTeamPGUnavailableDraftCannotStageOrActivate(t *testing.T) {
	s, p, _ := fixture(t)
	d := creativeTeamTestDefinition(t, "art")
	// Professional text planning is available for every persona; the original
	// media operation still cannot be enabled by storing a definition.
	d.OperationIDs = []string{"drama.art.propose_design"}
	saved := creativeTeamTestSave(t, s, p, d, 0)
	creativeTeamTestAction(t, s, p, saved.Ref, "validate", 0)
	stage := creativeTeamTestAction(t, s, p, saved.Ref, "stage", 0)
	if stage.State != "validated" || stage.Report == nil || !stage.Report.Valid || stage.Report.Executable {
		t.Fatal("draft acquired capability", stage)
	}
	_, e := s.ActCreativeTeamDocument(context.Background(), p, saved.Kind, saved.Key, creativeteam.ActionInput{CommandID: domain.ID(), Action: "activate", Revision: saved.Ref.Revision, Digest: saved.Ref.Digest, ExpectedActivationRevision: 0})
	if errorCode(e) != "conflict" {
		t.Fatal("unavailable activated", e)
	}
	d = creativeTeamTestDefinition(t, "episode_writer")
	d.OperationIDs = []string{}
	saved = creativeTeamTestSave(t, s, p, d, 0)
	creativeTeamTestAction(t, s, p, saved.Ref, "validate", 0)
	stage = creativeTeamTestAction(t, s, p, saved.Ref, "stage", 0)
	if stage.State == "staged" || stage.Report.Executable {
		t.Fatal("no required tools stage accepted", stage)
	}
}

func TestCreativeTeamPGRecipePinsIndependentDefinitionsAndStop(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	writer := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition(t, "episode_writer"), 0, 0)
	reviewer := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition(t, "script_reviewer"), 0, 0)
	r := creativeteam.Catalog().RecipeTemplates[0]
	r.Slots[0].DefinitionRef = writer.Ref
	r.Slots[1].DefinitionRef = reviewer.Ref
	raw, _ := json.Marshal(r)
	saved, e := s.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.RecipeKind, Key: r.WorkType, ExpectedRevision: 0, Document: raw})
	if e != nil {
		t.Fatal(e)
	}
	creativeTeamTestAction(t, s, p, saved.Ref, "validate", 0)
	creativeTeamTestAction(t, s, p, saved.Ref, "stage", 0)
	creativeTeamTestAction(t, s, p, saved.Ref, "activate", 0)
	frozen := creativeTeamTestResolve(t, s, p)
	if frozen.RecipeRef == nil || *frozen.RecipeRef != saved.Ref || frozen.SlotID != "episode_writer" || *frozen.DefinitionRef != writer.Ref {
		t.Fatal("recipe not consumed", frozen)
	}
	d := creativeTeamTestDefinition(t, "episode_writer")
	d.ProfessionalPrompt += "\n新修订不暗改旧配方。"
	creativeTeamTestPublish(t, s, p, d, 1, 1)
	again := creativeTeamTestResolve(t, s, p)
	if *again.DefinitionRef != writer.Ref {
		t.Fatal("definition publish silently changed fixed recipe", again)
	}
	if e = creativeTeamTestCheck(t, s, p, frozen, true); e != nil {
		t.Fatal("fixed recipe invalidated by unrelated definition active pointer", e)
	}
	creativeTeamTestAction(t, s, p, saved.Ref, "disable", 1)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = ResolveCreativeTeamRuntimeTx(ctx, tx, p.WorkspaceID, "episode_writer", "episode.draft"); errorCode(e) != "conflict" {
		t.Fatal("disabled recipe silently fell back to definition", e)
	}
	tx.Rollback(ctx)
	if e = creativeTeamTestCheck(t, s, p, frozen, false); errorCode(e) != "conflict" {
		t.Fatal("old recipe ignored explicit stop", e)
	}
	if e = creativeTeamTestCheck(t, s, p, creativeteam.RuntimeBinding{Legacy: true}, false); errorCode(e) != "conflict" {
		t.Fatal("legacy bypassed explicit recipe stop", e)
	}
}

func TestCreativeTeamPGOriginalReceiptRequiresCurrentActorMembership(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	saved := creativeTeamTestSave(t, s, p, creativeTeamTestDefinition(t, "episode_writer"), 0)
	other := p
	other.UserID = domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) SELECT $1::uuid,$3,password_hash FROM users WHERE id=$2`, other.UserID, p.UserID, "team-reviewer-"+other.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, domain.ID(), p.WorkspaceID, other.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.CreativeTeamCommandReceipt(ctx, other, saved.CommandID); errorCode(e) != "not_found" {
		t.Fatal("another developer read author original command", e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.CreativeTeamCommandReceipt(ctx, p, saved.CommandID); errorCode(e) != "forbidden" {
		t.Fatal("revoked actor could recover receipt", e)
	}
	if _, e := s.CreativeTeamCatalog(ctx, p); errorCode(e) != "forbidden" {
		t.Fatal("revoked actor could read catalog", e)
	}
	_, e := s.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: "episode_writer", ExpectedRevision: 1, Document: mustCreativeTeamJSON(creativeTeamTestDefinition(t, "episode_writer"))})
	if errorCode(e) != "forbidden" {
		t.Fatal("revoked actor wrote config", e)
	}
}
func mustCreativeTeamJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

func TestCreativeTeamPGControlLockCoversMissingLegacyHead(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = ResolveCreativeTeamRuntimeTx(ctx, tx, p.WorkspaceID, "episode_writer", "episode.draft"); e != nil {
		t.Fatal(e)
	}
	other, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer other.Rollback(ctx)
	var granted bool
	if e = other.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended('creative-team-control:'||$1,0))`, p.WorkspaceID).Scan(&granted); e != nil || granted {
		t.Fatal("missing head did not protect prepared legacy state", granted, e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e = other.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended('creative-team-control:'||$1,0))`, p.WorkspaceID).Scan(&granted); e != nil || !granted {
		t.Fatal("completed preparation retained control lock", granted, e)
	}
}

func TestCreativeTeamPGFixedRecipeReferencesCannotBorrowOtherWorkspace(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	r := creativeteam.Catalog().RecipeTemplates[0]
	foreign := p
	foreign.WorkspaceID = domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'foreign-team')`, foreign.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), foreign.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	foreignWriter := creativeTeamTestPublish(t, s, foreign, creativeTeamTestDefinition(t, "episode_writer"), 0, 0)
	foreignReviewer := creativeTeamTestPublish(t, s, foreign, creativeTeamTestDefinition(t, "script_reviewer"), 0, 0)
	r.Slots[0].DefinitionRef = foreignWriter.Ref
	r.Slots[1].DefinitionRef = foreignReviewer.Ref
	preview, e := s.CreativeTeamPreview(ctx, p, creativeteam.PreviewInput{Kind: creativeteam.RecipeKind, Key: r.WorkType, Document: mustCreativeTeamJSON(r)})
	if e != nil || preview.Report.Executable {
		t.Fatal("template acquired unsaved refs", preview, e)
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_team_commands WHERE workspace_id=$1`, p.WorkspaceID).Scan(&count); e != nil || count != 0 {
		t.Fatal("preview wrote command", count, e)
	}
	// No stored definition exists in this workspace. Catalog digests are only
	// templates, even when the exact same reviewed text is saved elsewhere.
	saved, e := s.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.RecipeKind, Key: r.WorkType, Document: mustCreativeTeamJSON(r)})
	if e != nil {
		t.Fatal(e)
	}
	validated := creativeTeamTestAction(t, s, p, saved.Ref, "validate", 0)
	if !validated.Report.Valid || validated.Report.Executable {
		t.Fatal(validated)
	}
	stage := creativeTeamTestAction(t, s, p, saved.Ref, "stage", 0)
	if stage.State == "staged" {
		t.Fatal("unsaved fixed definition reference staged", stage)
	}
}

func TestCreativeTeamPGConcurrentOriginalIDHasOneImmutableReceipt(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	d := creativeTeamTestDefinition(t, "episode_writer")
	in := creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: d.PersonaID, Document: mustCreativeTeamJSON(d)}
	var wg sync.WaitGroup
	results := make(chan creativeteam.CommandReceipt, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); r, e := s.SaveCreativeTeamDocument(ctx, p, in); results <- r; errs <- e }()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var ref *creativeteam.Ref
	for r := range results {
		if ref == nil {
			x := r.Ref
			ref = &x
		} else if *ref != r.Ref {
			t.Fatal("same ID minted another revision", r)
		}
	}
	var commands, revisions int
	if e := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM creative_team_commands WHERE id=$1),(SELECT count(*) FROM creative_team_revisions WHERE workspace_id=$2)`, in.CommandID, p.WorkspaceID).Scan(&commands, &revisions); e != nil || commands != 1 || revisions != 1 {
		t.Fatal("duplicate original command", commands, revisions, e)
	}
	creativeTeamTestAction(t, s, p, *ref, "validate", 0)
	creativeTeamTestAction(t, s, p, *ref, "stage", 0)
	action := creativeteam.ActionInput{CommandID: domain.ID(), Action: "activate", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 0}
	errs = make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.ActCreativeTeamDocument(ctx, p, ref.Kind, ref.ID, action)
			if e == nil && r.ActivationRevision != 1 {
				t.Errorf("original action advanced twice: %+v", r)
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	view, e := s.CreativeTeamDocuments(ctx, p, ref.Kind, ref.ID, "", 20)
	if e != nil || view.ActivationRevision != 1 || view.HeadRevision != 1 {
		t.Fatal("replayed action changed pointer", view, e)
	}
}
