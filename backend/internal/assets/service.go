package assets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

const MaxUpload int64 = 100 * 1024 * 1024

type Service struct {
	Store       *data.Store
	Root        string
	ObjectStore *objectstore.S3
	remoteOnce  sync.Once
	remoteErr   error
	cacheLocks  sync.Map
}

func (s *Service) Path(key string) (string, error) {
	// Stored keys can originate on Windows even when this reader runs on Linux.
	key = strings.ReplaceAll(key, "\\", "/")
	if key == "" || strings.ContainsRune(key, 0) || strings.HasPrefix(key, "/") || filepath.IsAbs(key) || filepath.VolumeName(key) != "" || len(key) >= 2 && key[1] == ':' {
		return "", domain.E("invalid_path", "素材存储路径无效")
	}
	root, e := filepath.Abs(s.Root)
	if e != nil {
		return "", e
	}
	p, e := filepath.Abs(filepath.Join(root, filepath.FromSlash(key)))
	if e != nil {
		return "", e
	}
	rel, e := filepath.Rel(root, p)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", domain.E("invalid_path", "素材存储路径无效")
	}
	return p, nil
}
func (s *Service) Register(ctx context.Context, p data.Principal, projectID, entityID, name, mime string, reader io.Reader) (domain.Asset, domain.Take, error) {
	return s.RegisterOperation(ctx, p, projectID, entityID, domain.ID(), name, mime, reader)
}
func (s *Service) RegisterOperation(ctx context.Context, p data.Principal, projectID, entityID, operationID, name, mime string, reader io.Reader) (domain.Asset, domain.Take, error) {
	return s.RegisterOperationWithProvenance(ctx, p, projectID, entityID, operationID, name, mime, reader, nil)
}
func (s *Service) RegisterOperationWithProvenance(ctx context.Context, p data.Principal, projectID, entityID, operationID, name, mime string, reader io.Reader, provenance domain.Row) (domain.Asset, domain.Take, error) {
	return s.RegisterOperationInBranchWithProvenance(ctx, p, projectID, "", entityID, operationID, name, mime, reader, provenance)
}
func (s *Service) RegisterOperationInBranch(ctx context.Context, p data.Principal, projectID, branchID, entityID, operationID, name, mime string, reader io.Reader) (domain.Asset, domain.Take, error) {
	return s.RegisterOperationInBranchWithProvenance(ctx, p, projectID, branchID, entityID, operationID, name, mime, reader, nil)
}
func (s *Service) RegisterOperationInBranchWithProvenance(ctx context.Context, p data.Principal, projectID, branchID, entityID, operationID, name, mime string, reader io.Reader, provenance domain.Row) (domain.Asset, domain.Take, error) {
	return s.registerBounded(ctx, p, projectID, branchID, entityID, operationID, name, mime, reader, provenance, MaxUpload, "", "")
}

// RegisterResumable accepts only an already assembled upload, with its frozen
// hash, byte limit and media class verified again before publishing any Asset.
func (s *Service) RegisterResumable(ctx context.Context, p data.Principal, projectID, branchID, entityID, operationID, name, mime string, reader io.Reader, limit int64, sum, kind string) (domain.Asset, domain.Take, error) {
	return s.registerBounded(ctx, p, projectID, branchID, entityID, operationID, name, mime, reader, domain.Row{"uploadSessionId": operationID, "source": "resumable_upload"}, limit, sum, kind)
}

