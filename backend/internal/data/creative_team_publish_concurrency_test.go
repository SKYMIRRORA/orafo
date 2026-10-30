package data

import (
	"context"
	"sync"
	"testing"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

// The member-workbench publish chain linearizes at the activation row lock:
// any number of concurrent guard→activate commands against the same frozen
// revision must produce exactly one activation, and every loser must observe a
// revision conflict instead of a lost update or a second pointer.
func TestConcurrentActivateLinearizesSinglePointer(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	d := creativeTeamTestDefinition(t, "episode_writer")
	saved := creativeTeamTestSave(t, s, p, d, 0)
	creativeTeamTestAction(t, s, p, saved.Ref, "validate", 0)
	if stage := creativeTeamTestAction(t, s, p, saved.Ref, "stage", 0); stage.State != "staged" {
		t.Fatalf("not staged: %+v", stage)
	}

	const workers = 8
	var wg sync.WaitGroup
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, d.PersonaID, creativeteam.ActionInput{CommandID: domain.ID(), Action: "activate", Revision: saved.Ref.Revision, Digest: saved.Ref.Digest, ExpectedActivationRevision: 0})
			results <- e
		}()
	}
	wg.Wait()
	close(results)

	successes, conflicts, other := 0, 0, 0
	for e := range results {
		switch {
		case e == nil:
			successes++
		case errorCode(e) == "revision_conflict":
			conflicts++
		default:
			other++
			t.Logf("unexpected error: %v", e)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent activate must linearize to exactly one winner, got %d (conflicts %d, other %d)", successes, conflicts, other)
	}
	if other != 0 {
		t.Fatalf("%d unexpected error kinds", other)
	}

	view, e := s.CreativeTeamDocuments(ctx, p, creativeteam.DefinitionKind, d.PersonaID, "", 20)
	if e != nil {
		t.Fatal(e)
	}
	if view.ActivationRevision != 1 || view.ActiveRef == nil || view.ActiveRef.Revision != saved.Ref.Revision || !view.Enabled {
		t.Fatalf("final activation pointer diverged: %+v", view)
	}
}

// Concurrent activate and disable are serialized by the same row lock: the
// final state must be one of the two linearized outcomes, never a mixed or
// regressed activation revision.
func TestConcurrentActivateDisableSerializes(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	d := creativeTeamTestDefinition(t, "script_reviewer")
	saved := creativeTeamTestSave(t, s, p, d, 0)
	creativeTeamTestAction(t, s, p, saved.Ref, "validate", 0)
	if stage := creativeTeamTestAction(t, s, p, saved.Ref, "stage", 0); stage.State != "staged" {
		t.Fatalf("not staged: %+v", stage)
	}

	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(slot int, activate bool) {
			defer wg.Done()
			action, control := "disable", int64(1)
			if activate {
				action, control = "activate", 0
			}
			_, e := s.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, d.PersonaID, creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest, ExpectedActivationRevision: control})
			errs[slot] = e
		}(i, i%2 == 0)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil && errorCode(e) != "revision_conflict" {
			t.Fatalf("unexpected error kind: %v", e)
		}
	}

	view, e := s.CreativeTeamDocuments(ctx, p, creativeteam.DefinitionKind, d.PersonaID, "", 20)
	if e != nil {
		t.Fatal(e)
	}
	if view.ActivationRevision == 1 && !view.Enabled {
		t.Fatalf("enabled=false while activation revision stays 1: %+v", view)
	}
	if view.ActivationRevision != 1 && view.ActivationRevision != 2 {
		t.Fatalf("activation revision regressed or skipped: %+v", view)
	}
	if view.Enabled && view.ActivationRevision != 1 {
		t.Fatalf("enabled with non-1 activation revision: %+v", view)
	}
	if view.ActiveRef == nil && view.Enabled {
		t.Fatalf("enabled without an active pointer: %+v", view)
	}
}
