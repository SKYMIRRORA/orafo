package media

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func planSpoolRootV6(assetRoot, id string) (string, error) {
	if !data.ValidRenderIDV6(id) {
		return "", domain.E("invalid_argument", "v6导出目录身份无效")
	}
	root, e := filepath.Abs(filepath.Join(assetRoot, "exports", id+".v6"))
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return "", e
	}
	real, e := filepath.EvalSymlinks(root)
	if e != nil || filepath.Clean(real) != filepath.Clean(root) {
		return "", domain.E("render_plan_unavailable", "v6导出目录身份无效")
	}
	return root, nil
}

func findPlanSpoolV6(ctx context.Context, root string, p domain.RenderPlanV6) (string, PlanReportV6, []byte, error) {
	var zero PlanReportV6
	dir, e := os.Open(root)
	if e != nil {
		return "", zero, nil, e
	}
	entries, e := dir.ReadDir(65)
	dir.Close()
	if e != nil && e != io.EOF {
		return "", zero, nil, e
	}
	if len(entries) > 64 {
		return "", zero, nil, domain.E("render_plan_limit", "v6历史尝试超过恢复上限")
	}
	for _, entry := range entries {
		if e = ctx.Err(); e != nil {
			return "", zero, nil, e
		}
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !data.ValidRenderIDV6(entry.Name()) {
			continue
		}
		base := filepath.Join(root, entry.Name())
		marker := filepath.Join(base, "report.json")
		info, e := os.Lstat(marker)
		if e != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 4<<20 {
			continue
		}
		f, e := os.Open(marker)
		if e != nil {
			continue
		}
		raw, e := io.ReadAll(io.LimitReader(f, (4<<20)+1))
		f.Close()
		var stored PlanReportV6
		if e != nil || len(raw) > 4<<20 || json.Unmarshal(raw, &stored) != nil || data.ValidateRenderReportV6(p, raw, stored.Output.SHA256, stored.Output.Size) != nil || stored.Output.Size > assets.MaxUpload {
			continue
		}
		output := filepath.Join(base, "output.mp4")
		info, e = os.Lstat(output)
		if e != nil || !info.Mode().IsRegular() || info.Size() != stored.Output.Size {
			continue
		}
		sha, size, e := objectstore.HashFileContext(ctx, output)
		if e != nil || sha != stored.Output.SHA256 || size != stored.Output.Size {
			continue
		}
		if e = validateVideoOutputV5(ctx, domain.RenderPlanCommonV6(p), output); e != nil {
			if ctx.Err() != nil {
				return "", zero, nil, ctx.Err()
			}
			continue
		}
		audio, e := measurePlanAudio(ctx, domain.RenderPlanBasisV6(p), output)
		if e != nil {
			if ctx.Err() != nil {
				return "", zero, nil, ctx.Err()
			}
			continue
		}
		if domain.RenderDigest(audio) != domain.RenderDigest(stored.Audio) {
			continue
		}
		return output, stored, raw, nil
	}
	return "", zero, nil, ctx.Err()
}
