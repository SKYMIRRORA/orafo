package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetVerificationCLIProcess(t *testing.T) {
	if os.Getenv("ORAFO_ASSET_CLI_HELPER") == "1" {
		at := 0
		for i, arg := range os.Args {
			if arg == "--" {
				at = i + 1
				break
			}
		}
		os.Args = append([]string{"backup-assets"}, os.Args[at:]...)
		flag.CommandLine = flag.NewFlagSet("backup-assets", flag.ExitOnError)
		main()
		os.Exit(0)
	}
	database := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if database == "" {
		t.Skip("ORAFO_TEST_DATABASE_URL required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "asset_cli_" + strings.ReplaceAll(domain.ID(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	parsed, err := url.Parse(database)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	q.Set("search_path", schema)
	parsed.RawQuery = q.Encode()
	store, err := data.Open(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Pool.Close()
	if err = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	ss, err := store.Setup(ctx, "cli-owner", "test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.CreateProject(ctx, ss.Principal, "CLI provided index", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	proof, err := store.CacheBootstrap(ctx, ss.Principal)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte("synthetic CLI original")
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	assetID := domain.ID()
	key := hash[:2] + "/" + hash
	if _, err = store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'PRIVATE_CLI_NAME','text/plain',$4,$5,$6)`, assetID, proof.WorkspaceID, project.ID, len(body), hash, key); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, proof.WorkspaceID, hash[:2], hash)
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	_ = os.WriteFile(path, body, 0600)
	index := filepath.Join(t.TempDir(), "private-index.json")
	raw, _ := json.Marshal([]map[string]any{{"id": assetID, "workspace_id": proof.WorkspaceID, "storage_key": key, "sha256": hash, "size": len(body), "name": "PRIVATE_CLI_NAME"}})
	_ = os.WriteFile(index, raw, 0600)
	receiptID := domain.ID()
	base := []string{"--mode=verify", "--receipt-id=" + receiptID, "--workspace-id=" + proof.WorkspaceID, "--authority-id=" + proof.AuthorityID, "--data-epoch=" + proof.DataEpoch}
	run := func(args []string, code int) string {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestAssetVerificationCLIProcess$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "ORAFO_ASSET_CLI_HELPER=1", "DATABASE_URL="+parsed.String())
		out, err := cmd.CombinedOutput()
		actual := 0
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				actual = exit.ExitCode()
			} else {
				t.Fatal(err)
			}
		}
		if actual != code {
			t.Fatal(actual, string(out))
		}
		for _, private := range []string{root, index, "PRIVATE_CLI_NAME", "orafo_asset_receipts_test_only"} {
			if strings.Contains(string(out), private) {
				t.Fatal("private CLI data escaped", private)
			}
		}
		return string(out)
	}
	out := run(append(append([]string{}, base...), "--receipt-action=record", "--index="+index, "--root="+root), 0)
	var receipt data.AssetVerificationReceipt
	if err = json.Unmarshal([]byte(out), &receipt); err != nil || receipt.ReceiptID != receiptID || receipt.State != "verified" {
		t.Fatal(out, err)
	}
	_ = os.Remove(path)
	run(append(append([]string{}, base...), "--receipt-action=query"), 0)
	run(append(append([]string{}, base...), "--receipt-action=resume", "--index="+index, "--root="+root), 0)
	run(append(append([]string{}, base...), "--receipt-action=query", "--root="+root), 2)
	badMode := append([]string{}, base...)
	badMode[0] = "--mode=download"
	run(append(badMode, "--receipt-action=query"), 1)
	var count int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM console_asset_verification_receipts`).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
