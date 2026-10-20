package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveImage calls the real MiniMax and Seedream endpoints. It stays skipped
// unless ORAFO_LIVE_IMAGE_CHECK=1, so an ordinary gateway test run does not pay.
func TestLiveImage(t *testing.T) {
	if os.Getenv("ORAFO_LIVE_IMAGE_CHECK") != "1" {
		t.Skip("set ORAFO_LIVE_IMAGE_CHECK=1 to call the real image providers")
	}
	dir := os.Getenv("ORAFO_LIVE_IMAGE_DIR")
	if dir == "" {
		t.Fatal("ORAFO_LIVE_IMAGE_DIR is required")
	}
	g := FromEnv()
	if localProvider(g.Image.Endpoint) || localProvider(g.ImageEditEndpoint) {
		t.Fatal("live image check is still pointed at a local provider")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	var records []liveImageRecord
	minimax, err := liveGenerate(g, Request{
		OperationID:     "live-minimax-864x1536",
		Modality:        "image",
		Count:           1,
		Size:            "864x1536",
		MaxOutputTokens: 1024,
		Messages:        []Message{{Role: "user", Content: "竖构图的雨夜空街道，一盏暖色路灯，没有人物和文字。"}},
	})
	records = append(records, liveRecord(t, dir, "minimax", g.Image.Model, "minimax-864x1536.png", "864x1536", 0, minimax, err))

	seedream, seedreamErr := liveSeedream(t, g)
	records = append(records, liveRecord(t, dir, "seedream", g.ImageEditModel, "seedream-1536x656.png", "1536x656", 1, seedream, seedreamErr))
	var problems []string
	for _, record := range records {
		if record.ErrorCode != "" {
			problems = append(problems, record.Provider+" "+record.ErrorCode+"/"+record.ErrorCertainty)
		}
	}

	summary := liveSummary{
		PaidImages:    2,
		DevCapImages:  80,
		CountedByHand: true,
		ProviderUsage: "not_written",
		Note:          "这两张直接调用网关，没有写入 provider_usage。按手工计入开发期出图上限 80 张，不要为了对齐数字再发送或改账本。",
		Images:        records,
	}
	raw, marshalErr := json.MarshalIndent(summary, "", "  ")
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, "summary.json"), append(raw, '\n'), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	if len(problems) > 0 {
		t.Fatalf("live image check incomplete: %s", strings.Join(problems, "; "))
	}
}

func liveSeedream(t *testing.T, g *Gateway) (liveCall, error) {
	t.Helper()
	plan, err := g.ImageReferenceConfiguration()
	if err != nil {
		if liveRetryable(err) {
			plan, err = g.ImageReferenceConfiguration()
		}
		if err != nil {
			return liveCall{}, err
		}
	}
	raw := seedreamTestPNG(t, 512, 512, false)
	reference := ImageReferenceBytesV1{Index: 1, Role: "object", SHA256: editBytesHash(raw), MIME: "image/png", Width: 512, Height: 512, Orientation: 1, Data: raw}
	return liveGenerate(g, Request{
		OperationID:        "live-seedream-1536x656",
		Modality:           "image",
		Count:              1,
		Size:               "1536x656",
		MaxOutputTokens:    1024,
		Messages:           []Message{{Role: "user", Content: "宽银幕的雨夜空街道，色调靠近参考图，没有人物和文字。"}},
		ImageReferencePlan: plan,
		ImageReferences:    &ImageReferenceInputV1{Images: []ImageReferenceBytesV1{reference}},
	})
}

type liveCall struct {
	result   Result
	elapsed  time.Duration
	attempts int
}

type liveImageRecord struct {
	Provider       string `json:"provider"`
	Model          string `json:"model,omitempty"`
	RequestedSize  string `json:"requestedSize"`
	DecodedWidth   int    `json:"decodedWidth,omitempty"`
	DecodedHeight  int    `json:"decodedHeight,omitempty"`
	Bytes          int    `json:"bytes,omitempty"`
	DurationMs     int64  `json:"durationMs"`
	File           string `json:"file,omitempty"`
	References     int    `json:"references,omitempty"`
	Attempts       int    `json:"attempts"`
	ErrorCode      string `json:"errorCode,omitempty"`
	ErrorCertainty string `json:"errorCertainty,omitempty"`
}

type liveSummary struct {
	PaidImages    int               `json:"paidImages"`
	DevCapImages  int               `json:"devCapImages"`
	CountedByHand bool              `json:"countedByHand"`
	ProviderUsage string            `json:"providerUsage"`
	Note          string            `json:"note"`
	Images        []liveImageRecord `json:"images"`
}

func liveGenerate(g *Gateway, request Request) (liveCall, error) {
	started := time.Now()
	result, err := liveCallOnce(g, request)
	attempts := 1
	if liveRetryable(err) {
		result, err = liveCallOnce(g, request)
		attempts = 2
	}
	return liveCall{result: result, elapsed: time.Since(started), attempts: attempts}, err
}

func liveCallOnce(g *Gateway, request Request) (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	return g.Generate(ctx, request)
}

func liveRetryable(err error) bool {
	var provider *Error
	return err != nil && errors.As(err, &provider) && provider.Certainty == "not_dispatched"
}

func localProvider(endpoint string) bool {
	text := strings.ToLower(endpoint)
	return strings.Contains(text, "127.0.0.1") || strings.Contains(text, "localhost") || strings.Contains(text, "[::1]")
}

func liveRecord(t *testing.T, dir, provider, model, name, requested string, references int, call liveCall, err error) liveImageRecord {
	t.Helper()
	record := liveImageRecord{
		Provider:      provider,
		Model:         model,
		RequestedSize: requested,
		DurationMs:    call.elapsed.Milliseconds(),
		References:    references,
		Attempts:      call.attempts,
	}
	if err != nil {
		var providerError *Error
		if errors.As(err, &providerError) {
			record.ErrorCode = providerError.Code
			record.ErrorCertainty = providerError.Certainty
		} else {
			record.ErrorCode = "UNCLASSIFIED"
			record.ErrorCertainty = "unknown_outcome"
		}
		return record
	}
	if len(call.result.Artifacts) != 1 {
		record.ErrorCode = "OUTPUT_MISSING"
		record.ErrorCertainty = call.result.Outcome
		return record
	}
	data := call.result.Artifacts[0].Data
	config, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
	if decodeErr != nil {
		record.ErrorCode = "OUTPUT_DECODE_FAILED"
		record.ErrorCertainty = "confirmed_failed"
		return record
	}
	if _, _, decodeErr = image.Decode(bytes.NewReader(data)); decodeErr != nil {
		record.ErrorCode = "OUTPUT_DECODE_FAILED"
		record.ErrorCertainty = "confirmed_failed"
		return record
	}
	if writeErr := os.WriteFile(filepath.Join(dir, name), data, 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	record.File = name
	record.DecodedWidth = config.Width
	record.DecodedHeight = config.Height
	record.Bytes = len(data)
	t.Logf("%s decoded %dx%d in %dms (%d bytes)", provider, config.Width, config.Height, record.DurationMs, record.Bytes)
	wantWidth, wantHeight := splitSize(requested)
	if config.Width != wantWidth || config.Height != wantHeight {
		record.ErrorCode = "OUTPUT_SIZE_MISMATCH"
		record.ErrorCertainty = "confirmed_failed"
	}
	return record
}

func splitSize(size string) (int, int) {
	var width, height int
	_, _ = fmt.Sscanf(size, "%dx%d", &width, &height)
	return width, height
}
