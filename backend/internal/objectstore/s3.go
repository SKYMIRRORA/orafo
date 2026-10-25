package objectstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"orafo/internal/domain"
)

type Config struct{ Endpoint, AccessKey, SecretKey, Bucket, Region string }
type S3 struct {
	Client *minio.Client
	Bucket string
	mu     sync.Mutex
	ready  bool
}

func FromEnv() (*S3, error) {
	endpoint := os.Getenv("ORAFO_S3_ENDPOINT")
	if endpoint == "" {
		return nil, nil
	}
	config := Config{Endpoint: endpoint, Bucket: os.Getenv("ORAFO_S3_BUCKET"), Region: os.Getenv("ORAFO_S3_REGION"), AccessKey: os.Getenv("ORAFO_S3_ACCESS_KEY"), SecretKey: os.Getenv("ORAFO_S3_SECRET_KEY")}
	if file := os.Getenv("ORAFO_S3_CREDENTIALS_FILE"); file != "" {
		b, e := os.ReadFile(file)
		if e != nil {
			return nil, domain.E("storage_credentials", "无法读取对象存储凭据文件")
		}
		var doc struct {
			AccessKey  string `json:"accessKey"`
			SecretKey  string `json:"secretKey"`
			Identities []struct {
				Credentials []struct {
					AccessKey string `json:"accessKey"`
					SecretKey string `json:"secretKey"`
				} `json:"credentials"`
			} `json:"identities"`
		}
		if json.Unmarshal(b, &doc) != nil {
			return nil, domain.E("storage_credentials", "对象存储凭据配置无效")
		}
		if doc.AccessKey != "" {
			config.AccessKey = doc.AccessKey
			config.SecretKey = doc.SecretKey
		} else if len(doc.Identities) > 0 && len(doc.Identities[0].Credentials) > 0 {
			config.AccessKey = doc.Identities[0].Credentials[0].AccessKey
			config.SecretKey = doc.Identities[0].Credentials[0].SecretKey
		}
	}
	return New(config)
}
func New(config Config) (*S3, error) {
	u, e := url.Parse(config.Endpoint)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Path != "" && u.Path != "/" {
		return nil, domain.E("storage_config", "S3 endpoint 必须是没有路径和凭据的 http(s) 地址")
	}
	if config.AccessKey == "" || config.SecretKey == "" {
		return nil, domain.E("storage_credentials", "S3 模式需要有效凭据；不能启用匿名素材桶")
	}
	if config.Bucket == "" {
		config.Bucket = "orafo-assets"
	}
	if config.Region == "" {
		config.Region = "us-east-1"
	}
	client, e := minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(config.AccessKey, config.SecretKey, ""), Secure: u.Scheme == "https", Region: config.Region, BucketLookup: minio.BucketLookupPath})
	if e != nil {
		return nil, domain.E("storage_config", "S3 客户端配置无效")
	}
	return &S3{Client: client, Bucket: config.Bucket}, nil
}
func (s *S3) Ensure(ctx context.Context) error {
	if e := lockContext(ctx, &s.mu); e != nil {
		return e
	}
	defer s.mu.Unlock()
	if s.ready {
		return nil
	}
	exists, e := s.Client.BucketExists(ctx, s.Bucket)
	if e != nil {
		return domain.E("storage_unavailable", "S3 存储不可用或没有桶访问权限")
	}
	if !exists {
		if e = s.Client.MakeBucket(ctx, s.Bucket, minio.MakeBucketOptions{}); e != nil {
			return domain.E("storage_unavailable", "S3 素材桶创建失败")
		}
	}
	s.ready = true
	return nil
}
func (s *S3) Ready(ctx context.Context) error {
	if e := s.Ensure(ctx); e != nil {
		return e
	}
	ok, e := s.Client.BucketExists(ctx, s.Bucket)
	if e != nil || !ok {
		return domain.E("storage_unavailable", "S3 素材桶当前不可读")
	}
	return nil
}
func Key(workspaceID, key string) string {
	return workspaceID + "/" + strings.ReplaceAll(key, "\\", "/")
}
func validKey(key string) bool {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return false
	}
	for _, part := range strings.Split(key, "/") {
		if part == ".." || part == "." || part == "" {
			return false
		}
	}
	return true
}
func HashFile(path string) (string, int64, error) {
	return HashFileContext(context.Background(), path)
}
func (s *S3) PutFile(ctx context.Context, key, path, mimeType, name, sum string) error {
	if !validKey(key) {
		return domain.E("invalid_path", "对象存储 key 无效")
	}
	actual, size, e := HashFileContext(ctx, path)
	if e != nil {
		return e
	}
	if actual != sum {
		return domain.E("checksum_mismatch", "待上传文件与不可变资产校验值不符")
	}
	if e = s.Ensure(ctx); e != nil {
		return e
	}
	info, e := s.Client.StatObject(ctx, s.Bucket, key, minio.StatObjectOptions{})
	if e == nil {
		if info.Size != size || info.Metadata.Get("X-Amz-Meta-Sha256") != sum {
			return domain.E("immutable_conflict", "同一不可变存储 key 已存在不同内容")
		}
		return nil
	}
	if minio.ToErrorResponse(e).Code != "NoSuchKey" && minio.ToErrorResponse(e).Code != "NoSuchObject" {
		return domain.E("storage_unavailable", "无法核验对象存储中的素材")
	}
	opts := minio.PutObjectOptions{ContentType: mimeType, ContentDisposition: mime.FormatMediaType("inline", map[string]string{"filename": name}), UserMetadata: map[string]string{"sha256": sum}, PartSize: 16 * 1024 * 1024, NumThreads: 2, SendContentMd5: true}
	opts.SetMatchETagExcept("*")
	_, e = s.Client.FPutObject(ctx, s.Bucket, key, path, opts)
	if e != nil {
		info, check := s.Client.StatObject(ctx, s.Bucket, key, minio.StatObjectOptions{})
		if check == nil && info.Size == size && info.Metadata.Get("X-Amz-Meta-Sha256") == sum {
			return nil
		}
		remote := minio.ToErrorResponse(e)
		return &domain.Error{Code: "storage_unavailable", Message: "不可变素材上传未确认，请重试同一操作", Retryable: true, Details: domain.Row{"providerCode": remote.Code, "providerStatus": remote.StatusCode}}
	}
	return nil
}
func (s *S3) Materialize(ctx context.Context, key, path, sum string, size int64) error {
	if !validKey(key) {
		return domain.E("invalid_path", "对象存储 key 无效")
	}
	obj, e := s.Client.GetObject(ctx, s.Bucket, key, minio.GetObjectOptions{})
	if e != nil {
		return domain.E("storage_unavailable", "无法读取对象存储素材")
	}
	defer obj.Close()
	info, e := obj.Stat()
	if e != nil {
		return domain.E("asset_missing", "对象存储中的素材不存在或不可读")
	}
	if info.Size != size {
		return domain.E("checksum_mismatch", "对象存储素材大小与登记记录不符")
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(obj, size+1))
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		os.Remove(path)
		return domain.E("storage_unavailable", "素材下载中断，可安全重试")
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != sum {
		os.Remove(path)
		return domain.E("checksum_mismatch", "远端素材校验失败，已拒绝损坏内容")
	}
	return nil
}

