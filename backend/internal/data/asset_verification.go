package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assetverify"
	"orafo/internal/domain"
)

type AssetVerificationScope struct {
	ReceiptID   string `json:"receiptId"`
	AuthorityID string `json:"authorityId"`
	DataEpoch   string `json:"dataEpoch"`
	WorkspaceID string `json:"workspaceId"`
}
type AssetVerificationReceipt struct {
	AssetVerificationScope
	Kind        string     `json:"kind"`
	Coverage    string     `json:"coverage"`
	State       string     `json:"state"`
	RecordCount int        `json:"recordCount"`
	ObjectCount int        `json:"objectCount"`
	TotalBytes  string     `json:"totalBytes"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
	ErrorCode   *string    `json:"errorCode"`
}
type AssetVerificationInput struct {
	AssetVerificationScope
	Index []byte
	Root  string
}

func validAssetVerificationScope(in AssetVerificationScope) bool {
	n, err := strconv.ParseInt(in.DataEpoch, 10, 64)
	return assetverify.ValidID(in.ReceiptID) && assetverify.ValidID(in.AuthorityID) && assetverify.ValidID(in.WorkspaceID) && err == nil && n > 0 && strconv.FormatInt(n, 10) == in.DataEpoch
}

const assetVerificationColumns = `id::text,authority_id::text,data_epoch::text,workspace_id::text,state,record_count,object_count,total_bytes::text,started_at,finished_at,error_code`

func scanAssetVerification(row pgx.Row) (v AssetVerificationReceipt, err error) {
	v.Kind, v.Coverage = "provided_index_local_bytes", "provided_index"
	err = row.Scan(&v.ReceiptID, &v.AuthorityID, &v.DataEpoch, &v.WorkspaceID, &v.State, &v.RecordCount, &v.ObjectCount, &v.TotalBytes, &v.StartedAt, &v.FinishedAt, &v.ErrorCode)
	return
}
func assetVerificationProof(ctx context.Context, tx pgx.Tx, scope AssetVerificationScope) error {
	if err := requireCacheAuthority(ctx, tx, scope.AuthorityID, scope.DataEpoch); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workspaces WHERE id=$1)`, scope.WorkspaceID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return domain.E("not_found", "原核验工作室不可核对")
	}
	return nil
}

