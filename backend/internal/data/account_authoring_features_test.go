package data

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func authoringInput() SaveAuthoringDocument {
	defaults := DefaultAuthoringDocument()
	return SaveAuthoringDocument{Preferences: defaults.Preferences, Skills: []PrivateAuthoringSkill{{ID: domain.ID(), Name: "本人写作法", Instruction: "原文\r\n完整保留"}}, Plugins: []DeclarativeAuthoringPlugin{{ID: domain.ID(), Name: "本人分块声明", Version: "1", ToolID: "utility-text-chunk", Instructions: "只使用明确输入"}}}
}
func TestAccountAuthoringValidation(t *testing.T) {
	for _, mutate := range []func(*SaveAuthoringDocument){
		func(in *SaveAuthoringDocument) { in.Preferences.Theme = "fake" }, func(in *SaveAuthoringDocument) { in.Preferences.Watermark.Opacity = 2 },
		func(in *SaveAuthoringDocument) { in.Skills[0].Instruction = strings.Repeat("字", 22000) }, func(in *SaveAuthoringDocument) { in.Plugins[0].ToolID = "shell.exec" },
		func(in *SaveAuthoringDocument) { in.Plugins = append(in.Plugins, in.Plugins[0]) }, func(in *SaveAuthoringDocument) { in.Skills = make([]PrivateAuthoringSkill, 21) },
		func(in *SaveAuthoringDocument) {
			in.Preferences.ProjectBudgets = map[string]AuthoringProjectBudget{"bad": {Enabled: true, Threshold: 10}}
		},
		func(in *SaveAuthoringDocument) {
			in.Preferences.ProjectBudgets = map[string]AuthoringProjectBudget{domain.ID(): {Enabled: true, Threshold: 0}}
		},
	} {
		in := authoringInput()
		mutate(&in)
		if ValidateAuthoringDocument(in) == nil {
			t.Fatal("invalid private document accepted", in.Preferences)
		}
	}
	if err := ValidateAuthoringDocument(authoringInput()); err != nil {
		t.Fatal(err)
	}
	if _, err := normalizeRedemptionCode("x"); err == nil {
		t.Fatal("short code accepted")
	}
}
func TestAccountAuthoringPGProjectBudgetsRequireCurrentVisibleProjects(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	in := authoringInput()
	in.Preferences.ProjectBudgets = map[string]AuthoringProjectBudget{project.ID: {Enabled: true, Threshold: 1000}}
	out, err := s.SaveAccountAuthoring(ctx, p, in)
	if err != nil || out.Preferences.ProjectBudgets[project.ID].Threshold != 1000 {
		t.Fatal(out, err)
	}
	other, err := s.Register(ctx, "budget-other", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.CreateProject(ctx, other.Principal, "其他工作室工程", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	in.ExpectedRevision = 1
	in.Preferences.ProjectBudgets[foreign.ID] = AuthoringProjectBudget{Enabled: true, Threshold: 2000}
	if _, err = s.SaveAccountAuthoring(ctx, p, in); errorCode(err) != "not_found" {
		t.Fatal("another workspace budget target accepted", err)
	}
	current, err := s.AccountAuthoring(ctx, p)
	if err != nil || current.Revision != 1 || len(current.Preferences.ProjectBudgets) != 1 {
		t.Fatal("rejected budget edit changed private document", current, err)
	}
}
func TestAccountAuthoringPGPrivateCASAndRevocation(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	initial, err := s.AccountAuthoring(ctx, p)
	if err != nil || initial.Revision != 0 || initial.Skills == nil {
		t.Fatal(initial, err)
	}
	in := authoringInput()
	saved, err := s.SaveAccountAuthoring(ctx, p, in)
	if err != nil || saved.Revision != 1 || saved.Skills[0].Instruction != in.Skills[0].Instruction {
		t.Fatal(saved, err)
	}
	other, err := s.Register(ctx, "authoring-other", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, domain.ID(), p.WorkspaceID, other.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	foreign := other.Principal
	foreign.WorkspaceID = p.WorkspaceID
	foreign.Role = "editor"
	private, err := s.AccountAuthoring(ctx, foreign)
	if err != nil || private.Revision != 0 || len(private.Skills) != 0 {
		t.Fatal("another actor read private library", private, err)
	}
	if _, err = s.SaveAccountAuthoring(ctx, p, in); errorCode(err) != "conflict" {
		t.Fatal("stale CAS accepted", err)
	}
	in.ExpectedRevision = 1
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.SaveAccountAuthoring(ctx, p, in); results <- err }()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if errorCode(err) != "conflict" {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatal("CAS race did not have exactly one winner", successes)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AccountAuthoring(ctx, p); errorCode(err) != "forbidden" {
		t.Fatal("revoked member read private data", err)
	}
	in.ExpectedRevision = 2
	if _, err = s.SaveAccountAuthoring(ctx, p, in); errorCode(err) != "forbidden" {
		t.Fatal("revoked member wrote private data", err)
	}
}
func TestBillingRedemptionsPGHashedIssueOriginalReceiptAndAtomicGrant(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	issue := IssueRedemptionCode{RequestID: domain.ID(), Credits: 1234, ExpiresAt: time.Now().UTC().Add(time.Hour), MaxUses: 1}
	issued, err := s.IssueBillingRedemptionCode(ctx, p, issue)
	if err != nil || issued.Code == "" {
		t.Fatal(issued, err)
	}
	var hash string
	if err = s.Pool.QueryRow(ctx, `SELECT code_hash FROM billing_redemption_codes WHERE request_id=$1`, issue.RequestID).Scan(&hash); err != nil || hash != authoringHash(issued.Code) || strings.Contains(hash, issued.Code) {
		t.Fatal("raw code was stored", err)
	}
	replay, err := s.IssueBillingRedemptionCode(ctx, p, issue)
	if err != nil || replay.Code != "" {
		t.Fatal("issuer replay redisclosed/reissued raw code", replay, err)
	}
	recovered, err := s.BillingRedemptionCode(ctx, p, issue.RequestID)
	if err != nil || recovered.Code != "" || recovered.Credits != 1234 {
		t.Fatal(recovered, err)
	}
	changed := issue
	changed.Credits++
	if _, err = s.IssueBillingRedemptionCode(ctx, p, changed); errorCode(err) != "conflict" {
		t.Fatal("issue identity mutated", err)
	}
	in := RedeemCredits{RequestID: domain.ID(), Code: issued.Code}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := s.RedeemBillingCredits(ctx, p, in)
			if err == nil && (out.Credits != 1234 || out.Status != "redeemed") {
				t.Error("wrong original receipt", out)
			}
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal("same original request did not recover", err)
		}
	}
	var grants, uses int
	var credits int64
	if err = s.Pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(credits),0) FROM billing_grants WHERE workspace_id=$1 AND source='redemption'`, p.WorkspaceID).Scan(&grants, &credits); err != nil || grants != 1 || credits != 1234 {
		t.Fatal("duplicate or missing grant", grants, credits, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT uses FROM billing_redemption_codes WHERE request_id=$1`, issue.RequestID).Scan(&uses); err != nil || uses != 1 {
		t.Fatal(uses, err)
	}
	out, err := s.BillingRedemption(ctx, p, in.RequestID)
	if err != nil || out.Credits != 1234 {
		t.Fatal(out, err)
	}
	if _, err = s.RedeemBillingCredits(ctx, p, RedeemCredits{RequestID: domain.ID(), Code: issued.Code}); errorCode(err) != "conflict" {
		t.Fatal("second redemption accepted", err)
	}
	if _, err = s.RedeemBillingCredits(ctx, p, RedeemCredits{RequestID: in.RequestID, Code: issued.Code + "x"}); errorCode(err) != "conflict" {
		t.Fatal("original redemption identity mutated", err)
	}
	if _, err = s.RedeemBillingCredits(ctx, p, RedeemCredits{RequestID: domain.ID(), Code: "ORAFO-" + strings.Repeat("x", 43)}); err == nil {
		t.Fatal("wrong code granted credits")
	}
}
func TestBillingRedemptionsPGExpiryCapacityPrivacyAndOwnerAuthority(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	other, err := s.Register(ctx, "redemption-other", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	second := other.Principal
	second.WorkspaceID = p.WorkspaceID
	second.Role = "owner"
	if _, err = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), p.WorkspaceID, second.UserID); err != nil {
		t.Fatal(err)
	}
	issued, err := s.IssueBillingRedemptionCode(ctx, p, IssueRedemptionCode{RequestID: domain.ID(), Credits: 21, ExpiresAt: time.Now().Add(time.Hour), MaxUses: 1})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, actor := range []Principal{p, second} {
		wg.Add(1)
		go func(actor Principal) {
			defer wg.Done()
			_, err := s.RedeemBillingCredits(ctx, actor, RedeemCredits{RequestID: domain.ID(), Code: issued.Code})
			results <- err
		}(actor)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if errorCode(err) != "conflict" {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("maxUses race did not grant once", success)
	}
	if _, err = s.BillingRedemptionCode(ctx, second, issued.RequestID); errorCode(err) != "not_found" {
		t.Fatal("other issuer read original issue metadata", err)
	}
	expired, err := s.IssueBillingRedemptionCode(ctx, p, IssueRedemptionCode{RequestID: domain.ID(), Credits: 31, ExpiresAt: time.Now().Add(time.Hour), MaxUses: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE billing_redemption_codes SET expires_at=now()-interval '1 second' WHERE request_id=$1`, expired.RequestID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RedeemBillingCredits(ctx, p, RedeemCredits{RequestID: domain.ID(), Code: expired.Code}); errorCode(err) != "conflict" {
		t.Fatal("expired code granted", err)
	}
	if _, err = s.RedeemBillingCredits(ctx, other.Principal, RedeemCredits{RequestID: domain.ID(), Code: expired.Code}); err == nil {
		t.Fatal("another workspace redeemed code")
	}
	bearer := p
	bearer.TokenScope = "write"
	if _, err = s.RedeemBillingCredits(ctx, bearer, RedeemCredits{RequestID: domain.ID(), Code: issued.Code}); err == nil {
		t.Fatal("bearer redeemed code")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, second.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.IssueBillingRedemptionCode(ctx, second, IssueRedemptionCode{RequestID: domain.ID(), Credits: 31, ExpiresAt: time.Now().Add(time.Hour), MaxUses: 1}); errorCode(err) != "forbidden" {
		t.Fatal("stale owner claim issued", err)
	}
	var n int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_grants WHERE source='redemption'`).Scan(&n); err != nil || n != 1 {
		t.Fatal("failed paths changed grants", n, err)
	}
	// Only code hashes and immutable receipts are persisted, never raw issuance codes.
	raw, _ := json.Marshal(issued)
	if !strings.Contains(string(raw), issued.Code) {
		t.Fatal("initial issuer did not receive raw code")
	}
}
