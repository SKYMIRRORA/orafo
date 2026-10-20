package assets

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"os"
	"reflect"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// PreparedCharacterMethodPackageV1 proves staged archive bytes only. A runtime
// publisher must still lock the original plan, recheck its live source/reviews,
// consume the original local budget and atomically record the fixed package.
type PreparedCharacterMethodPackageV1 struct {
	SchemaVersion int                                     `json:"schemaVersion"`
	State         string                                  `json:"state"`
	Manifest      domain.CharacterMethodPackageManifestV1 `json:"manifest"`
	Files         []CharacterMethodPackageFileV1          `json:"files"`
	Asset         domain.Row                              `json:"asset"`
}

type CharacterMethodPackageFileV1 struct {
	Path string                           `json:"path"`
	Pin  domain.CharacterMethodImagePinV1 `json:"pin"`
}

type characterPackageBoundedWriter struct {
	w   io.Writer
	n   int64
	max int64
}

func (w *characterPackageBoundedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.max-w.n {
		return 0, domain.E("character_method_package_too_large", "角色包实际 ZIP（含清单和原图）超过100 MiB，请减少图槽或原件大小后重新核对计划")
	}
	n, e := w.w.Write(p)
	w.n += int64(n)
	return n, e
}

func characterPackageFiles(m domain.CharacterMethodPackageManifestV1) []CharacterMethodPackageFileV1 {
	ext := func(p domain.CharacterMethodImagePinV1) string {
		if p.MIMEType == "image/jpeg" {
			return ".jpg"
		}
		return ".png"
	}
	out := []CharacterMethodPackageFileV1{{"baseline/direction" + ext(m.Baseline.Candidate), m.Baseline.Candidate}}
	for _, v := range m.Entries {
		out = append(out, CharacterMethodPackageFileV1{v.Path, v.Candidate.Image})
	}
	if m.Source.Identity.SourceImage != nil {
		out = append(out, CharacterMethodPackageFileV1{"sources/identity-original" + ext(*m.Source.Identity.SourceImage), *m.Source.Identity.SourceImage})
	}
	if m.Source.Reference != nil {
		out = append(out, CharacterMethodPackageFileV1{"sources/reference-original" + ext(m.Source.Reference.Image), m.Source.Reference.Image})
	}
	return out
}

type characterPackageOpen func(context.Context, domain.CharacterMethodImagePinV1) (io.ReadSeekCloser, error)

