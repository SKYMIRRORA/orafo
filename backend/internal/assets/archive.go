package assets

import (
	"context"
	"errors"
	"image"
	"io"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// StagedArchive owns only its verified temporary file until Publish. Discard
// never removes a content-addressed object, including an older identical file.
type StagedArchive struct {
	mu                    sync.Mutex
	service               *Service
	workspaceID           string
	temp, key, hash, mime string
	name                  string
	size                  int64
	row                   domain.Row
	published, discarded  bool
}

func (a *StagedArchive) Metadata() domain.Row {
	row := make(domain.Row, len(a.row))
	for key, value := range a.row {
		row[key] = value
	}
	return row
}

func (a *StagedArchive) Discard() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.discarded = true
	err := os.Remove(a.temp)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Inspect is read-only. A missing local cache does not disprove a remote write.
func (a *StagedArchive) Inspect(ctx context.Context) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path, err := a.service.Path(a.key)
	if err != nil {
		return false, err
	}
	sum, size, err := objectstore.HashFileContext(ctx, path)
	local := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if local && (sum != a.hash || size != a.size) {
		return false, domain.E("checksum_mismatch", "已有缓存损坏，保留故障现场")
	}
	remote, err := a.service.remote()
	if err != nil {
		return false, err
	}
	if remote != nil {
		return remote.InspectImmutable(ctx, objectstore.Key(a.workspaceID, a.key), a.hash, a.size)
	}
	return local, nil
}

