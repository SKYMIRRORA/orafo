package media

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestCaptionLayoutBatchRetainsSourceOrderAndCancellation(t *testing.T) {
	if _, e := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg")); e != nil {
		t.Fatal("real caption batch regression requires FFmpeg", e)
	}
	style := domain.DefaultCaptionStyle()
	style.Anchor, style.XBP = 3, 0
	first := domain.Row{"id": "first-blocked", "text": "边界仍需实测", "startTick": int64(0), "endTick": int64(2000), "style": style}
	bad := style
	bad.FontID = "unfixed-font"
	snapshot := domain.Snapshot{Captions: []domain.Row{first, {"id": "later-invalid-style", "text": "不能越过前一字幕", "startTick": int64(0), "endTick": int64(2000), "style": bad}}}
	err := ValidateStyledCaptionLayouts(context.Background(), snapshot, Options{Mode: "final", Width: 640, Height: 360})
	var actual *domain.Error
	if !errors.As(err, &actual) || actual.Code != "caption_layout_blocked" || domain.String(domain.DecodeRow(actual.Details), "captionId") != "first-blocked" {
		t.Fatalf("later input or completion order replaced the first actual layout rejection: %v", err)
	}
	style = domain.DefaultCaptionStyle()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	err = ValidateStyledCaptionLayouts(ctx, domain.Snapshot{Captions: []domain.Row{{"id": "cancelled", "text": "已经取消", "startTick": int64(0), "endTick": int64(2000), "style": style}}}, Options{Mode: "final", Width: 1920, Height: 1080})
	if err == nil || time.Since(started) > time.Second {
		t.Fatal("cancelled caption validation continued rendering", err, time.Since(started))
	}
}
