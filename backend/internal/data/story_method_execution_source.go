package data

import (
	"context"
	"orafo/internal/domain"

	"github.com/jackc/pgx/v5"
)

// ResolveStoryMethodCapturedSourceTx does not create a second proof or read a
// collaborator's original canonical input. The new invocation must originate
// from this actor's own immutable source admission and current access.
// Caller takes its parent Production lock before any project write lock.
func ResolveStoryMethodCapturedSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, ref domain.StoryMethodSourceRefV1, requireCurrent bool) (domain.StoryMethodSourceSnapshotV1, error) {
	var out domain.StoryMethodSourceSnapshotV1
	if !domain.ValidProjectRecipeID(ref.SourceID) || !domain.ValidSHA256(ref.SnapshotDigest) {
		return out, domain.E("story_method_source_invalid", "原来源身份与摘要不完整")
	}
	if e := storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	receipt, e := readStorySourceReceipt(ctx, tx, ref.SourceID)
	if e != nil {
		return out, e
	}
	if receipt.State != "accepted" || receipt.Snapshot == nil || receipt.Scope != storySourceIdentity(p, project, branch) || receipt.SnapshotDigest != ref.SnapshotDigest {
		return out, domain.E("story_method_source_changed", "原稿来源不属于本次操作者或摘要不一致")
	}
	if requireCurrent {
		current, e := ResolveStoryMethodSourceTx(ctx, tx, p, project, branch, receipt.Request.Source)
		if e != nil {
			return out, e
		}
		digest, e := domain.StoryMethodSnapshotDigest(current)
		if e != nil {
			return out, e
		}
		if digest != receipt.SnapshotDigest {
			return out, domain.E("story_method_source_changed", "原稿或所用素材已变化，请明确核对新的来源")
		}
	}
	return *receipt.Snapshot, nil
}