// InspectImmutable verifies actual bytes. Absence is an observation, never a
// reason to release a publication hold or delete a potentially shared object.
func (s *S3) InspectImmutable(ctx context.Context, key, sum string, size int64) (bool, error) {
	if !validKey(key) {
		return false, domain.E("invalid_path", "对象存储 key 无效")
	}
	if err := s.Ensure(ctx); err != nil {
		return false, err
	}
	info, err := s.Client.StatObject(ctx, s.Bucket, key, minio.StatObjectOptions{})
	if err != nil {
		code := minio.ToErrorResponse(err).Code
		if code == "NoSuchKey" || code == "NoSuchObject" {
			return false, nil
		}
		return false, domain.E("storage_unavailable", "无法核对原发布对象")
	}
	if info.Size != size || info.Metadata.Get("X-Amz-Meta-Sha256") != sum {
		return false, domain.E("immutable_conflict", "原发布对象与不可变登记不符")
	}
	obj, err := s.Client.GetObject(ctx, s.Bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return false, err
	}
	defer obj.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(obj, size+1))
	if err != nil {
		return false, err
	}
	if n != size || hex.EncodeToString(hash.Sum(nil)) != sum {
		return false, domain.E("checksum_mismatch", "原发布对象内容校验失败")
	}
	return true, nil
}
func (s *S3) PresignGet(ctx context.Context, key string, expiry time.Duration) (*url.URL, error) {
	if !validKey(key) || expiry < time.Second || expiry > time.Hour {
		return nil, domain.E("invalid_argument", "签名素材请求无效")
	}
	return s.Client.PresignedGetObject(ctx, s.Bucket, key, expiry, nil)
}
func IsMissing(err error) bool { return errors.Is(err, os.ErrNotExist) }

// CompleteMultipart verifies the exact requested bytes. A repeated complete is
// reconciled against the committed object instead of beginning another upload.
func (s *S3) CompleteMultipart(ctx context.Context, key, uploadID string, parts []minio.CompletePart, sum string, size int64) (minio.UploadInfo, error) {
	core := minio.Core{Client: s.Client}
	info, completeErr := core.CompleteMultipartUpload(ctx, s.Bucket, key, uploadID, parts, minio.PutObjectOptions{})
	object, e := s.Client.GetObject(ctx, s.Bucket, key, minio.GetObjectOptions{})
	if e != nil {
		return info, domain.E("storage_unavailable", "分段上传完成结果未确认")
	}
	defer object.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(object, size+1))
	if e != nil || n != size || hex.EncodeToString(h.Sum(nil)) != sum {
		if completeErr != nil {
			return info, domain.E("storage_unavailable", "分段上传未完成或结果仍需核对")
		}
		return info, domain.E("checksum_mismatch", "分段上传结果与输入校验值不符")
	}
	if completeErr != nil {
		stat, e := object.Stat()
		if e != nil {
			return info, e
		}
		info = minio.UploadInfo{Bucket: s.Bucket, Key: key, ETag: stat.ETag, Size: stat.Size}
	}
	return info, nil
}