func (s *Service) registerBounded(ctx context.Context, p data.Principal, projectID, branchID, entityID, operationID, name, mime string, reader io.Reader, provenance domain.Row, limit int64, expectedHash, expectedKind string) (domain.Asset, domain.Take, error) {
	var asset domain.Asset
	var take domain.Take
	provenanceBytes, e := json.Marshal(provenance)
	if e != nil || len(provenanceBytes) > 128*1024 {
		return asset, take, domain.E("invalid_argument", "生成来源信息必须为不超过 128 KB 的 JSON")
	}
	if e := s.Store.CheckProject(ctx, p, projectID); e != nil {
		return asset, take, e
	}
	if !data.CanEdit(p) {
		return asset, take, domain.E("forbidden", "需要素材上传权限")
	}
	if e := os.MkdirAll(s.Root, 0700); e != nil {
		return asset, take, e
	}
	tmp, e := os.CreateTemp(s.Root, "upload-*")
	if e != nil {
		return asset, take, e
	}
	temp := tmp.Name()
	defer os.Remove(temp)
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(reader, limit+1))
	tmp.Close()
	if e != nil {
		return asset, take, e
	}
	if n == 0 || n > limit {
		return asset, take, domain.E("file_too_large", "素材大小超过本次上传允许范围")
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if expectedHash != "" && sum != expectedHash {
		return asset, take, domain.E("checksum_mismatch", "完整文件与原件校验值不符")
	}
	f, e := os.Open(temp)
	if e != nil {
		return asset, take, e
	}
	head := make([]byte, 512)
	hn, _ := f.Read(head)
	f.Seek(0, 0)
	detected := http.DetectContentType(head[:hn])
	mime = detected
	width, height := 0, 0
	duration := int64(0)
	meta := domain.Row{}
	if expectedKind == "brand-svg" {
		if !strings.EqualFold(filepath.Ext(name), ".svg") {
			f.Close()
			return asset, take, domain.E("unsupported_format", "SVG 原件文件名需保留 .svg 扩展名，以便原件归档与恢复")
		}
		body, er := io.ReadAll(io.LimitReader(f, (10<<20)+1))
		if er != nil {
			f.Close()
			return asset, take, er
		}
		if er = domain.ValidateBrandSVG(body); er != nil {
			f.Close()
			return asset, take, er
		}
		mime = "image/svg+xml"
		meta["purpose"] = "brand-original"
		meta["compositionSupported"] = false
	} else if strings.HasPrefix(detected, "image/") {
		conf, format, er := image.DecodeConfig(f)
		if er != nil {
			f.Close()
			return asset, take, domain.E("unsupported_format", "图片无法解码，当前支持 PNG、JPEG、GIF")
		}
		if conf.Width > 30000 || conf.Height > 30000 {
			f.Close()
			return asset, take, domain.E("file_too_large", "图片边长超过 30000 像素")
		}
		if int64(conf.Width)*int64(conf.Height) > 32_000_000 {
			f.Close()
			return asset, take, domain.E("file_too_large", "当前导入解码上限为 3200 万像素")
		}
		f.Seek(0, 0)
		if _, _, e = image.Decode(f); e != nil {
			f.Close()
			return asset, take, domain.E("unsupported_format", "图片内容解码失败，请检查文件是否损坏")
		}
		width, height = conf.Width, conf.Height
		meta["format"] = format
	} else if strings.HasPrefix(detected, "video/") || strings.HasPrefix(detected, "audio/") || detected == "application/octet-stream" {
		f.Close()
		info, er := probe(ctx, temp)
		if er != nil {
			return asset, take, er
		}
		mime = info.mime
		width, height, duration = info.width, info.height, info.duration
		meta = info.metadata
	} else if !strings.HasPrefix(detected, "text/plain") {
		f.Close()
		return asset, take, domain.E("unsupported_format", "该文件不属于支持的图片、音视频或纯文本格式")
	}
	f.Close()
	if expectedKind != "" && expectedKind != "brand-svg" && !strings.HasPrefix(mime, expectedKind+"/") {
		return asset, take, domain.E("unsupported_format", "文件实际类型与上传声明不一致")
	}
	duration, e = audioDeliveryAssetMetadata(ctx, mime, width, height, duration, meta)
	if e != nil {
		return asset, take, e
	}
	duration, e = narrationAudioAssetMetadata(ctx, mime, width, height, duration, meta)
	if e != nil {
		return asset, take, e
	}
	key := filepath.ToSlash(filepath.Join(sum[:2], sum))
	dest, e := s.Path(key)
	if e != nil {
		return asset, take, e
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return asset, take, e
	}
	cacheLock, _ := s.cacheLocks.LoadOrStore(key, &sync.Mutex{})
	cacheMu := cacheLock.(*sync.Mutex)
	if e = lockCacheContext(ctx, cacheMu); e != nil {
		return asset, take, e
	}
	defer cacheMu.Unlock()
	existing, existingSize, existingErr := objectstore.HashFileContext(ctx, dest)
	if existingErr == nil && (existing != sum || existingSize != n) {
		if e = os.Rename(dest, dest+".corrupt-"+domain.ID()); e != nil {
			return asset, take, e
		}
		existingErr = os.ErrNotExist
	}
	if errors.Is(existingErr, os.ErrNotExist) {
		if e = os.Rename(temp, dest); e != nil {
			// Another process may have published this same content-addressed file.
			if hash, size, check := objectstore.HashFileContext(ctx, dest); check != nil || hash != sum || size != n {
				if ctx.Err() != nil {
					return asset, take, ctx.Err()
				}
				return asset, take, e
			}
		}
	} else if existingErr != nil {
		return asset, take, existingErr
	}
	remote, e := s.remote()
	if e != nil {
		return asset, take, e
	}
	if remote != nil {
		if e = remote.PutFile(ctx, objectstore.Key(p.WorkspaceID, key), dest, mime, name, sum); e != nil {
			return asset, take, e
		}
	}
	if entityID != "" {
		actual, e := s.Store.EntityBranch(ctx, p, projectID, entityID)
		if e != nil {
			return asset, take, e
		}
		if branchID != "" && branchID != actual {
			return asset, take, domain.E("scope_mismatch", "目标对象不属于输出分支")
		}
		branchID = actual
	}
	snap, e := s.Store.SnapshotBranch(ctx, p, projectID, branchID)
	if e != nil {
		return asset, take, e
	}
	commandID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+p.WorkspaceID+":"+projectID+":"+operationID)).String()
	assetID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":asset")).String()
	takeID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":take")).String()
	newEntity := entityID == ""
	if newEntity {
		entityID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":entity")).String()
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "" {
		name = "导入素材"
	}
	if len(name) > 300 {
		name = name[:300]
	}
	ar := domain.Row{"id": assetID, "name": name, "mime_type": mime, "size": n, "sha256": sum, "storage_key": key, "width": width, "height": height, "duration_ms": duration, "metadata": meta}
	takeProvenance := domain.DecodeRow(provenance)
	if takeProvenance == nil {
		takeProvenance = domain.Row{}
	}
	takeProvenance["operationId"], takeProvenance["source"], takeProvenance["sha256"] = operationID, "import_or_provider", sum
	if len(provenance) > 0 {
		meta["provenance"] = domain.DecodeRow(provenance)
	}
	tr := domain.Row{"id": takeID, "entity_id": entityID, "asset_id": assetID, "label": name, "provenance": takeProvenance}
	payload := domain.Row{"asset": ar, "take": tr}
	if newEntity {
		kind := "reference"
		if strings.HasPrefix(mime, "image/") {
			kind = "image"
		}
		if strings.HasPrefix(mime, "video/") {
			kind = "video"
		}
		if strings.HasPrefix(mime, "audio/") {
			kind = "audio"
		}
		if strings.HasPrefix(mime, "text/") {
			kind = "text"
		}
		payload["entity"] = domain.Row{"id": entityID, "type": kind, "title": name}
	}
	pb, _ := json.Marshal(payload)
	c := domain.Command{CommandID: commandID, Type: "asset.import", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: snap.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{entityID}}, ExpectedRevisions: map[string]int64{}, Payload: pb, CorrelationID: operationID}
	if _, e = s.Store.Execute(ctx, p, c); e != nil {
		return asset, take, e
	}
	stored, e := s.Store.Asset(ctx, p, assetID)
	if e != nil {
		return asset, take, e
	}
	b, _ := json.Marshal(data.API(stored))
	json.Unmarshal(b, &asset)
	asset.StorageKey = key
	storedTake, e := s.Store.Take(ctx, p, takeID)
	if e != nil {
		return asset, take, e
	}
	b, _ = json.Marshal(data.API(storedTake))
	json.Unmarshal(b, &take)
	return asset, take, nil
}

