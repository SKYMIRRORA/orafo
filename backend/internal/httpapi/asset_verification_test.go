package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetVerificationHTTPOnlySafeScopedReadAndUnavailable(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "receipt-owner", "password": "test-only-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	actor := domain.String(domain.DecodeRow(ss["user"]), "id")
	ws := domain.String(domain.DecodeRow(ss["workspace"]), "id")
	p := data.Principal{UserID: actor, WorkspaceID: ws, Role: "owner"}
	api.developerUserIDs = map[string]bool{actor: true}
	project, err := store.CreateProject(ctx, p, "synthetic receipt fixture", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	boot, err := store.CacheBootstrap(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	bytes := []byte("synthetic local original")
	sum := sha256.Sum256(bytes)
	hash := hex.EncodeToString(sum[:])
	id := domain.ID()
	key := hash[:2] + "/" + hash
	if _, err = store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'PRIVATE_FILENAME','text/plain',$4,$5,$6)`, id, ws, project.ID, len(bytes), hash, key); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, ws, hash[:2], hash)
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	_ = os.WriteFile(path, bytes, 0600)
	raw, _ := json.Marshal([]domain.Row{{"id": id, "workspace_id": ws, "sha256": hash, "storage_key": key, "size": len(bytes), "name": "PRIVATE_FILENAME"}})
	scope := data.AssetVerificationScope{ReceiptID: domain.ID(), WorkspaceID: ws, AuthorityID: boot.AuthorityID, DataEpoch: boot.DataEpoch}
	verified, err := store.VerifyAssetIndex(ctx, data.AssetVerificationInput{AssetVerificationScope: scope, Index: raw, Root: root}, false)
	if err != nil || verified.State != "verified" {
		t.Fatal(verified, err)
	}
	scope.ReceiptID = domain.ID()
	_ = os.Remove(path)
	failed, err := store.VerifyAssetIndex(ctx, data.AssetVerificationInput{AssetVerificationScope: scope, Index: raw, Root: root}, false)
	if err != nil || failed.State != "failed" {
		t.Fatal(failed, err)
	}
	// Existing reader remains viable with exactly one connection.
	cfg := store.Pool.Config()
	cfg.MaxConns = 1
	single, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(single.Close)
	store.Pool = single
	const endpoint = "/api/v1/developer/console/observations"
	rec := request(api, "GET", endpoint, nil, cookie, "")
	body := asRow(t, rec, 200)
	if body["backupStatus"] != "uncollected" {
		t.Fatal(body)
	}
	encoded := rec.Body.String()
	for _, private := range []string{root, "PRIVATE_FILENAME", "storage_key", "index_digest", "request_digest", hash} {
		if strings.Contains(encoded, private) {
			t.Fatal("private source escaped", private)
		}
	}
	values := body["assetVerifications"].([]any)
	if len(values) != 2 {
		t.Fatal(values)
	}
	asRow(t, request(api, "GET", endpoint+"?workspaceId="+ws, nil, cookie, ""), 400)
	post := request(api, "POST", endpoint, domain.Row{"state": "verified"}, cookie, "")
	if post.Code == 200 || post.Code == 201 || post.Code == 202 {
		t.Fatal("browser mutation exposed", post.Code)
	}
	if _, err = store.Pool.Exec(ctx, `ALTER TABLE console_asset_verification_receipts RENAME TO receipt_source_held`); err != nil {
		t.Fatal(err)
	}
	unavailable := request(api, "GET", endpoint, nil, cookie, "")
	asRow(t, unavailable, 503)
	if strings.Contains(unavailable.Body.String(), verified.ReceiptID) {
		t.Fatal("unavailable read restored prior success")
	}
	if _, err = store.Pool.Exec(ctx, `ALTER TABLE receipt_source_held RENAME TO console_asset_verification_receipts`); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, ws, actor); err != nil {
		t.Fatal(err)
	}
	denied := request(api, "GET", endpoint, nil, cookie, "")
	if denied.Code != 403 && denied.Code != 401 {
		t.Fatal("revoked user read prior receipt", denied.Code)
	}
}
