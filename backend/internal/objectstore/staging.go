package objectstore

import (
	"context"
	"github.com/minio/minio-go/v7"
	"orafo/internal/domain"
	"strings"
)

// RemovePrefix is deliberately limited to generated upload staging paths.
func (s *S3) RemovePrefix(ctx context.Context, prefix string) error {
	parts := strings.Split(strings.TrimSuffix(prefix, "/"), "/")
	if len(parts) != 3 || !domain.ValidID(parts[0]) || parts[1] != "uploads" || !domain.ValidID(parts[2]) || !strings.HasSuffix(prefix, "/") {
		return domain.E("invalid_path", "只能清理完整的上传暂存范围")
	}
	for object := range s.Client.ListObjects(ctx, s.Bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if object.Err != nil {
			return object.Err
		}
		if e := s.Client.RemoveObject(ctx, s.Bucket, object.Key, minio.RemoveObjectOptions{}); e != nil {
			return e
		}
	}
	return nil
}
