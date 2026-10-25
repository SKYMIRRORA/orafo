package data

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

// ArchiveObjectPublisher must inspect immutable content, not infer absence from
// a timeout. A repeated explicit import may publish the same bytes at the same key.
type ArchiveObjectPublisher interface {
	Inspect(context.Context, string) (bool, error)
	Publish(context.Context, string) error
}
type archivePublicationKey struct{}
type archivePublication struct {
	conn     *pgxpool.Conn
	id       string
	once     sync.Once
	released bool
	// Test-only fault injection is package-private and never set from HTTP/env.
	commit func(context.Context, pgx.Tx) error
}

func archiveOperationID(p Principal, operation string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:archive:"+p.WorkspaceID+":"+p.UserID+":"+operation)).String()
}
func (a *archivePublication) release() {
	a.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var unlocked bool
		err := a.conn.QueryRow(ctx, `SELECT pg_advisory_unlock(hashtextextended($1,0))`, canonicalCommandLockID(a.id)).Scan(&unlocked)
		// Never return a session with an unconfirmed lock to the pool.
		if err != nil || !unlocked {
			_ = a.conn.Conn().Close(ctx)
		}
		a.conn.Release()
		a.released = true
	})
}
func publicationFrom(ctx context.Context) *archivePublication {
	a, _ := ctx.Value(archivePublicationKey{}).(*archivePublication)
	return a
}
func (s *Store) beginArchive(ctx context.Context) (pgx.Tx, error) {
	if a := publicationFrom(ctx); a != nil {
		return a.conn.Begin(ctx)
	}
	return s.Pool.Begin(ctx)
}
func archiveReservedTx(ctx context.Context, tx pgx.Tx, workspace string) (int64, error) {
	exclude := ""
	if a := publicationFrom(ctx); a != nil {
		exclude = a.id
	}
	var reserved int64
	err := tx.QueryRow(ctx, `SELECT COALESCE(sum(reserved_bytes),0) FROM archive_import_operations WHERE workspace_id=$1 AND id::text<>$2`, workspace, exclude).Scan(&reserved)
	return reserved, err
}
func publicationRole(ctx context.Context, tx pgx.Tx, p Principal) error {
	var role string
	if err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role); err != nil || !editRole(role) {
		return domain.E("forbidden", "成员权限已撤销或只读")
	}
	return nil
}

