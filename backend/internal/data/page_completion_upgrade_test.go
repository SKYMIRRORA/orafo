package data

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

// Exercise the actual mainline 152 schema with data before admitting the new
// private-authoring tables. A fresh 156-only fixture cannot prove this upgrade.
func TestPageCompletionUpgradePGPreservesMain152Receipts(t *testing.T) {
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL to run the real mainline upgrade")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "page_upgrade_" + strings.ReplaceAll(domain.ID(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	s := &Store{Pool: pool}
	all := filepath.Join("..", "..", "migrations")
	before := t.TempDir()
	entries, err := os.ReadDir(all)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		n, parseErr := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if parseErr != nil || n > 152 {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(all, name))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if err = os.WriteFile(filepath.Join(before, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Migrate(ctx, before); err != nil {
		t.Fatal(err)
	}
	session, err := s.Setup(ctx, "page-upgrade-owner", "page-upgrade-test-password")
	if err != nil {
		t.Fatal(err)
	}
	p := session.Principal
	t.Setenv("ORAFO_REDEEM_CODES", "UPGRADE=321:30")
	legacy, err := s.RedeemCode(ctx, p, "UPGRADE")
	if err != nil {
		t.Fatal(err)
	}
	prefs := DefaultAccountPreferences()
	prefs.Appearance, prefs.WatermarkText = "light", "原稿"
	prefs.ComposerModels = &ComposerModelPreferences{Image: "image-01", Video: "minimax-h3"}
	prefs, err = s.SaveAccountPreferences(ctx, p, 0, prefs)
	if err != nil {
		t.Fatal(err)
	}
	var oldReceipt, oldGrant, oldPrefs, oldLedger string
	snapshot := func() (string, string, string, string) {
		var receipt, grant, preferences, ledger string
		if err := pool.QueryRow(ctx, `SELECT row_to_json(r)::text,row_to_json(g)::text,row_to_json(a)::text FROM billing_redemptions r JOIN billing_grants g ON g.id=r.grant_id JOIN account_preferences a ON a.workspace_id=r.workspace_id AND a.user_id=r.actor_id WHERE r.workspace_id=$1`, p.WorkspaceID).Scan(&receipt, &grant, &preferences); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_array(version,checksum) ORDER BY version),'[]')::text FROM schema_migrations WHERE substring(version from '^[0-9]+')::integer<=152`).Scan(&ledger); err != nil {
			t.Fatal(err)
		}
		return receipt, grant, preferences, ledger
	}
	oldReceipt, oldGrant, oldPrefs, oldLedger = snapshot()
	if err = s.Migrate(ctx, all); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx, all); err != nil {
		t.Fatal("repeat upgrade", err)
	}
	r, g, a, ledger := snapshot()
	if r != oldReceipt || g != oldGrant || a != oldPrefs || ledger != oldLedger {
		t.Fatal("upgrade rewrote original receipt, grant, preferences or migration checksums")
	}
	loaded, err := s.AccountPreferences(ctx, p)
	if err != nil || !reflect.DeepEqual(loaded, prefs) {
		t.Fatal("current account preferences changed", loaded, err)
	}
	original, err := s.RedemptionReceipt(ctx, p, redeemDigest("UPGRADE"))
	if err != nil || original["credits"] != legacy["credits"] {
		t.Fatal("legacy receipt no longer readable", original, err)
	}
	issue, err := s.IssueBillingRedemptionCode(ctx, p, IssueRedemptionCode{RequestID: domain.ID(), Credits: 123, ExpiresAt: time.Now().UTC().Add(time.Hour), MaxUses: 1})
	if err != nil {
		t.Fatal(err)
	}
	request := RedeemCredits{RequestID: domain.ID(), Code: issue.Code}
	created, err := s.RedeemBillingCredits(ctx, p, request)
	if err != nil || created.Credits != 123 {
		t.Fatal("new immutable request could not redeem beside legacy table", created, err)
	}
	if _, err = s.RedeemBillingCredits(ctx, p, request); err != nil {
		t.Fatal("original new request could not replay", err)
	}
	recovered, err := s.BillingRedemption(ctx, p, request.RequestID)
	if err != nil || recovered != created {
		t.Fatal("new original receipt changed", recovered, err)
	}
	var oldCount, requestCount, grantCount int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_redemptions WHERE workspace_id=$1),(SELECT count(*) FROM billing_redemption_requests WHERE workspace_id=$1),(SELECT count(*) FROM billing_grants WHERE workspace_id=$1 AND source='redemption')`, p.WorkspaceID).Scan(&oldCount, &requestCount, &grantCount); err != nil || oldCount != 1 || requestCount != 1 || grantCount != 2 {
		t.Fatal("cross-contract duplicate or missing grant", oldCount, requestCount, grantCount, err)
	}
	if r, g, a, ledger = snapshot(); r != oldReceipt || g != oldGrant || a != oldPrefs || ledger != oldLedger {
		t.Fatal("new command mutated legacy state")
	}
}