type probeInfo struct {
	mime          string
	width, height int
	duration      int64
	metadata      domain.Row
}

// LocalMediaInputArgs accepts one existing regular file. Sequence/playlist
// demuxers and every network protocol are deliberately excluded. MOV external
// tracks stay disabled, including when a caller forces the MP4-only subset.
// These are input options: append them before output/probe options.
func LocalMediaInputArgs(file string, mp4Only bool) ([]string, error) {
	absolute, err := filepath.Abs(file)
	if err != nil {
		return nil, domain.E("unsupported_format", "媒体输入必须是本地完整文件")
	}
	info, err := os.Lstat(absolute)
	if err != nil || !info.Mode().IsRegular() {
		return nil, domain.E("unsupported_format", "媒体输入必须是本地完整文件")
	}
	formats := "mov,matroska,webm,wav,mp3,aac,flac,ogg,aiff,au,w64,ape,wv,png_pipe,jpeg_pipe,webp_pipe,gif,apng"
	if mp4Only {
		formats = "mov"
	}
	args := []string{"-max_alloc", "134217728", "-threads", "1", "-protocol_whitelist", "file", "-format_whitelist", formats, "-enable_drefs", "0", "-use_absolute_path", "0"}
	if mp4Only {
		args = append(args, "-f", "mov")
	}
	return append(args, "-i", absolute), nil
}