// ImportProjectWithDurableMediaPublisher keeps a durable quota hold before the
// first publication intent. Graph, command receipt and committed journal share
// one SQL transaction; object storage remains an independent effect.
func (s *Store) ImportProjectWithDurableMediaPublisher(ctx context.Context, p Principal, operation, archiveHash, name string, v domain.Snapshot, prepared map[string]domain.Row, audit json.RawMessage, publisher ArchiveObjectPublisher) (ImportResult, error) {
	out := ImportResult{}
	if !CanEdit(p) {
		return out, domain.E("forbidden", "需要项目导入权限")
	}
	_, err := ValidateArchiveGraph(v)
	if err != nil {
		return out, err
	}
	hashBytes, hashErr := hex.DecodeString(archiveHash)
	if operation == "" || len(operation) > 300 || hashErr != nil || len(hashBytes) != 32 || len(prepared) != len(v.Assets) || len(audit) > 0 && !json.Valid(audit) {
		return out, domain.E("invalid_archive", "导入身份、素材或来源记录无效")
	}
	if len(v.Assets) > 0 && publisher == nil {
		return out, domain.E("invalid_archive", "素材发布器缺失")
	}
	if name == "" {
		name = v.Project.Name + "（导入）"
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 300 {
		return out, domain.E("invalid_argument", "导入项目名称需要 1–300 字节")
	}
	id := archiveOperationID(p, operation)
	request, _ := json.Marshal(domain.Row{"archiveSha256": archiveHash, "name": name})
	fingerprint := Hash(string(request))
	// Bind portable immutable identities, not platform-specific probe metadata
	// or Windows path separators. The archive checksum already binds the graph.
	objectPlan := map[string]domain.Row{}
	for _, asset := range v.Assets {
		source := domain.String(asset, "id")
		row := archivePick(prepared[source], "name", "mime_type", "size", "sha256", "storage_key", "width", "height", "duration_ms")
		row["storage_key"] = strings.ReplaceAll(domain.String(row, "storage_key"), "\\", "/")
		objectPlan[source] = row
	}
	manifest, _ := json.Marshal(objectPlan)
	manifestHash := Hash(string(manifest))
	projectID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(id+":"+v.Project.ID)).String()
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return out, err
	}
	a := &archivePublication{conn: conn, id: id}
	if injected := publicationFrom(ctx); injected != nil {
		a.commit = injected.commit
	}
	if _, err = conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1,0))`, canonicalCommandLockID(id)); err != nil {
		_ = conn.Conn().Close(context.Background())
		conn.Release()
		return out, err
	}
	defer a.release()
	// Admission deliberately has no exclusion: a new operation must reserve all
	// its bytes, and a prior hold is reused rather than admitted a second time.
	tx, err := conn.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.Background())
	if err = publicationRole(ctx, tx, p); err != nil {
		return out, err
	}
	var previous string
	err = tx.QueryRow(ctx, `SELECT request_hash FROM commands WHERE id=$1`, id).Scan(&previous)
	if err == nil {
		if previous != fingerprint {
			return out, domain.E("idempotency_conflict", "导入幂等键已用于其他项目包或名称")
		}
		_ = tx.Rollback(ctx)
		a.release()
		return s.ImportProject(ctx, p, operation, archiveHash, name, v, prepared, audit)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	var state, oldHash, oldManifest string
	err = tx.QueryRow(ctx, `SELECT state,request_hash,manifest_hash FROM archive_import_operations WHERE id=$1`, id).Scan(&state, &oldHash, &oldManifest)
	if err == nil && (oldHash != fingerprint || oldManifest != manifestHash) {
		return out, domain.E("idempotency_conflict", "原导入身份绑定的工程包、素材或名称不同")
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if errors.Is(err, pgx.ErrNoRows) || state == "not_published" {
		if err = admitArchiveStorage(ctx, tx, p.WorkspaceID, v.Assets, prepared); err != nil {
			return out, err
		}
		var incoming int64
		for _, asset := range v.Assets {
			row := prepared[domain.String(asset, "id")]
			raw, _ := json.Marshal(row["size"])
			var size int64
			_ = json.Unmarshal(raw, &size)
			incoming += size
		}
		_, err = tx.Exec(ctx, `INSERT INTO archive_import_operations(id,workspace_id,actor_id,operation_key,request_hash,manifest_hash,archive_sha256,name,project_id,state,reserved_bytes) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'reserved',$10) ON CONFLICT(id) DO UPDATE SET state='reserved',reserved_bytes=EXCLUDED.reserved_bytes,last_error='',updated_at=now()`, id, p.WorkspaceID, p.UserID, operation, fingerprint, manifestHash, archiveHash, name, projectID, incoming)
		if err != nil {
			return out, err
		}
		for _, asset := range v.Assets {
			source := domain.String(asset, "id")
			row := objectPlan[source]
			if _, err = tx.Exec(ctx, `INSERT INTO archive_import_objects(operation_id,source_asset_id,sha256,storage_key,size) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, id, source, domain.String(row, "sha256"), domain.String(row, "storage_key"), int64(domain.Number(row, "size"))); err != nil {
				return out, err
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	fail := func(_ error) (ImportResult, error) {
		bounded, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// No intent means no Publish was entered. Every intent (including absent or
		// unavailable remote observations) retains its complete reservation.
		_, _ = conn.Exec(bounded, `UPDATE archive_import_operations SET state=CASE WHEN EXISTS(SELECT 1 FROM archive_import_objects WHERE operation_id=$1 AND state<>'planned') THEN 'awaiting_reconciliation' ELSE 'not_published' END,reserved_bytes=CASE WHEN EXISTS(SELECT 1 FROM archive_import_objects WHERE operation_id=$1 AND state<>'planned') THEN reserved_bytes ELSE 0 END,last_error='import_unconfirmed',updated_at=now() WHERE id=$1 AND state<>'committed'`, id)
		return out, &domain.Error{Code: "archive_import_unconfirmed", Message: "原导入尚未确认，请按原操作查询；未结素材预留会保留。", Retryable: true, Details: domain.Row{"operationId": operation}}
	}
	for _, asset := range v.Assets {
		source := domain.String(asset, "id")
		intent, e := conn.Begin(ctx)
		if e != nil {
			return fail(e)
		}
		if e = publicationRole(ctx, intent, p); e != nil {
			_ = intent.Rollback(context.Background())
			return fail(e)
		}
		_, e = intent.Exec(ctx, `UPDATE archive_import_objects SET state='publishing',updated_at=now() WHERE operation_id=$1 AND source_asset_id=$2;`, id, source)
		if e == nil {
			_, e = intent.Exec(ctx, `UPDATE archive_import_operations SET state='publishing',updated_at=now() WHERE id=$1`, id)
		}
		if e == nil {
			e = intent.Commit(ctx)
		} else {
			_ = intent.Rollback(context.Background())
		}
		if e != nil {
			return fail(e)
		}
		if publisher == nil {
			return fail(domain.E("invalid_archive", "素材发布器缺失"))
		}
		// The intent is already durable. Hold current membership FOR SHARE over
		// this effect so revocation orders before or after it, never through it.
		effect, e := conn.Begin(ctx)
		if e != nil {
			return fail(e)
		}
		if e = publicationRole(ctx, effect, p); e != nil {
			_ = effect.Rollback(context.Background())
			return fail(e)
		}
		exists, e := publisher.Inspect(ctx, source)
		if e != nil {
			_ = effect.Rollback(context.Background())
			return fail(e)
		}
		if !exists {
			if e = publisher.Publish(ctx, source); e != nil {
				_ = effect.Rollback(context.Background())
				return fail(e)
			}
		}
		if _, e = effect.Exec(ctx, `UPDATE archive_import_objects SET state='published',observed_existing=$3,updated_at=now() WHERE operation_id=$1 AND source_asset_id=$2`, id, source, exists); e != nil {
			_ = effect.Rollback(context.Background())
			return fail(e)
		}
		if e = effect.Commit(ctx); e != nil {
			return fail(e)
		}
	}
	durableCtx := context.WithValue(ctx, archivePublicationKey{}, a)
	out, err = s.ImportProjectWithMediaPublisher(durableCtx, p, operation, archiveHash, name, v, prepared, audit, nil)
	if err == nil {
		return out, nil
	}
	if a.released {
		return out, err
	}
	// Commit may have reached PostgreSQL even if the caller lost its ACK. Read the
	// journal written in that same transaction; never rebuild the project on doubt.
	bounded, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var committed bool
	check := conn.QueryRow(bounded, `SELECT state='committed' AND EXISTS(SELECT 1 FROM commands WHERE id=$1 AND request_hash=$2) FROM archive_import_operations WHERE id=$1`, id, fingerprint).Scan(&committed)
	if check == nil && committed {
		a.release()
		return s.ImportProject(bounded, p, operation, archiveHash, name, v, prepared, audit)
	}
	return fail(err)
}

