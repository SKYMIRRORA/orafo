package media

import (
	"context"
	"encoding/json"
	"io"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
)

// Each attempt owns its directory. A completed report is an immutable marker;
// no attempt writes another attempt's output or a shared report pointer.
func planSpoolRoot(assetRoot, exportID string) (string, error) {
	root, err := filepath.Abs(filepath.Join(assetRoot, "exports", exportID+".v2"))
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || filepath.Clean(real) != filepath.Clean(root) {
		return "", domain.E("render_plan_unavailable", "导出产物目录身份无效")
	}
	return root, nil
}

func findPlanSpool(ctx context.Context, root string, plan domain.RenderPlan) (string, PlanReport, []byte, error) {
	var report PlanReport
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", report, nil, err
	}
	if len(entries) > 64 {
		return "", report, nil, domain.E("render_plan_limit", "同一导出的历史尝试超过恢复上限")
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return "", report, nil, ctx.Err()
		}
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !domain.ValidID(entry.Name()) {
			continue
		}
		root := filepath.Join(root, entry.Name())
		info, e := os.Lstat(filepath.Join(root, "report.json"))
		if e != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
			continue
		}
		f, e := os.Open(filepath.Join(root, "report.json"))
		if e != nil {
			continue
		}
		raw, e := io.ReadAll(io.LimitReader(f, (4<<20)+1))
		f.Close()
		if e != nil || len(raw) > 4<<20 || json.Unmarshal(raw, &report) != nil || report.RenderPlan != domain.RenderPlanSummary(plan) || report.Toolchain != plan.ExecutionProfile {
			continue
		}
		output := filepath.Join(root, "output.mp4")
		info, e = os.Lstat(output)
		if e != nil || !info.Mode().IsRegular() {
			continue
		}
		sha, size, e := objectstore.HashFileContext(ctx, output)
		if e == nil && sha == report.Output.SHA256 && size == report.Output.Size {
			return output, report, raw, nil
		}
	}
	return "", PlanReport{}, nil, nil
}

func writePlanSpoolReport(root string, raw []byte) error {
	f, err := os.OpenFile(filepath.Join(root, "report.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