type mediaProbeOutput struct {
	bytes.Buffer
	limit int
}

func (b *mediaProbeOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("media probe output limit exceeded")
	}
	return b.Buffer.Write(p)
}

// ReadLocalMediaProbe shares the fixed-file policy with public-copy probing.
// The caller owns its existing deadline; diagnostics are bounded and never
// returned to the browser (they can contain private paths or container tags).
func ReadLocalMediaProbe(ctx context.Context, file string, mp4Only bool) ([]byte, error) {
	args, err := LocalMediaInputArgs(file, mp4Only)
	if err != nil {
		return nil, err
	}
	bin := os.Getenv("FFPROBE_PATH")
	if bin == "" {
		bin = "ffprobe"
	}
	args = append([]string{"-v", "error"}, args...)
	args = append(args, "-show_format", "-show_streams", "-of", "json")
	cmd := exec.CommandContext(ctx, bin, args...)
	out, diagnostics := &mediaProbeOutput{limit: 1 << 20}, &mediaProbeOutput{limit: 32 << 10}
	cmd.Stdout, cmd.Stderr = out, diagnostics
	if err = cmd.Run(); err != nil {
		return nil, domain.E("media_probe_failed", "媒体探测失败：请使用完整本地文件及支持的图片、音视频容器；不支持播放清单或外部资源")
	}
	return out.Bytes(), nil
}