// Read-only, current-author lookup. A 404 is not proof that an earlier external
// effect did not occur, so clients must preserve the original operation ID.
func (s *Store) ArchiveImportOperation(ctx context.Context, p Principal, operation string) (domain.Row, error) {
	if operation == "" || len(operation) > 300 {
		return nil, domain.E("invalid_argument", "原导入操作身份无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = publicationRole(ctx, tx, p); err != nil {
		return nil, err
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT jsonb_build_object('operationId',operation_key,'archiveSha256',archive_sha256,'name',name,'state',state,'reservedBytes',reserved_bytes,'projectId',CASE WHEN state='committed' THEN project_id ELSE NULL END,'branchId',CASE WHEN state='committed' THEN (SELECT branch_id FROM projects WHERE id=o.project_id) ELSE NULL END,'updatedAt',updated_at,'objects',COALESCE((SELECT jsonb_agg(jsonb_build_object('sourceAssetId',source_asset_id,'sha256',sha256,'storageKey',storage_key,'size',size,'state',state,'observedExisting',observed_existing)) FROM archive_import_objects WHERE operation_id=o.id),'[]'::jsonb)) FROM archive_import_operations o WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`, archiveOperationID(p, operation), p.WorkspaceID, p.UserID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		// Pre-journal successful imports already have authoritative immutable
		// project_imports and command receipts. Preserve their original recovery.
		err = tx.QueryRow(ctx, `SELECT jsonb_build_object('operationId',$4::text,'archiveSha256',i.archive_sha256,'name',c.payload->>'name','state','committed','reservedBytes',0,'projectId',i.project_id,'branchId',c.branch_id,'objects','[]'::jsonb) FROM project_imports i JOIN commands c ON c.id=i.id WHERE i.id=$1 AND i.workspace_id=$2 AND i.imported_by=$3 AND c.type='project.import'`, archiveOperationID(p, operation), p.WorkspaceID, p.UserID, operation).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.E("not_found", "未找到原导入记录；请保留原操作身份")
		}
	}
	if err != nil {
		return nil, err
	}
	var row domain.Row
	err = json.Unmarshal(raw, &row)
	return row, err
}
