package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
)

func audioDeliverySpoolRootV1(assetRoot, id string) (string, error) {
	if !domain.ValidID(id) {
		return "", domain.E("invalid_argument", "音频导出目录身份无效")
	}
	root, e := filepath.Abs(filepath.Join(assetRoot, "exports", id+".audio-v1"))
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return "", e
	}
	real, e := filepath.EvalSymlinks(root)
	if e != nil || filepath.Clean(real) != filepath.Clean(root) {
		return "", domain.E("audio_render_unavailable", "音频产物目录身份无效")
	}
	return root, nil
}

// A marker never proves audio integrity by itself. Re-decode and re-measure the
// complete final WAV and compare its report before considering a crash spool reusable.
func findAudioDeliverySpoolV1(ctx context.Context, root string, plan domain.AudioRenderPlanV1) (string, AudioDeliveryReportV1, []byte, error) {
	var zero AudioDeliveryReportV1
	entries, e := os.ReadDir(root)
	if e != nil {
		return "", zero, nil, e
	}
	if len(entries) > 64 {
		return "", zero, nil, domain.E("audio_render_limit", "音频历史尝试超过恢复上限")
	}
	for _, entry := range entries {
		if e = ctx.Err(); e != nil {
			return "", zero, nil, e
		}
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !domain.ValidID(entry.Name()) {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		marker := filepath.Join(dir, "report.json")
		info, e := os.Lstat(marker)
		if e != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 4<<20 {
			continue
		}
		raw, e := os.ReadFile(marker)
		if e != nil || len(raw) > 4<<20 {
			continue
		}
		var stored AudioDeliveryReportV1
		if json.Unmarshal(raw, &stored) != nil || data.ValidateAudioDeliveryReportV1(plan, raw, stored.Output.SHA256, stored.Output.Size) != nil {
			continue
		}
		output := filepath.Join(dir, "output.wav")
		info, e = os.Lstat(output)
		if e != nil || !info.Mode().IsRegular() || info.Size() != stored.Output.Size {
			continue
		}
		measured, e := MeasureAudioDeliveryOutputV1(ctx, plan, output)
		if e != nil {
			if ctx.Err() != nil {
				return "", zero, nil, ctx.Err()
			}
			continue
		}
		if domain.RenderDigest(measured) != domain.RenderDigest(stored) {
			continue
		}
		return output, measured, raw, nil
	}
	return "", zero, nil, nil
}
