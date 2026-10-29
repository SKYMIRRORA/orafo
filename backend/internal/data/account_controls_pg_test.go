package data

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func controlsPGOwner(t *testing.T) (*Store, Principal) {
	t.Helper()
	s := testStore(t)
	ss, err := s.Setup(context.Background(), "controls-owner", "controls-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	return s, ss.Principal
}

func TestAccountControlsPGRedemptionOriginalIdentityAndScope(t *testing.T) {
	s, owner := controlsPGOwner(t)
	ctx := context.Background()
	t.Setenv("ORAFO_REDEEM_CODES", "WELCOME=2500:30")
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.RedeemCode(ctx, owner, " welcome "); results <- err }()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	var grants, receipts int
	var digest string
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_grants WHERE workspace_id=$1 AND source='redemption'`, owner.WorkspaceID).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*),min(code_digest) FROM billing_redemptions WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&receipts, &digest); err != nil {
		t.Fatal(err)
	}
	if grants != 1 || receipts != 1 || digest != redeemDigest("WELCOME") {
		t.Fatal("duplicate or non-digest redemption", grants, receipts)
	}
	original, err := s.RedemptionReceipt(ctx, owner, digest)
	if err != nil {
		t.Fatal(err)
	}
	for _, catalog := range []string{"", "BROKEN", "OTHER=50:1", "WELCOME=9999:1"} {
		t.Setenv("ORAFO_REDEEM_CODES", catalog)
		got, err := s.RedeemCode(ctx, owner, "WELCOME")
		if err != nil || got["alreadyRedeemed"] != true || got["credits"] != original["credits"] || !got["expiresAt"].(time.Time).Equal(original["expiresAt"].(time.Time)) {
			t.Fatal("catalogue change blocked/changed original grant", err)
		}
		if got, err = s.RedemptionReceipt(ctx, owner, digest); err != nil || got["credits"] != original["credits"] {
			t.Fatal("read-only recovery used catalogue", err)
		}
	}
	other, err := s.Register(ctx, "controls-other", "controls-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RedemptionReceipt(ctx, other.Principal, digest); errorCode(err) != "not_found" {
		t.Fatal("receipt crossed workspaces", err)
	}
	t.Setenv("ORAFO_REDEEM_CODES", "WELCOME=2500:30")
	if _, err = s.RedeemCode(ctx, other.Principal, "WELCOME"); err != nil {
		t.Fatal("workspace-local code became globally consumed", err)
	}
	for _, p := range []Principal{{UserID: owner.UserID, WorkspaceID: owner.WorkspaceID, Role: "editor"}, {UserID: owner.UserID, WorkspaceID: owner.WorkspaceID, Role: "owner", TokenScope: "read"}} {
		if _, err = s.RedeemCode(ctx, p, "WELCOME"); errorCode(err) != "forbidden" {
			t.Fatal("non-owner/read credential redeemed", err)
		}
		if _, err = s.RedemptionReceipt(ctx, p, digest); errorCode(err) != "forbidden" {
			t.Fatal("non-owner/read credential read owner receipt", err)
		}
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RedemptionReceipt(ctx, owner, digest); errorCode(err) != "forbidden" {
		t.Fatal("cached owner role bypassed fresh membership", err)
	}
}

func TestAccountControlsPGPreferencesCASAndIsolation(t *testing.T) {
	s, owner := controlsPGOwner(t)
	ctx := context.Background()
	defaults, err := s.AccountPreferences(ctx, owner)
	if err != nil || defaults.Revision != 0 || defaults.PluginsAllDisabled || len(defaults.PluginIDs) != 0 {
		t.Fatal(defaults, err)
	}
	prefs := DefaultAccountPreferences()
	prefs.ComposerModels = &ComposerModelPreferences{Image: "qwen-image-2.0", Video: "wan-3.0", Audio: "seed-audio-1.0"}
	prefs.Appearance, prefs.WatermarkText, prefs.BudgetEnabled, prefs.BudgetThreshold, prefs.Generation = "light", " 原稿 ", true, 2500, "automatic"
	prefs.PluginIDs = []string{"service-video", "service-text", "service-text"}
	saved, err := s.SaveAccountPreferences(ctx, owner, 0, prefs)
	if err != nil || saved.Revision != 1 || saved.WatermarkText != "原稿" || !reflect.DeepEqual(saved.PluginIDs, []string{"service-text", "service-video"}) {
		t.Fatal(saved, err)
	}
	loaded, err := s.AccountPreferences(ctx, owner)
	if err != nil || !reflect.DeepEqual(loaded.ComposerModels, prefs.ComposerModels) {
		t.Fatal("model choices were not persisted", loaded, err)
	}
	var beforeXmin, afterXmin string
	if err = s.Pool.QueryRow(ctx, `SELECT xmin::text FROM account_preferences WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID).Scan(&beforeXmin); err != nil {
		t.Fatal(err)
	}
	replayed, err := s.SaveAccountPreferences(ctx, owner, 0, prefs)
	if err != nil || !reflect.DeepEqual(replayed, saved) {
		t.Fatal("lost ACK did not return current identical body", err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT xmin::text FROM account_preferences WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID).Scan(&afterXmin); err != nil || beforeXmin != afterXmin {
		t.Fatal("identical replay rewrote the row", err)
	}
	changed := prefs
	changed.PluginsAllDisabled = true
	changed.WatermarkText = "新版"
	current, err := s.SaveAccountPreferences(ctx, owner, 1, changed)
	if err != nil || current.Revision != 2 || !current.PluginsAllDisabled || len(current.PluginIDs) != 0 {
		t.Fatal(current, err)
	}
	if _, err = s.SaveAccountPreferences(ctx, owner, 0, prefs); errorCode(err) != "revision_conflict" {
		t.Fatal("stale body overwrote current preferences", err)
	}
	if _, err = s.SaveAccountPreferences(ctx, owner, 3, changed); errorCode(err) != "revision_conflict" {
		t.Fatal("future revision recovered as success", err)
	}
	other, err := s.Register(ctx, "controls-other", "controls-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'editor'),($4,$5,$6,'editor')`, domain.ID(), other.Principal.UserID, owner.WorkspaceID, domain.ID(), owner.UserID, other.Principal.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	for _, p := range []Principal{{UserID: other.Principal.UserID, WorkspaceID: owner.WorkspaceID, Role: "editor"}, {UserID: owner.UserID, WorkspaceID: other.Principal.WorkspaceID, Role: "editor"}} {
		got, err := s.AccountPreferences(ctx, p)
		if err != nil || got.Revision != 0 || got.Appearance != "dark" {
			t.Fatal("preferences crossed user/workspace", got, err)
		}
		if _, err = s.SaveAccountPreferences(ctx, p, 0, DefaultAccountPreferences()); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.AccountPreferences(ctx, owner)
	if err != nil || !reflect.DeepEqual(got, current) {
		t.Fatal("other scope changed original preferences", err)
	}
	read := owner
	read.TokenScope = "read"
	if _, err = s.SaveAccountPreferences(ctx, read, 2, prefs); errorCode(err) != "forbidden" {
		t.Fatal("read token saved preferences", err)
	}
}

func TestAccountControlsPGPreferencesConcurrentCAS(t *testing.T) {
	s, owner := controlsPGOwner(t)
	ctx := context.Background()
	if _, err := s.SaveAccountPreferences(ctx, owner, 0, DefaultAccountPreferences()); err != nil {
		t.Fatal(err)
	}
	type result struct {
		prefs AccountPreferences
		err   error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for _, text := range []string{"窗口一", "窗口二"} {
		go func(text string) {
			<-start
			prefs := DefaultAccountPreferences()
			prefs.WatermarkText = text
			saved, err := s.SaveAccountPreferences(ctx, owner, 1, prefs)
			results <- result{saved, err}
		}(text)
	}
	close(start)
	wins, conflicts := 0, 0
	var winning AccountPreferences
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err == nil {
			wins++
			winning = r.prefs
		} else if errorCode(r.err) == "revision_conflict" {
			conflicts++
		} else {
			t.Fatal(r.err)
		}
	}
	current, err := s.AccountPreferences(ctx, owner)
	if err != nil || wins != 1 || conflicts != 1 || current.Revision != 2 || !reflect.DeepEqual(current, winning) {
		t.Fatal("concurrent save lost CAS", wins, conflicts, err)
	}
}

func TestAccountControlsPGPlanIntentDoesNotChargeOrChangeSubscription(t *testing.T) {
	s, owner := controlsPGOwner(t)
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at,source) VALUES($1,'yishi','month',10000,now(),now()+interval '31 days','developer')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	intent, revision, err := s.PlanIntent(ctx, owner.WorkspaceID)
	if err != nil || intent != nil || revision != 0 {
		t.Fatal("initial intent is not version zero", intent, revision, err)
	}
	if revision, err = s.ClearPlanIntent(ctx, owner, 0); err != nil || revision != 0 {
		t.Fatal("empty clear wrote a version", revision, err)
	}
	intent, err = s.SavePlanIntent(ctx, owner, 0, "chenghuai", "year")
	if err != nil || intent["tier"] != "chenghuai" || intent["cycle"] != "year" || intent["revision"] != int64(1) {
		t.Fatal(intent, err)
	}
	var xmin, replayXmin string
	if err = s.Pool.QueryRow(ctx, `SELECT xmin::text FROM billing_plan_intents WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&xmin); err != nil {
		t.Fatal(err)
	}
	replayed, err := s.SavePlanIntent(ctx, owner, 0, "chenghuai", "year")
	if err != nil || !reflect.DeepEqual(intent, replayed) {
		t.Fatal("current-state replay changed original", replayed, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT xmin::text FROM billing_plan_intents WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&replayXmin); err != nil || xmin != replayXmin {
		t.Fatal("matching replay rewrote row", err)
	}
	for _, expected := range []int64{0, 2} {
		if _, err = s.SavePlanIntent(ctx, owner, expected, "yufeng", "month"); errorCode(err) != "revision_conflict" {
			t.Fatal("stale/future overwrite", expected, err)
		}
	}
	if _, err = s.SavePlanIntent(ctx, owner, 2, "chenghuai", "year"); errorCode(err) != "revision_conflict" {
		t.Fatal("future matching body accepted", err)
	}
	var tier string
	var orders, holds int
	if err = s.Pool.QueryRow(ctx, `SELECT tier FROM billing_subscriptions WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&tier); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_orders WHERE workspace_id=$1),(SELECT count(*) FROM billing_holds WHERE workspace_id=$1)`, owner.WorkspaceID).Scan(&orders, &holds); err != nil || tier != "yishi" || orders != 0 || holds != 0 {
		t.Fatal("intent charged or changed active plan", tier, orders, holds, err)
	}
	if _, err = s.CreateBillingOrder(ctx, owner, BillingPurchase{RequestKey: domain.ID(), Kind: "subscription", Tier: "chenghuai", Cycle: "year"}); errorCode(err) != "conflict" {
		t.Fatal("intent bypassed active-membership purchase guard", err)
	}
	if revision, err = s.ClearPlanIntent(ctx, owner, 1); err != nil || revision != 2 {
		t.Fatal(revision, err)
	}
	if intent, revision, err = s.PlanIntent(ctx, owner.WorkspaceID); err != nil || intent != nil || revision != 2 {
		t.Fatal(intent, revision, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT xmin::text FROM billing_plan_intents WHERE workspace_id=$1 AND NOT active`, owner.WorkspaceID).Scan(&xmin); err != nil {
		t.Fatal("cancellation removed tombstone", err)
	}
	if revision, err = s.ClearPlanIntent(ctx, owner, 1); err != nil || revision != 2 {
		t.Fatal("cancel replay failed", revision, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT xmin::text FROM billing_plan_intents WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&replayXmin); err != nil || xmin != replayXmin {
		t.Fatal("cancel replay rewrote row", err)
	}
	if _, err = s.ClearPlanIntent(ctx, owner, 3); errorCode(err) != "revision_conflict" {
		t.Fatal("future cancel accepted", err)
	}
	if _, err = s.SavePlanIntent(ctx, owner, 0, "chenghuai", "year"); errorCode(err) != "revision_conflict" {
		t.Fatal("old unsent body crossed tombstone", err)
	}
	intent, err = s.SavePlanIntent(ctx, owner, 2, "chenghuai", "year")
	if err != nil || intent["revision"] != int64(3) {
		t.Fatal("recreate lost monotonic version", intent, err)
	}
	if _, err = s.ClearPlanIntent(ctx, owner, 1); errorCode(err) != "revision_conflict" {
		t.Fatal("old cancel cleared recreated body (ABA)", err)
	}
	read := owner
	read.TokenScope = "read"
	if _, err = s.SavePlanIntent(ctx, read, 3, "yufeng", "year"); errorCode(err) != "forbidden" {
		t.Fatal("read token saved intent", err)
	}
	if _, err = s.ClearPlanIntent(ctx, read, 3); errorCode(err) != "forbidden" {
		t.Fatal("read token cleared intent", err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SavePlanIntent(ctx, owner, 3, "yufeng", "year"); errorCode(err) != "forbidden" {
		t.Fatal("cached owner bypassed role change", err)
	}
	if _, err = s.ClearPlanIntent(ctx, owner, 3); errorCode(err) != "forbidden" {
		t.Fatal("cached owner cleared after role change", err)
	}
	if intent, revision, err = s.PlanIntent(ctx, owner.WorkspaceID); err != nil || revision != 3 || intent["tier"] != "chenghuai" {
		t.Fatal("forbidden mutation changed intent", intent, revision, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_orders WHERE workspace_id=$1),(SELECT count(*) FROM billing_holds WHERE workspace_id=$1)`, owner.WorkspaceID).Scan(&orders, &holds); err != nil || orders != 0 || holds != 0 {
		t.Fatal("CAS path created order/hold", orders, holds, err)
	}
}