func writeCharacterMethodPackage(ctx context.Context, w io.Writer, plan domain.CharacterMethodViewPlanV1, m domain.CharacterMethodPackageManifestV1, open characterPackageOpen, limit int64) ([]CharacterMethodPackageFileV1, error) {
	cs := []domain.CharacterMethodCandidateV1{}
	rs := []domain.CharacterMethodReviewV1{}
	for _, e := range m.Entries {
		cs = append(cs, e.Candidate)
		rs = append(rs, e.Review)
	}
	actual, e := domain.CompileCharacterMethodPackageV1(plan, m.Name, m.Version, cs, rs)
	if e != nil {
		return nil, e
	}
	if !reflect.DeepEqual(m, actual) {
		return nil, domain.E("character_method_package_changed", "包清单与原计划及逐图人工检查不一致")
	}
	if open == nil || limit <= 0 || limit > MaxUpload {
		return nil, domain.E("character_method_package_unavailable", "原图片读取或包大小核验不可用")
	}
	files := characterPackageFiles(m)
	var sourceBytes int64
	for _, f := range files {
		if f.Pin.Size > limit-sourceBytes {
			return nil, domain.E("character_method_package_too_large", "原图合计已超过角色包大小上限")
		}
		sourceBytes += f.Pin.Size
	}
	zw := zip.NewWriter(&characterPackageBoundedWriter{w: w, max: limit})
	entry := func(name string) (io.Writer, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		h.SetMode(0600)
		return zw.CreateHeader(h)
	}
	writeJSON := func(name string, v any) error {
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			return e
		}
		ew, e := entry(name)
		if e != nil {
			return e
		}
		_, e = ew.Write(append(b, '\n'))
		return e
	}
	if e = writeJSON("manifest.json", m); e != nil {
		return nil, e
	}
	if e = writeJSON("settings/identity.json", m.Source.Identity); e != nil {
		return nil, e
	}
	if e = writeJSON("settings/source.json", m.Source); e != nil {
		return nil, e
	}
	if e = writeJSON("settings/plan.json", plan); e != nil {
		return nil, e
	}
	if e = writeJSON("original-files.json", files); e != nil {
		return nil, e
	}
	note, e := entry("README.txt")
	if e != nil {
		return nil, e
	}
	if _, e = io.WriteString(note, "ORAFO 固定角色资产包\n原图未裁切、未重编码。manifest.json 保存实际候选、来源版本、逐图人工检查和固定字节摘要。\n5–12 图槽仅说明视图覆盖；人物一致性依据是逐图人工检查，不是图像数量或自动质量评分。未知身份字段保持未知。\n此 ZIP 本身不授予素材使用权；复用应保留原身份和 fixed Take 引用。\n"); e != nil {
		return nil, e
	}
	for _, item := range files {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		f, e := open(ctx, item.Pin)
		if e != nil {
			return nil, e
		}
		e = func() error {
			defer f.Close()
			cfg, format, e := image.DecodeConfig(f)
			if e != nil || "image/"+format != item.Pin.MIMEType || cfg.Width != item.Pin.Width || cfg.Height != item.Pin.Height {
				return domain.E("character_method_source_changed", "包中的原图格式或实际尺寸与固定版本不一致")
			}
			if _, e = f.Seek(0, 0); e != nil {
				return e
			}
			decoded, _, e := image.Decode(f)
			if e != nil || decoded.Bounds().Dx() != item.Pin.Width || decoded.Bounds().Dy() != item.Pin.Height {
				return domain.E("character_method_source_changed", "包中的原图不能完整解码")
			}
			if _, e = f.Seek(0, 0); e != nil {
				return e
			}
			output, e := entry(item.Path)
			if e != nil {
				return e
			}
			hash := sha256.New()
			n, e := io.Copy(io.MultiWriter(output, hash), &audioDeliveryContextReader{ctx: ctx, r: io.LimitReader(f, item.Pin.Size+1)})
			if e != nil {
				return e
			}
			if n != item.Pin.Size || hex.EncodeToString(hash.Sum(nil)) != item.Pin.SHA256 {
				return domain.E("character_method_source_changed", "写入包的原图片字节与固定 SHA256 不一致")
			}
			return nil
		}()
		if e != nil {
			return nil, e
		}
	}
	if e = zw.Close(); e != nil {
		return nil, e
	}
	return files, ctx.Err()
}

func (s *Service) PrepareCharacterMethodPackage(ctx context.Context, p data.Principal, plan domain.CharacterMethodViewPlanV1, m domain.CharacterMethodPackageManifestV1) (PreparedCharacterMethodPackageV1, error) {
	var out PreparedCharacterMethodPackageV1
	if p.WorkspaceID != plan.Source.Scope.WorkspaceID || p.UserID != plan.Source.Scope.ActorID {
		return out, domain.E("forbidden", "原角色计划与当前作者范围不一致")
	}
	if !data.CanEdit(p) {
		return out, domain.E("forbidden", "登记角色包需要编辑权限")
	}
	if e := s.Store.CharacterMethodPackageAuthoringAccess(ctx, p, plan.Source.Scope); e != nil {
		return out, e
	}
	if e := os.MkdirAll(s.Root, 0700); e != nil {
		return out, e
	}
	f, e := os.CreateTemp(s.Root, "character-package-*.zip")
	if e != nil {
		return out, e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	defer f.Close()
	files, e := writeCharacterMethodPackage(ctx, f, plan, m, func(ctx context.Context, pin domain.CharacterMethodImagePinV1) (io.ReadSeekCloser, error) {
		if e := s.Store.VerifyCharacterMethodImagePin(ctx, p, plan.Source.Scope, pin); e != nil {
			return nil, e
		}
		path, e := s.Resolve(ctx, p, pin.AssetID)
		if e != nil {
			return nil, e
		}
		return os.Open(path)
	}, MaxUpload)
	if e != nil {
		return out, e
	}
	if e = f.Close(); e != nil {
		return out, e
	}
	sum, size, e := objectstore.HashFileContext(ctx, tmp)
	if e != nil {
		return out, e
	}
	input, e := os.Open(tmp)
	if e != nil {
		return out, e
	}
	defer input.Close()
	asset, e := s.PrepareArchive(ctx, p, fmt.Sprintf("character-%s-%s.zip", plan.Source.Character.ID, m.Version), sum, size, input)
	if e != nil {
		return out, e
	}
	if e = s.Store.CharacterMethodPackageAuthoringAccess(ctx, p, plan.Source.Scope); e != nil {
		return out, e
	}
	return PreparedCharacterMethodPackageV1{SchemaVersion: 1, State: "staged_not_published", Manifest: m, Files: files, Asset: asset}, nil
}
