package data

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// ExecuteAssetUploadWithPublisher is the verified legacy multipart adapter.
// Ordinary provider and resumable registration keep their existing authority
// and reservations; HTTP cannot construct this bridge or supply its publisher.
func (s *Store) ExecuteAssetUploadWithPublisher(ctx context.Context, p Principal, c domain.Command, publish func(context.Context) error) (domain.Result, error) {
	if (c.Type != "asset.import" && c.Type != "asset.auxiliary") || publish == nil {
		return domain.Result{}, domain.E("invalid_argument", "上传发布必须对应已验证的原素材登记命令")
	}
	input, err := payload(c, "asset", "take", "entity")
	if err != nil {
		return domain.Result{}, err
	}
	asset := domain.DecodeRow(input["asset"])
	var size int64
	raw, err := json.Marshal(asset["size"])
	if err != nil || json.Unmarshal(raw, &size) != nil || size <= 0 || !domain.ValidID(domain.String(asset, "id")) || !domain.ValidSHA256(domain.String(asset, "sha256")) {
		return domain.Result{}, domain.E("invalid_argument", "上传原件的身份、完整摘要或字节数无效")
	}
	sum := domain.String(asset, "sha256")
	if strings.ReplaceAll(domain.String(asset, "storage_key"), "\\", "/") != sum[:2]+"/"+sum {
		return domain.Result{}, domain.E("invalid_argument", "上传原件必须使用已验证的内容地址")
	}
	return s.execute(ctx, p, c, &assetUploadPublicationBridge{asset: asset, size: size, publish: publish})
}

type assetUploadPublicationBridge struct {
	asset   domain.Row
	size    int64
	publish func(context.Context) error
}

func (b *assetUploadPublicationBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, _ domain.Command) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "orafo.upload:workspace:"+p.WorkspaceID)
	return err
}

func (b *assetUploadPublicationBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, _ domain.Row) error {
	// The original exact command receipt has already replayed, before admission.
	if err := rejectReservedDomainCommand(ctx, tx, c.CommandID); err != nil {
		return err
	}
	usage, err := capacityUsageTx(ctx, tx, p.WorkspaceID)
	if err != nil {
		return err
	}
	// Count every new row, even when the CAS bytes already exist. This adapter
	// owns no resumable reservation; all existing live reservations remain held.
	if usage.StorageUsedBytes > usage.StorageBytesEffective || usage.StorageReservedBytes > usage.StorageBytesEffective-usage.StorageUsedBytes || b.size > usage.StorageBytesEffective-usage.StorageUsedBytes-usage.StorageReservedBytes {
		return domain.E("storage_quota_exceeded", "工作室可用空间不足，请减少待上传内容或联系所有者调整额度")
	}
	return nil
}

func (*assetUploadPublicationBridge) prepare(*commandTx) {}

func (b *assetUploadPublicationBridge) verifyChanges(x *commandTx) error {
	count := 0
	for _, change := range x.changes {
		if change.ResourceType != "asset" {
			continue
		}
		count++
		if change.Before != nil || change.ResourceID != domain.String(b.asset, "id") || domain.String(change.After, "sha256") != domain.String(b.asset, "sha256") || domain.Number(change.After, "size") != float64(b.size) {
			return domain.E("invalid_argument", "上传只能登记本次已经验证并准入的原件")
		}
	}
	if count != 1 {
		return domain.E("invalid_argument", "上传必须精确登记一份已验证原件")
	}
	return nil
}

// The existing finish hook runs after all domain validation and command/event
// SQL, immediately before Commit. A publication error rolls back those rows.
// CAS/S3 and PostgreSQL are separate effects: an unknown remote/Commit result
// must retain the original operation identity, never delete older CAS bytes.
func (b *assetUploadPublicationBridge) finish(ctx context.Context, _ pgx.Tx, _ Principal, _ domain.Command, _ []byte, _ domain.Result) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return b.publish(ctx)
}
