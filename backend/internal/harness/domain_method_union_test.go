package harness

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func unionErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	var re *RuntimeError
	if !errors.As(err, &re) || re.Code != code {
		t.Fatalf("want reservation %s, got %v", code, err)
	}
}

// Both accepted and rejected receipts own the original identity across the
// two concrete profiles. The opposite request is structurally valid, so an
// incidental missing installation/source error cannot satisfy this assertion.
func TestDomainMethodUnionPGParentIdentityReservations(t *testing.T) {
	for _, accepted := range []bool{false, true} {
		name := "rejected"
		if accepted {
			name = "accepted"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			cf, ci := characterMethodPGFixture(t)
			sf, si := storyMethodPGFixture(t)
			cp, err := cf.a.Repo.PreviewCharacterMethodInvocation(ctx, cf.scope, ci, cf.a.Gateway)
			if err != nil {
				t.Fatal(err)
			}
			sp, err := sf.a.Repo.PreviewStoryMethodInvocation(ctx, sf.scope, si, sf.a.Gateway)
			if err != nil {
				t.Fatal(err)
			}
			cd, sd := cp.PlanDigest, sp.PlanDigest
			if !accepted {
				cd, sd = strings.Repeat("f", 64), strings.Repeat("f", 64)
			}
			cr, err := cf.a.Repo.CreateCharacterMethodInvocation(ctx, cf.scope, CreateCharacterMethodInvocationV1{Request: ci, ExpectedPlanDigest: cd}, cf.a.Gateway)
			if err != nil || cr.State != name {
				t.Fatal(cr.State, err)
			}
			sr, err := sf.a.Repo.CreateStoryMethodInvocation(ctx, sf.scope, CreateStoryMethodInvocationV1{Request: si, ExpectedPlanDigest: sd}, sf.a.Gateway)
			if err != nil || sr.State != name {
				t.Fatal(sr.State, err)
			}
			crossStory := si
			crossStory.InvocationID, crossStory.BranchID = ci.InvocationID, cf.scope.BranchID
			_, err = cf.a.Repo.CreateStoryMethodInvocation(ctx, cf.scope, CreateStoryMethodInvocationV1{Request: crossStory, ExpectedPlanDigest: sd}, cf.a.Gateway)
			unionErrorCode(t, err, "STORY_METHOD_ID_CONFLICT")
			crossCharacter := ci
			crossCharacter.InvocationID, crossCharacter.BranchID = si.InvocationID, sf.scope.BranchID
			crossCharacter.Input.Source.BranchID = sf.scope.BranchID
			_, err = sf.a.Repo.CreateCharacterMethodInvocation(ctx, sf.scope, CreateCharacterMethodInvocationV1{Request: crossCharacter, ExpectedPlanDigest: cd}, sf.a.Gateway)
			unionErrorCode(t, err, "CHARACTER_METHOD_ID_CONFLICT")
			cg, err := cf.a.Repo.CharacterMethodAdmission(ctx, cf.scope, ci.InvocationID)
			if err != nil || !reflect.DeepEqual(cg, cr) {
				t.Fatal("character original changed", err)
			}
			sg, err := sf.a.Repo.StoryMethodAdmission(ctx, sf.scope, si.InvocationID)
			if err != nil || !reflect.DeepEqual(sg, sr) {
				t.Fatal("story original changed", err)
			}
			for _, f := range []*promptFixture{cf, sf} {
				var count int
				if err = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM character_method_admissions)+(SELECT count(*) FROM story_method_invocation_admissions)`).Scan(&count); err != nil || count != 1 {
					t.Fatal("cross admission wrote a second receipt", count, err)
				}
				if f.calls.Load() != 0 {
					t.Fatal("reservation called provider")
				}
			}
		})
	}
}

func TestDomainMethodUnionPGStoryHistoryExcludesActualChild(t *testing.T) {
	f, in, request := storyDirectionReadyFixture(t)
	ctx := context.Background()
	methodHistoryCount(t, f, "test.story-short", 1)
	preview, err := f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
	if err != nil {
		t.Fatal(err)
	}
	create := CreateStoryMethodMediaV1{Request: request, ExpectedPreviewDigest: preview.Digest}
	receipt, err := f.svc.CreateStoryMethodMedia(ctx, f.scope, create)
	if err != nil || receipt.State != "applied" {
		t.Fatal(receipt, err)
	}
	// Model historical attribution on the actual admitted parent and real child.
	// No fake operation, candidate, provider response or accepted artifact exists.
	if _, err = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{skillRef}',to_jsonb($1::text))`, in.SkillRef); err != nil {
		t.Fatal(err)
	}
	methodHistoryCount(t, f, "test.story-short", 1)
	for i := 0; i < 2; i++ {
		if _, err = f.svc.CreateStoryMethodMedia(ctx, f.scope, create); err != nil {
			t.Fatal(err)
		}
	}
	methodHistoryCount(t, f, "test.story-short", 1)
	var count int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM story_method_operations WHERE run_id=$1`, preview.RunID).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if f.calls.Load() != 0 {
		t.Fatal("admission/history dispatched provider")
	}
}

func TestDomainMethodUnionRejectsMixedSelectorsBeforeLocks(t *testing.T) {
	ctx := context.Background()
	base := Run{ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, InvocationID: domain.ID(), OperationID: domain.ID(), ItemID: domain.ID(), Generation: 1, SourceDigest: strings.Repeat("a", 64)}}
	for _, kind := range []string{domain.CharacterMethodProfileV1, "story-short-v1"} {
		for _, variant := range []string{"missing", "mixed", "multiple-story"} {
			t.Run(kind+"/"+variant, func(t *testing.T) {
				run := base
				d := *base.ProductionDomain
				d.Kind = kind
				run.ProductionDomain = &d
				if variant == "mixed" {
					run.CharacterMethodMedia = &CharacterMethodMediaSelectionV1{}
					run.StoryMethodMedia = &StoryMethodMediaSelectionV1{}
				}
				if variant == "multiple-story" {
					run.StoryMethodMedia = &StoryMethodMediaSelectionV1{}
					run.StoryMethodSound = &StoryMethodSoundSelectionV1{}
				}
				unionErrorCode(t, lockProductionDomainAttempt(ctx, nil, run), "PRODUCTION_DOMAIN_UNVERIFIABLE")
			})
		}
	}
	unionErrorCode(t, lockProductionDomainCandidate(ctx, nil, base), "PRODUCTION_DOMAIN_UNVERIFIABLE")
}

func TestDomainMethodUnionPGMissingProfileCannotBecomeEmptySuccess(t *testing.T) {
	ctx := context.Background()
	cf, ci := characterAdmitFixture(t, false)
	sf, si := storyMethodAcceptedFixture(t)
	for _, item := range []struct {
		f        *promptFixture
		id, code string
	}{{cf, ci.InvocationID, "CHARACTER_METHOD_UNVERIFIABLE"}, {sf, si.InvocationID, "STORY_METHOD_UNVERIFIABLE"}} {
		before, err := item.f.a.Repo.Production(ctx, item.id)
		if err != nil || before.DomainProfile == nil {
			t.Fatal(before, err)
		}
		// Persistence-corruption fixture only: without this marker the existing
		// legacy empty task list must never be treated as completed production.
		if _, err = item.f.s.Pool.Exec(ctx, `UPDATE production_plans SET spec=spec-'domainProfile' WHERE id=$1`, item.id); err != nil {
			t.Fatal(err)
		}
		_, err = item.f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: item.id})
		unionErrorCode(t, err, item.code)
		after, err := item.f.a.Repo.Production(ctx, item.id)
		if err != nil || after.State != before.State || after.DomainProfile != nil {
			t.Fatal("corrupt profile wrote success", after, err)
		}
		if item.f.calls.Load() != 0 {
			t.Fatal("corrupt profile dispatched provider")
		}
	}
}
