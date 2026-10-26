// backup-assets copies committed S3 assets using the same immutable contract as the application.
// It never reads credentials from Codex configuration or prints credential values.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"orafo/internal/assetverify"
	"orafo/internal/data"
	"orafo/internal/objectstore"
)

type asset struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Key         string `json:"storage_key"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	MIME        string `json:"mime_type"`
	Name        string `json:"name"`
}

var workspacePattern = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)
var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var restoreBucketPattern = regexp.MustCompile(`^orafo-restore-[a-z0-9-]{8,45}$`)

func main() {
	mode := flag.String("mode", "verify", "download, materialize-existing, upload-new-bucket, or verify")
	index := flag.String("index", "", "committed asset index JSON")
	root := flag.String("root", "", "S3 snapshot object directory")
	bucket := flag.String("bucket", "", "new orafo-restore-* bucket, upload only")
	receiptAction := flag.String("receipt-action", "", "explicit record, query, or resume; verify mode only")
	receiptID := flag.String("receipt-id", "", "original caller-persisted verification UUID")
	workspace := flag.String("workspace-id", "", "exact single workspace for a provided-index receipt")
	authority := flag.String("authority-id", "", "original database cache authority UUID")
	epoch := flag.String("data-epoch", "", "original database data epoch")
	flag.Parse()
	if *receiptAction != "" {
		scope := data.AssetVerificationScope{ReceiptID: *receiptID, WorkspaceID: *workspace, AuthorityID: *authority, DataEpoch: *epoch}
		if *mode != "verify" || *bucket != "" {
			fmt.Fprintln(os.Stderr, "Receipt operations accept verify mode only; no upload, download or restore.")
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		url := os.Getenv("DATABASE_URL")
		if url == "" {
			fmt.Fprintln(os.Stderr, "DATABASE_URL is required for explicit receipt operations.")
			os.Exit(2)
		}
		store, err := data.Open(ctx, url)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Receipt service unavailable; preserve the original ID and query its record.")
			os.Exit(2)
		}
		defer store.Pool.Close()
		out, err := runReceipt(ctx, store, *receiptAction, scope, *index, *root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Verification receipt unresolved or refused; preserve the original ID and proof, and query the original record. No automatic retry.")
			os.Exit(2)
		}
		_ = json.NewEncoder(os.Stdout).Encode(out)
		if out.State != "verified" {
			os.Exit(1)
		}
		return
	}
	if *receiptID != "" || *workspace != "" || *authority != "" || *epoch != "" {
		fmt.Fprintln(os.Stderr, "Receipt identity requires an explicit receipt-action.")
		os.Exit(1)
	}
	if err := run(*mode, *index, *root, *bucket); err != nil {
		fmt.Fprintln(os.Stderr, "Asset snapshot failed:", err)
		os.Exit(1)
	}
}

func runReceipt(ctx context.Context, store *data.Store, action string, scope data.AssetVerificationScope, index, root string) (data.AssetVerificationReceipt, error) {
	if action == "query" {
		if index != "" || root != "" {
			return data.AssetVerificationReceipt{}, fmt.Errorf("query never reads local files")
		}
		return store.AssetVerificationReceipt(ctx, scope)
	}
	if action != "record" && action != "resume" {
		return data.AssetVerificationReceipt{}, fmt.Errorf("unsupported receipt action")
	}
	f, err := os.Open(index)
	if err != nil {
		return data.AssetVerificationReceipt{}, fmt.Errorf("index unavailable")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, assetverify.MaxIndexBytes+1))
	if err != nil {
		return data.AssetVerificationReceipt{}, fmt.Errorf("index unavailable")
	}
	return store.VerifyAssetIndex(ctx, data.AssetVerificationInput{AssetVerificationScope: scope, Index: raw, Root: root}, action == "resume")
}

func run(mode, index, root, bucket string) error {
	if mode != "download" && mode != "materialize-existing" && mode != "upload-new-bucket" && mode != "verify" {
		return fmt.Errorf("unsupported mode")
	}
	if index == "" || root == "" {
		return fmt.Errorf("index and root are required")
	}
	b, err := os.ReadFile(index)
	if err != nil {
		return fmt.Errorf("cannot read asset index")
	}
	var assets []asset
	if json.Unmarshal(b, &assets) != nil {
		return fmt.Errorf("invalid asset index")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	for _, a := range assets {
		if !workspacePattern.MatchString(a.WorkspaceID) || !hashPattern.MatchString(a.SHA256) || a.Size < 1 || strings.ReplaceAll(a.Key, `\`, "/") != a.SHA256[:2]+"/"+a.SHA256 {
			return fmt.Errorf("asset %s has an invalid immutable storage key", a.ID)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	var remote *objectstore.S3
	if mode != "verify" {
		if mode == "upload-new-bucket" {
			if !restoreBucketPattern.MatchString(bucket) {
				return fmt.Errorf("restore bucket must be a new orafo-restore-* name")
			}
			if bucket == os.Getenv("ORAFO_S3_BUCKET") {
				return fmt.Errorf("refusing to restore into source bucket")
			}
			os.Setenv("ORAFO_S3_BUCKET", bucket)
		}
		remote, err = objectstore.FromEnv()
		if err != nil || remote == nil {
			return fmt.Errorf("configure ORAFO_S3_ENDPOINT and application S3 credentials")
		}
		if mode == "upload-new-bucket" {
			exists, e := remote.Client.BucketExists(ctx, bucket)
			if e != nil {
				return fmt.Errorf("cannot verify that restore bucket is new")
			}
			if exists {
				return fmt.Errorf("restore bucket already exists; choose a new name")
			}
			if e = remote.Client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); e != nil {
				return fmt.Errorf("cannot create new restore bucket")
			}
		}
	}
	seen := map[string]bool{}
	for _, a := range assets {
		key := objectstore.Key(a.WorkspaceID, a.Key)
		if seen[key] {
			continue
		}
		seen[key] = true
		path := filepath.Join(root, filepath.FromSlash(key))
		if mode == "materialize-existing" {
			path = filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(a.Key, `\`, "/")))
		}
		if mode == "download" {
			if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			if err = remote.Materialize(ctx, key, path, a.SHA256, a.Size); err != nil {
				return fmt.Errorf("cannot snapshot asset %s: %w", a.ID, err)
			}
		}
		actual, size, e := objectstore.HashFile(path)
		if e != nil || actual != a.SHA256 || size != a.Size {
			return fmt.Errorf("asset %s failed checksum or size verification", a.ID)
		}
		if mode == "upload-new-bucket" || mode == "materialize-existing" {
			if err = remote.PutFile(ctx, key, path, a.MIME, a.Name, a.SHA256); err != nil {
				return fmt.Errorf("cannot restore asset %s: %w", a.ID, err)
			}
			// Read each restored object back. A successful upload alone is insufficient evidence.
			temp, e := os.CreateTemp("", "orafo-restore-check-*")
			if e != nil {
				return e
			}
			tempPath := temp.Name()
			temp.Close()
			os.Remove(tempPath)
			e = remote.Materialize(ctx, key, tempPath, a.SHA256, a.Size)
			os.Remove(tempPath)
			if e != nil {
				return fmt.Errorf("restored object readback failed for asset %s", a.ID)
			}
		}
	}
	fmt.Printf("Verified %d committed asset records (%d immutable objects), mode=%s\n", len(assets), len(seen), mode)
	return nil
}
