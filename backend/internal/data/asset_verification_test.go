package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func assetReceiptFixture(t *testing.T) (*Store, Principal, domain.Project, AssetVerificationInput, string) {
	t.Helper()
	s, p, project := fixture(t)
	ctx := context.Background()
	boot, err := s.CacheBootstrap(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte("synthetic provided-index original")
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	id := domain.ID()
	key := hash[:2] + "/" + hash
	if _, err = s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'PRIVATE_NAME','text/plain',$4,$5,$6)`, id, p.WorkspaceID, project.ID, len(body), hash, key); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal([]domain.Row{{"id": id, "workspace_id": p.WorkspaceID, "storage_key": key, "sha256": hash, "size": len(body), "name": "PRIVATE_NAME"}})
	root := t.TempDir()
	path := filepath.Join(root, p.WorkspaceID, hash[:2], hash)
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	return s, p, project, AssetVerificationInput{AssetVerificationScope: AssetVerificationScope{ReceiptID: domain.ID(), AuthorityID: boot.AuthorityID, DataEpoch: boot.DataEpoch, WorkspaceID: p.WorkspaceID}, Index: raw, Root: root}, path
}
func receiptPool(t *testing.T, s *Store, max int32, name string) *pgxpool.Pool {
	t.Helper()
	cfg := s.Pool.Config()
	cfg.MaxConns = max
	cfg.ConnConfig.RuntimeParams["application_name"] = name
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}
func TestAssetVerificationPGOriginalReceiptSingleConnectionAndCopies(t *testing.T) {
	s, p, project, in, path := assetReceiptFixture(t)
	s.Pool = receiptPool(t, s, 1, "asset-receipt-max1")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := s.VerifyAssetIndex(ctx, in, false)
	if err != nil || out.State != "verified" || out.Coverage != "provided_index" || out.RecordCount != 1 || out.FinishedAt == nil {
		t.Fatal(out, err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	again, err := s.VerifyAssetIndex(ctx, in, false)
	if err != nil || again.State != "verified" || !again.FinishedAt.Equal(*out.FinishedAt) {
		t.Fatal("terminal replay reverified", again, err)
	}
	read, err := s.AssetVerificationReceipt(ctx, in.AssetVerificationScope)
	if err != nil || read.ReceiptID != out.ReceiptID {
		t.Fatal(read, err)
	}
	observations, err := s.ConsoleObservations(ctx, p)
	if err != nil || observations.BackupStatus != "uncollected" || len(observations.AssetVerifications) != 1 {
		t.Fatal(observations, err)
	}
	raw, _ := json.Marshal(observations)
	for _, private := range []string{"PRIVATE_NAME", in.Root, "requestDigest", "indexDigest", "storage_key"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("private source leaked", private)
		}
	}
	snap, audit, err := s.ArchiveSnapshot(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal([]any{snap, audit})
	if strings.Contains(string(raw), out.ReceiptID) {
		t.Fatal("system receipt entered ZIP snapshot")
	}
	_, err = s.Execute(ctx, p, domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), SchemaVersion: 1, Type: "branch.create", WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, ExpectedRevisions: map[string]int64{project.BranchID: snap.Project.BranchHeadRevision}, Payload: mustJSON(domain.Row{"name": "receipt excluded copy"})})
	if err != nil {
		t.Fatal(err)
	}
	var receipts, runs, holds int
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM console_asset_verification_receipts),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM billing_holds)`).Scan(&receipts, &runs, &holds); err != nil || receipts != 1 || runs != 0 || holds != 0 {
		t.Fatal(receipts, runs, holds, err)
	}
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func TestAssetVerificationPGPendingExplicitResumeAndLostACK(t *testing.T) {
	for _, phase := range []string{"intent", "final"} {
		t.Run(phase, func(t *testing.T) {
			s, _, _, in, path := assetReceiptFixture(t)
			ctx := context.Background()
			ack := errors.New("lost commit ACK")
			engine := assetVerificationEngine{pool: s.Pool, commit: func(c context.Context, tx pgx.Tx, stage string) error {
				if err := tx.Commit(c); err != nil {
					return err
				}
				if stage == phase {
					return ack
				}
				return nil
			}}
			returned, err := engine.verify(ctx, in, false)
			if !errors.Is(err, ack) || returned.State == "verified" {
				t.Fatal(returned, err)
			}
			prior, err := s.AssetVerificationReceipt(ctx, in.AssetVerificationScope)
			if err != nil {
				t.Fatal(err)
			}
			if phase == "final" {
				if prior.State != "verified" {
					t.Fatal(prior)
				}
				return
			}
			if prior.State != "pending" {
				t.Fatal(prior)
			}
			_ = os.Remove(path)
			same, err := s.VerifyAssetIndex(ctx, in, false)
			if err != nil || same.State != "pending" {
				t.Fatal("record silently resumed", same, err)
			}
			changed := in
			changed.Index = append(append([]byte{}, in.Index...), byte(' '))
			if _, err = s.VerifyAssetIndex(ctx, changed, true); errorCode(err) != "conflict" {
				t.Fatal("changed original index accepted", err)
			}
			failed, err := s.VerifyAssetIndex(ctx, in, true)
			if err != nil || failed.State != "failed" || failed.ErrorCode == nil || *failed.ErrorCode != "OBJECT_UNAVAILABLE" {
				t.Fatal(failed, err)
			}
			_ = os.WriteFile(path, []byte("new bytes"), 0600)
			same, err = s.VerifyAssetIndex(ctx, in, true)
			if err != nil || same.State != "failed" || !same.FinishedAt.Equal(*failed.FinishedAt) {
				t.Fatal("failed receipt overwritten", same, err)
			}
		})
	}
}
func TestAssetVerificationPGConcurrentIdentityAndTransactionBoundary(t *testing.T) {
	s, _, _, in, _ := assetReceiptFixture(t)
	ctx := context.Background()
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := (assetVerificationEngine{pool: s.Pool, afterIntent: func() { close(entered); <-release }}).verify(ctx, in, false)
		done <- err
	}()
	<-entered
	var idleTx int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND state='idle in transaction'`).Scan(&idleTx); err != nil || idleTx != 0 {
		close(release)
		t.Fatal("file stage retains transaction", idleTx, err)
	}
	pending, err := s.AssetVerificationReceipt(ctx, in.AssetVerificationScope)
	if err != nil || pending.State != "pending" {
		close(release)
		t.Fatal(pending, err)
	}
	if _, err = s.VerifyAssetIndex(ctx, in, true); errorCode(err) != "conflict" {
		close(release)
		t.Fatal("simultaneous resume claimed original", err)
	}
	close(release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}
func TestAssetVerificationPGFreshSourceAndRealmBeforeAndAfter(t *testing.T) {
	for _, kind := range []string{"hash-before", "hash-during", "epoch-before", "epoch-during", "foreign-workspace"} {
		t.Run(kind, func(t *testing.T) {
			s, p, _, in, _ := assetReceiptFixture(t)
			ctx := context.Background()
			engine := assetVerificationEngine{pool: s.Pool}
			hashChange := func() {
				if _, err := s.Pool.Exec(ctx, `UPDATE assets SET sha256=repeat('0',64) WHERE workspace_id=$1`, p.WorkspaceID); err != nil {
					t.Fatal(err)
				}
			}
			epochChange := func() {
				if _, err := s.Pool.Exec(ctx, `UPDATE cache_authority SET data_epoch=data_epoch+1`); err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "hash-before":
				hashChange()
			case "hash-during":
				engine.afterIntent = hashChange
			case "epoch-before":
				epochChange()
			case "epoch-during":
				engine.afterIntent = epochChange
			case "foreign-workspace":
				in.WorkspaceID = domain.ID()
			}
			out, err := engine.verify(ctx, in, false)
			if strings.HasPrefix(kind, "hash") {
				if err != nil || out.State != "failed" || out.ErrorCode == nil || *out.ErrorCode != "SOURCE_CHANGED" {
					t.Fatal(out, err)
				}
			} else if err == nil {
				t.Fatal("wrong source accepted", out)
			}
			if kind == "epoch-during" {
				var state string
				if err = s.Pool.QueryRow(ctx, `SELECT state FROM console_asset_verification_receipts WHERE id=$1`, in.ReceiptID).Scan(&state); err != nil || state != "pending" {
					t.Fatal(state, err)
				}
				if _, err = s.AssetVerificationReceipt(ctx, in.AssetVerificationScope); errorCode(err) != "cache_authority_changed" {
					t.Fatal(err)
				}
				v, err := s.ConsoleObservations(ctx, p)
				if err != nil || len(v.AssetVerifications) != 0 {
					t.Fatal("old realm receipt exposed", v, err)
				}
			}
		})
	}
}
func TestAssetVerificationPGConnectionLossDoesNotLeakSessionLock(t *testing.T) {
	s, _, _, in, _ := assetReceiptFixture(t)
	control := receiptPool(t, s, 2, "asset-receipt-control")
	s.Pool = receiptPool(t, s, 1, "asset-receipt-terminate-owned")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	engine := assetVerificationEngine{pool: s.Pool, afterVerify: func() {
		var stopped bool
		if err := control.QueryRow(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name='asset-receipt-terminate-owned' AND datname=current_database()`).Scan(&stopped); err != nil || !stopped {
			t.Fatal(stopped, err)
		}
	}}
	if _, err := engine.verify(ctx, in, false); err == nil {
		t.Fatal("lost connection declared verified")
	}
	if err := s.Pool.Ping(ctx); err != nil {
		t.Fatal("lost session returned poisoned pool connection", err)
	}
	prior, err := s.AssetVerificationReceipt(ctx, in.AssetVerificationScope)
	if err != nil || prior.State != "pending" {
		t.Fatal(prior, err)
	}
	done, err := s.VerifyAssetIndex(ctx, in, true)
	if err != nil || done.State != "verified" {
		t.Fatal("original session lock leaked", done, err)
	}
}