func probe(ctx context.Context, path string) (probeInfo, error) {
	out := probeInfo{}
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	b, e := ReadLocalMediaProbe(probeCtx, path, false)
	if e != nil {
		return out, e
	}
	var doc struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		}
		Format struct {
			Duration   string `json:"duration"`
			FormatName string `json:"format_name"`
		}
	}
	if e = json.Unmarshal(b, &doc); e != nil {
		return out, e
	}
	for _, stream := range doc.Streams {
		if stream.CodecType == "video" {
			out.mime = "video/mp4"
			out.width = stream.Width
			out.height = stream.Height
		} else if stream.CodecType == "audio" && out.mime == "" {
			out.mime = "audio/mpeg"
		}
	}
	if out.mime == "" {
		return out, domain.E("unsupported_format", "文件没有可解码的音频或视频流")
	}
	format := doc.Format.FormatName
	if strings.Contains(format, "matroska") {
		if strings.HasPrefix(out.mime, "video") {
			out.mime = "video/webm"
		} else {
			out.mime = "audio/webm"
		}
	}
	if strings.Contains(format, "wav") {
		out.mime = "audio/wav"
	}
	if strings.Contains(format, "ogg") {
		out.mime = "audio/ogg"
	}
	if strings.Contains(format, "flac") {
		out.mime = "audio/flac"
	}
	out.duration = probeDurationMillis(doc.Format.Duration)
	var probeDoc map[string]any
	json.Unmarshal(b, &probeDoc)
	if f, ok := probeDoc["format"].(map[string]any); ok {
		delete(f, "filename")
	}
	out.metadata = domain.Row{"probe": probeDoc, "detectedFormat": format, "colorHandling": "source-preserved"}
	return out, nil
}
func (s *Service) Resolve(ctx context.Context, p data.Principal, id string) (string, error) {
	r, e := s.Store.Asset(ctx, p, id)
	if e != nil {
		return "", e
	}
	key, sum := domain.String(r, "storage_key"), domain.String(r, "sha256")
	path, e := s.Path(key)
	if e != nil {
		return "", e
	}
	lock, _ := s.cacheLocks.LoadOrStore(key, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	if e = lockCacheContext(ctx, mu); e != nil {
		return "", e
	}
	defer mu.Unlock()
	remote, e := s.remote()
	if e != nil {
		return "", e
	}
	actual, size, hashErr := objectstore.HashFileContext(ctx, path)
	if e = ctx.Err(); e != nil {
		return "", e
	}
	if hashErr == nil && actual == sum && size == int64(domain.Number(r, "size")) {
		if remote != nil {
			if e = remote.PutFile(ctx, objectstore.Key(p.WorkspaceID, key), path, domain.String(r, "mime_type"), domain.String(r, "name"), sum); e != nil {
				return "", e
			}
		}
		return path, nil
	}
	if remote == nil {
		if hashErr != nil {
			return "", domain.E("asset_missing", "本地素材缺失，请检查数据目录或从备份恢复")
		}
		return "", domain.E("checksum_mismatch", "本地素材内容与登记校验值不符")
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return "", e
	}
	tmp := path + ".download-" + domain.ID()
	defer os.Remove(tmp)
	if e = remote.Materialize(ctx, objectstore.Key(p.WorkspaceID, key), tmp, sum, int64(domain.Number(r, "size"))); e != nil {
		return "", e
	}
	if _, e = os.Stat(path); e == nil {
		if e = os.Rename(path, path+".corrupt-"+domain.ID()); e != nil {
			return "", e
		}
	}
	if e = os.Rename(tmp, path); e != nil {
		return "", e
	}
	return path, nil
}

// Keep the same mutex used by registration and archive import. A cancelled
// waiter must not acquire it later in a background goroutine.
func lockCacheContext(ctx context.Context, mu *sync.Mutex) error {
	acquire := func() (bool, error) {
		if e := ctx.Err(); e != nil {
			return false, e
		}
		if !mu.TryLock() {
			return false, nil
		}
		if e := ctx.Err(); e != nil {
			mu.Unlock()
			return false, e
		}
		return true, nil
	}
	if acquired, e := acquire(); acquired || e != nil {
		return e
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if acquired, e := acquire(); acquired || e != nil {
				return e
			}
		}
	}
}

func (s *Service) remote() (*objectstore.S3, error) {
	s.remoteOnce.Do(func() {
		if s.ObjectStore == nil {
			s.ObjectStore, s.remoteErr = objectstore.FromEnv()
		}
	})
	return s.ObjectStore, s.remoteErr
}
func (s *Service) Ready(ctx context.Context) error {
	remote, e := s.remote()
	if e != nil {
		return e
	}
	if remote != nil {
		return remote.Ready(ctx)
	}
	return nil
}
func SafeName(name string) string { return fmt.Sprintf("%s", filepath.Base(name)) }
