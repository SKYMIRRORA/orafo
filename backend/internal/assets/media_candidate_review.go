package assets

import (
	"context"
	"os"
	"sync"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// VerifyMediaCandidateBytes never re-enters the database while a command holds
// its transaction. Missing/corrupt cache bytes remain unavailable; a review is
// not permission to download, repair or replace them.
func (s *Service) VerifyMediaCandidateBytes(ctx context.Context, row domain.Row) error {
	size := int64(domain.Number(row, "size"))
	if size < 1 || size > domain.MediaCandidateReviewMaxBytes {
		return domain.E("media_review_source_too_large", "人审素材须在128MiB以内")
	}
	key := domain.String(row, "storage_key")
	path, e := s.Path(key)
	if e != nil {
		return e
	}
	lock, _ := s.cacheLocks.LoadOrStore(key, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	if e = lockCacheContext(ctx, mu); e != nil {
		return e
	}
	defer mu.Unlock()
	info, e := os.Stat(path)
	if e != nil || !info.Mode().IsRegular() {
		return domain.E("media_review_source_unavailable", "原媒体实件不可读")
	}
	if info.Size() != size || info.Size() > domain.MediaCandidateReviewMaxBytes {
		return domain.E("media_review_source_changed", "原媒体实件长度已变化")
	}
	sum, actual, e := objectstore.HashFileContext(ctx, path)
	if e != nil {
		return domain.E("media_review_source_unavailable", "原媒体实件不可读，请先恢复原件后重新核对")
	}
	if actual != size || sum != domain.String(row, "sha256") {
		return domain.E("media_review_source_changed", "原媒体实件字节或SHA已变化，未沿登记信息继续")
	}
	return nil
}
