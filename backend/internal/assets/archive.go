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

// PrepareArchive verifies bytes and stages immutable content without creating any
// domain rows. The archive service commits all project facts in one transaction.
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
	if !data.CanEdit(p) {
		return nil, domain.E("forbidden", "需要编辑权限")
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
	defer os.Remove(temp)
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
	dest, e := s.Path(key)
	if e != nil {
		return nil, e
	}
	lock, _ := s.cacheLocks.LoadOrStore(key, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return nil, e
	}
	existing, size, err := objectstore.HashFile(dest)
	if err == nil && (existing != actual || size != n) {
		return nil, domain.E("checksum_mismatch", "已有缓存损坏，导入停止以保留故障现场")
	}
	if errors.Is(err, os.ErrNotExist) {
		if e = os.Rename(temp, dest); e != nil {
			return nil, e
		}
	} else if err != nil {
		return nil, err
	}
	remote, e := s.remote()
	if e != nil {
		return nil, e
	}
	if remote != nil {
		if e = remote.PutFile(ctx, objectstore.Key(p.WorkspaceID, key), dest, mime, name, actual); e != nil {
			return nil, e
		}
	}
	return domain.Row{"name": name, "mime_type": mime, "size": n, "sha256": actual, "storage_key": key, "width": width, "height": height, "duration_ms": duration, "metadata": meta}, nil
}