// This internal read requires the original source proof. It never examines
// local files and a missing result never authorizes another record operation.
func (s *Store) AssetVerificationReceipt(ctx context.Context, scope AssetVerificationScope) (AssetVerificationReceipt, error) {
	if !validAssetVerificationScope(scope) {
		return AssetVerificationReceipt{}, domain.E("invalid_argument", "原核验身份无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return AssetVerificationReceipt{}, err
	}
	defer tx.Rollback(ctx)
	if err = assetVerificationProof(ctx, tx, scope); err != nil {
		return AssetVerificationReceipt{}, err
	}
	v, err := scanAssetVerification(tx.QueryRow(ctx, `SELECT `+assetVerificationColumns+` FROM console_asset_verification_receipts WHERE id=$1 AND authority_id=$2 AND data_epoch=$3 AND workspace_id=$4`, scope.ReceiptID, scope.AuthorityID, scope.DataEpoch, scope.WorkspaceID))
	if err != nil {
		return v, err
	}
	return v, tx.Commit(ctx)
}

// Private fault hooks exercise actual commits and source races in PG tests;
// no caller can publish an arbitrary JSON success claim or replace verification.
type assetVerificationEngine struct {
	pool        *pgxpool.Pool
	commit      func(context.Context, pgx.Tx, string) error
	afterIntent func()
	afterVerify func()
}

func (e assetVerificationEngine) commitTx(ctx context.Context, tx pgx.Tx, phase string) error {
	if e.commit != nil {
		return e.commit(ctx, tx, phase)
	}
	return tx.Commit(ctx)
}

// Record is first-attempt only. A pending original is returned unchanged;
// only an explicit resume=true permits rechecking its same index and directory.
func (s *Store) VerifyAssetIndex(ctx context.Context, in AssetVerificationInput, resume bool) (AssetVerificationReceipt, error) {
	return (assetVerificationEngine{pool: s.Pool}).verify(ctx, in, resume)
}
func (e assetVerificationEngine) verify(ctx context.Context, in AssetVerificationInput, resume bool) (out AssetVerificationReceipt, err error) {
	if !validAssetVerificationScope(in.AssetVerificationScope) {
		return out, domain.E("invalid_argument", "原核验身份无效")
	}
	index, err := assetverify.Parse(in.Index, in.WorkspaceID)
	if err != nil {
		return out, err
	}
	root, rootDigest, err := assetverify.RootIdentity(in.Root)
	if err != nil {
		return out, err
	}
	raw, _ := json.Marshal([]string{"provided-index-local-bytes-v1", in.AuthorityID, in.DataEpoch, in.WorkspaceID, index.Digest, rootDigest})
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	conn, err := e.pool.Acquire(ctx)
	if err != nil {
		return out, err
	}
	var locked bool
	err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1,0))`, "asset-verification:"+in.ReceiptID).Scan(&locked)
	if err != nil || !locked {
		if err != nil {
			closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = conn.Hijack().Close(closeCtx)
			return out, err
		}
		conn.Release()
		return out, domain.E("conflict", "原核验正在进行，请只查询原回执")
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		var released bool
		unlockErr := conn.QueryRow(unlockCtx, `SELECT pg_advisory_unlock(hashtextextended($1,0))`, "asset-verification:"+in.ReceiptID).Scan(&released)
		if unlockErr != nil || !released {
			_ = conn.Hijack().Close(unlockCtx)
			if err == nil {
				err = domain.E("asset_verification_unknown", "原核验结果需按原编号查询")
			}
		} else {
			conn.Release()
		}
	}()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.Background())
	if err = assetVerificationProof(ctx, tx, in.AssetVerificationScope); err != nil {
		return out, err
	}
	var priorDigest string
	err = tx.QueryRow(ctx, `SELECT request_digest FROM console_asset_verification_receipts WHERE id=$1 FOR UPDATE`, in.ReceiptID).Scan(&priorDigest)
	if err == nil {
		if priorDigest != digest {
			return out, domain.E("conflict", "原核验编号已绑定另一份清单、目录或数据身份")
		}
		out, err = scanAssetVerification(tx.QueryRow(ctx, `SELECT `+assetVerificationColumns+` FROM console_asset_verification_receipts WHERE id=$1`, in.ReceiptID))
		if err != nil {
			return out, err
		}
		if out.State != "pending" || !resume {
			return out, tx.Commit(ctx)
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		if resume {
			return out, domain.E("not_found", "未找到原核验回执；不会新建替代核验")
		}
		_, err = tx.Exec(ctx, `INSERT INTO console_asset_verification_receipts(id,authority_id,data_epoch,workspace_id,request_digest,index_digest,record_count,object_count,total_bytes,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'pending')`, in.ReceiptID, in.AuthorityID, in.DataEpoch, in.WorkspaceID, digest, index.Digest, len(index.Entries), index.ObjectCount, index.TotalBytes)
		if err != nil {
			return out, err
		}
		out, err = scanAssetVerification(tx.QueryRow(ctx, `SELECT `+assetVerificationColumns+` FROM console_asset_verification_receipts WHERE id=$1`, in.ReceiptID))
		if err != nil {
			return out, err
		}
	} else {
		return out, err
	}
	if err = checkAssetVerificationRows(ctx, tx, index); err != nil {
		if !errors.Is(err, errAssetVerificationSource) {
			return out, err
		}
		out, err = finishAssetVerification(ctx, tx, in.ReceiptID, "SOURCE_CHANGED")
		if err != nil {
			return out, err
		}
		return out, e.commitTx(ctx, tx, "intent")
	}
	if err = e.commitTx(ctx, tx, "intent"); err != nil {
		return out, err
	}
	if e.afterIntent != nil {
		e.afterIntent()
	}
	verifyErr := assetverify.Verify(ctx, root, index)
	if e.afterVerify != nil {
		e.afterVerify()
	}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	// File hashing holds no SQL transaction; all DB work still uses this same
	// acquired connection, including MaxConns=1, without borrowing the Pool.
	final, err := conn.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer final.Rollback(context.Background())
	if err = assetVerificationProof(ctx, final, in.AssetVerificationScope); err != nil {
		return out, err
	}
	code := ""
	if verifyErr != nil {
		var ve *assetverify.Error
		if !errors.As(verifyErr, &ve) {
			return out, verifyErr
		}
		code = ve.Code
	}
	if err = checkAssetVerificationRows(ctx, final, index); err != nil {
		if !errors.Is(err, errAssetVerificationSource) {
			return out, err
		}
		code = "SOURCE_CHANGED"
	}
	finished, err := finishAssetVerification(ctx, final, in.ReceiptID, code)
	if err != nil {
		return out, err
	}
	if err = e.commitTx(ctx, final, "final"); err != nil {
		return out, err
	}
	return finished, nil
}

var errAssetVerificationSource = errors.New("asset verification source changed")

func checkAssetVerificationRows(ctx context.Context, tx pgx.Tx, index assetverify.Index) error {
	raw, _ := json.Marshal(index.Entries)
	var count int
	err := tx.QueryRow(ctx, `WITH matched AS (SELECT a.id FROM jsonb_to_recordset($1::jsonb) AS x(id uuid,workspace_id uuid,storage_key text,sha256 text,size bigint) JOIN assets a ON a.id=x.id AND a.workspace_id=x.workspace_id AND a.storage_key=x.storage_key AND a.sha256=x.sha256 AND a.size=x.size FOR SHARE OF a) SELECT count(*) FROM matched`, raw).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(index.Entries) {
		return errAssetVerificationSource
	}
	return nil
}
func finishAssetVerification(ctx context.Context, tx pgx.Tx, id, code string) (AssetVerificationReceipt, error) {
	state := "verified"
	var failure any
	if code != "" {
		state, failure = "failed", code
	}
	return scanAssetVerification(tx.QueryRow(ctx, `UPDATE console_asset_verification_receipts SET state=$2,error_code=$3,finished_at=clock_timestamp() WHERE id=$1 AND state='pending' RETURNING `+assetVerificationColumns, id, state, failure))
}

func readConsoleAssetVerifications(ctx context.Context, tx pgx.Tx, workspace string) ([]AssetVerificationReceipt, error) {
	out := []AssetVerificationReceipt{}
	authority, epoch, err := readCacheAuthority(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+assetVerificationColumns+` FROM console_asset_verification_receipts WHERE workspace_id=$1 AND authority_id=$2 AND data_epoch=$3 ORDER BY started_at DESC,id LIMIT 10`, workspace, authority, epoch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		v, err := scanAssetVerification(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