// ZIP import calls Publish only after durable intent and workspace quota
// admission. It is idempotent for this stage, and keeps old CAS bytes.
func (a *StagedArchive) Publish(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.published {
		return nil
	}
	if a.discarded {
		return domain.E("invalid_argument", "项目包临时素材已清理")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s := a.service
	dest, e := s.Path(a.key)
	if e != nil {
		return e
	}
	remote, e := s.remote()
	if e != nil {
		return e
	}
	lock, _ := s.cacheLocks.LoadOrStore(a.key, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	if e = lockCacheContext(ctx, mu); e != nil {
		return e
	}
	defer mu.Unlock()
	if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return e
	}
	existing, size, err := objectstore.HashFileContext(ctx, dest)
	if err == nil && (existing != a.hash || size != a.size) {
		return domain.E("checksum_mismatch", "已有缓存损坏，导入停止以保留故障现场")
	}
	if errors.Is(err, os.ErrNotExist) {
		stagedHash, stagedSize, verifyErr := objectstore.HashFileContext(ctx, a.temp)
		if verifyErr != nil {
			return verifyErr
		}
		if stagedHash != a.hash || stagedSize != a.size {
			return domain.E("checksum_mismatch", "项目包临时素材在发布前发生变化")
		}
		if e = os.Rename(a.temp, dest); e != nil {
			return e
		}
	} else if err != nil {
		return err
	}
	if remote != nil {
		if e = remote.PutFile(ctx, objectstore.Key(a.workspaceID, a.key), dest, a.mime, a.name, a.hash); e != nil {
			return e
		}
	}
	a.published = true
	return nil
}

// StageArchive verifies bytes and metadata without publishing local CAS or S3
// objects. Callers must defer Discard even when a later validation rejects it.
func (s *Service) StageArchive(ctx context.Context, p data.Principal, name, expectedHash string, expectedSize int64, reader io.Reader) (*StagedArchive, error) {
	return s.stageArchive(ctx, p, name, expectedHash, expectedSize, reader, MaxUpload)
}

// PrepareArchive keeps the original immediate-publication contract for callers
// whose admission already happened. ZIP project imports use StageArchive.
func (s *Service) PrepareArchive(ctx context.Context, p data.Principal, name, expectedHash string, expectedSize int64, reader io.Reader) (domain.Row, error) {
	return s.prepareArchive(ctx, p, name, expectedHash, expectedSize, reader, MaxUpload)
}

// PrepareDeliverySource stages a server-built project archive without creating a
// Take. Only the delivery HTTP adapter calls this after building the frozen graph.
func (s *Service) PrepareDeliverySource(ctx context.Context, p data.Principal, name, expectedHash string, expectedSize int64, reader io.Reader) (domain.Row, error) {
	if expectedSize <= 0 || expectedSize > MaxUpload {
		return nil, domain.E("file_too_large", "生成的源工程 ZIP（含索引、正文与条目开销，不压缩）实际大小须为 1 字节至 100 MiB；原件合计预检不能替代最终文件大小校验")
	}
	return s.prepareArchive(ctx, p, name, expectedHash, expectedSize, reader, MaxUpload)
}
func (s *Service) prepareArchive(ctx context.Context, p data.Principal, name, expectedHash string, expectedSize int64, reader io.Reader, limit int64) (domain.Row, error) {
	stage, err := s.stageArchive(ctx, p, name, expectedHash, expectedSize, reader, limit)
	if err != nil {
		return nil, err
	}
	defer stage.Discard()
	if err = stage.Publish(ctx); err != nil {
		return nil, err
	}
	return stage.Metadata(), nil
}

func (s *Service) stageArchive(ctx context.Context, p data.Principal, name, expectedHash string, expectedSize int64, reader io.Reader, limit int64) (*StagedArchive, error) {
	if !data.CanEdit(p) {
		return nil, domain.E("forbidden", "需要编辑权限")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if expectedSize <= 0 || expectedSize > limit {
		return nil, domain.E("file_too_large", "项目包中的单个素材需要为 1 字节至 100 MB")
	}
	if e := os.MkdirAll(s.Root, 0700); e != nil {
		return nil, e
	}
	f, e := os.CreateTemp(s.Root, "archive-asset-*")
	if e != nil {
		return nil, e
	}
	temp := f.Name()
	staged := false
	defer func() {
		if !staged {
			os.Remove(temp)
		}
	}()
	n, e := io.Copy(f, io.LimitReader(reader, expectedSize+1))
	closeErr := f.Close()
	if e != nil {
		return nil, e
	}
	if closeErr != nil {
		return nil, closeErr
	}
	actual, _, e := objectstore.HashFile(temp)
	if e != nil {
		return nil, e
	}
	if n != expectedSize || actual != expectedHash {
		return nil, domain.E("checksum_mismatch", "项目包素材大小或 SHA256 校验失败")
	}
	f, e = os.Open(temp)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	head := make([]byte, 512)
	hn, _ := f.Read(head)
	f.Seek(0, 0)
	mime := http.DetectContentType(head[:hn])
	width, height, duration := 0, 0, int64(0)
	meta := domain.Row{}
	if strings.EqualFold(filepath.Ext(name), ".svg") {
		body, err := io.ReadAll(io.LimitReader(f, (10<<20)+1))
		if err != nil {
			return nil, err
		}
		if err = domain.ValidateBrandSVG(body); err != nil {
			return nil, err
		}
		mime = "image/svg+xml"
		meta = domain.Row{"purpose": "brand-original", "compositionSupported": false}
	} else if strings.HasPrefix(mime, "image/") {
		conf, format, err := image.DecodeConfig(f)
		if err != nil {
			return nil, domain.E("unsupported_format", "项目包图片无法解码")
		}
		if conf.Width > 30000 || conf.Height > 30000 || int64(conf.Width)*int64(conf.Height) > 32_000_000 {
			return nil, domain.E("file_too_large", "项目包图片超出解码上限")
		}
		f.Seek(0, 0)
		if _, _, e = image.Decode(f); e != nil {
			return nil, domain.E("unsupported_format", "项目包图片内容不完整")
		}
		width, height = conf.Width, conf.Height
		meta["format"] = format
	} else if strings.HasPrefix(mime, "audio/") || strings.HasPrefix(mime, "video/") || mime == "application/octet-stream" {
		info, err := probe(ctx, temp)
		if err != nil {
			return nil, err
		}
		mime, width, height, duration, meta = info.mime, info.width, info.height, info.duration, info.metadata
	} else if mime == "application/zip" {
		// An opaque imported ZIP is never unpacked or considered an editable
		// project. Delivery source bindings accept render IDs, never asset IDs.
		meta["format"] = "zip"
	} else if !strings.HasPrefix(mime, "text/plain") {
		return nil, domain.E("unsupported_format", "项目包包含不支持的素材类型")
	}
	f.Close()
	key := filepath.Join(actual[:2], actual)
	row := domain.Row{"name": name, "mime_type": mime, "size": n, "sha256": actual, "storage_key": key, "width": width, "height": height, "duration_ms": duration, "metadata": meta}
	staged = true
	return &StagedArchive{service: s, workspaceID: p.WorkspaceID, temp: temp, key: key, hash: actual, mime: mime, name: name, size: n, row: row}, nil
}
