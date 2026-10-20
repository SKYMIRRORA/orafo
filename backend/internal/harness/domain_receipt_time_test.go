package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDomainReceiptPGUTCAuthoritativeWireAndLocation(t *testing.T) {
	original := time.Local
	time.Local = time.FixedZone("receipt-test-UTC", 0)
	defer func() { time.Local = original }()
	f, in := characterMethodPGFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewCharacterMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	request := CreateCharacterMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}
	submitted, e := f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	read, e := f.a.Repo.CharacterMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	a, b, c := marshal(submitted), marshal(read), marshal(replay)
	noTimeA, noTimeB := submitted, read
	noTimeA.RecordedAt = nil
	noTimeB.RecordedAt = nil
	proof := map[string]any{"post": json.RawMessage(a), "get": json.RawMessage(b), "replay": json.RawMessage(c), "postGETWireEqual": bytes.Equal(a, b), "postReplayWireEqual": bytes.Equal(a, c), "exactTimeEqual": submitted.RecordedAt.Equal(*read.RecordedAt), "postTimeLocation": submitted.RecordedAt.Location().String(), "getTimeLocation": read.RecordedAt.Location().String(), "everythingExceptTimeDeepEqual": reflect.DeepEqual(noTimeA, noTimeB), "completeDeepEqual": reflect.DeepEqual(submitted, read)}
	if root := os.Getenv("ORAFO_RECEIPT_WIRE"); root != "" {
		if e := os.MkdirAll(root, 0700); e != nil {
			t.Fatal(e)
		}
		raw, e := json.MarshalIndent(proof, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(root, "actual-post-get-replay.json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("wireEqual=%v exactInstant=%v exceptTimeEqual=%v POSTlocation=%q GETlocation=%q", bytes.Equal(a, b), submitted.RecordedAt.Equal(*read.RecordedAt), reflect.DeepEqual(noTimeA, noTimeB), submitted.RecordedAt.Location(), read.RecordedAt.Location())
	if !bytes.Equal(a, b) || !bytes.Equal(a, c) || !reflect.DeepEqual(submitted, read) || !reflect.DeepEqual(submitted, replay) {
		t.Fatal("actual original receipt differs between submission, GET and replay")
	}
}

func TestDomainReceiptPGUTCReceivedAndAppliedStep(t *testing.T) {
	original := time.Local
	time.Local = time.FixedZone("receipt-test-UTC", 0)
	defer func() { time.Local = original }()
	f, in := storyMethodAcceptedFixture(t)
	ctx := context.Background()
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	request := storyStepRequest(t, f, in.InvocationID, domain.StoryMethodStructureOperationV1{Kind: "script-save", Save: &domain.StoryMethodScriptSaveV1{Blocks: v.Source.Document.Blocks, Scenes: v.Source.Document.Scenes}})
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	received, e := f.s.ReserveStoryMethodStep(ctx, f.p, f.project.ID, plan)
	if e != nil || received.State != "received" {
		t.Fatal(received, e)
	}
	read, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(received, read) || !bytes.Equal(marshal(received), marshal(read)) {
		a, b := reflect.ValueOf(received), reflect.ValueOf(read)
		for i := 0; i < a.NumField(); i++ {
			if !reflect.DeepEqual(a.Field(i).Interface(), b.Field(i).Interface()) {
				t.Logf("first-level difference %s", a.Type().Field(i).Name)
			}
		}
		if received.Request != nil && read.Request != nil {
			a, b = reflect.ValueOf(*received.Request), reflect.ValueOf(*read.Request)
			for i := 0; i < a.NumField(); i++ {
				if !reflect.DeepEqual(a.Field(i).Interface(), b.Field(i).Interface()) {
					t.Logf("request difference %s: post=%#v get=%#v", a.Type().Field(i).Name, a.Field(i).Interface(), b.Field(i).Interface())
				}
			}
		}
		t.Logf("received serialized JSON equal=%v", bytes.Equal(marshal(received), marshal(read)))
		t.Fatal("received receipt changed", e)
	}
	applied, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
	if e != nil || applied.State != "applied" || applied.AppliedAt == nil {
		t.Fatal(applied, e)
	}
	again, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(applied, again) || !bytes.Equal(marshal(applied), marshal(again)) {
		t.Fatal("applied receipt changed", e)
	}
}

func TestDomainReceiptPGUTCProcessRegression(t *testing.T) {
	original := time.Local
	time.Local = time.FixedZone("receipt-test-UTC", 0)
	defer func() { time.Local = original }()
	for _, test := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"character-accepted-concurrent", TestCharacterMethodPGInstalledContractOriginalAdmissionAndGetRecovery},
		{"character-rejected", TestCharacterMethodPGStalePreviewDurableRejectionAndSingleRunGuard},
		{"character-media-concurrent", TestCharacterMethodMediaOriginalAdmissionBudgetAndParentDispatch},
		{"character-media-rejected", TestCharacterMethodMediaStaleRejectionReservesDerivedIDAndNoBudget},
		{"story-admission-rejected", TestStoryMethodPGRejectedIDCannotBecomeOrdinaryProduction},
		{"story-structure-review", TestStoryMethodPGOriginalStructureCommandsAtomicLineageAndGetOnly},
		{"cross-profile-parent-id", TestDomainMethodUnionPGParentIdentityReservations},
	} {
		t.Run(test.name, test.run)
	}
}
