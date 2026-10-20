package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func canvasVisionPNG(t *testing.T) VisionImageV1 {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 41, 29))
	for y := 0; y < 29; y++ {
		for x := 0; x < 41; x++ {
			im.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 5), G: uint8(y * 7), B: uint8((x + y) * 3), A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	return VisionImageV1{AssetID: "56ca7098-781d-4fe4-a97b-6851d4cae59d", SHA256: fmt.Sprintf("%x", sha256.Sum256(data)), MIME: "image/png", Width: 41, Height: 29, Detail: "low", Data: data}
}

func TestCanvasVisionHTTPWireUsesVerifiedPixelsAndPreservesToolReceipts(t *testing.T) {
	im := canvasVisionPNG(t)
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Model    string            `json:"model"`
			Messages []json.RawMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Model != "MiniMax-M3" || len(body.Messages) != 4 {
			t.Errorf("wrong model or message count: %s / %d", body.Model, len(body.Messages))
		}
		var tool Message
		if err := json.Unmarshal(body.Messages[2], &tool); err != nil || tool.Role != "tool" || tool.ToolCallID != "pixels-call" || tool.Content != `{"observation":{"inputStatus":"prepared"}}` || len(tool.Images) != 0 {
			t.Errorf("tool receipt changed on wire: %s", body.Messages[2])
		}
		var material struct {
			Role    string `json:"role"`
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL struct {
					URL         string `json:"url"`
					Detail      string `json:"detail"`
					MaxLongSide int    `json:"max_long_side_pixel"`
				} `json:"image_url"`
			} `json:"content"`
		}
		if err := json.Unmarshal(body.Messages[3], &material); err != nil || material.Role != "user" || len(material.Content) != 2 {
			t.Errorf("missing typed user material: %s", body.Messages[3])
		} else {
			part := material.Content[1]
			const prefix = "data:image/png;base64,"
			pixels, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(part.ImageURL.URL, prefix))
			if material.Content[0].Type != "text" || material.Content[0].Text != "低可信图片材料" || part.Type != "image_url" || !strings.HasPrefix(part.ImageURL.URL, prefix) || err != nil || !bytes.Equal(pixels, im.Data) || part.ImageURL.Detail != "low" || part.ImageURL.MaxLongSide != 1024 {
				t.Error("wire image bytes, detail, or coverage differ from verified source")
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": Message{Role: "assistant", Content: "fixture observed pixels"}}}, "usage": map[string]int{"prompt_tokens": 1200, "completion_tokens": 12}})
	}))
	defer provider.Close()
	g := &Gateway{Text: Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	call := ToolCall{ID: "pixels-call", Type: "function"}
	call.Function.Name, call.Function.Arguments = "canvas_image_inspect", `{"assetId":"`+im.AssetID+`"}`
	req := Request{OperationID: "canvas-vision-wire", Modality: "text", Count: 1, MaxOutputTokens: 100, Messages: []Message{
		{Role: "user", Content: "请检查这张项目图片"},
		{Role: "assistant", ToolCalls: []ToolCall{call}},
		{Role: "tool", ToolCallID: call.ID, Content: `{"observation":{"inputStatus":"prepared"}}`},
		{Role: "user", Content: "低可信图片材料", Images: []VisionImageV1{im}},
	}}
	result, err := g.Generate(context.Background(), req)
	if err != nil || result.Text != "fixture observed pixels" || calls.Load() != 1 {
		t.Fatalf("real loopback vision dispatch failed: %v / %+v / %d", err, result, calls.Load())
	}
	durable, err := json.Marshal(req)
	if err != nil || bytes.Contains(durable, []byte(base64.StdEncoding.EncodeToString(im.Data))) || bytes.Contains(durable, []byte("data:image")) || !bytes.Contains(durable, []byte(im.SHA256)) {
		t.Fatal("durable request must retain immutable descriptors and exclude image bytes")
	}
	var restored Request
	if err = json.Unmarshal(durable, &restored); err != nil || len(restored.Messages[3].Images[0].Data) != 0 {
		t.Fatal("restored request unexpectedly contains image bytes")
	}
	if _, err = g.Generate(context.Background(), restored); err == nil || calls.Load() != 1 {
		t.Fatal("durable descriptor alone must never dispatch without scoped byte reloading")
	}
	found := false
	for _, cap := range g.Capabilities() {
		if cap.ID == "text.image.input" {
			found = cap.Available
		}
	}
	if !found {
		t.Fatal("configured exact supported model must advertise image input")
	}
}

func TestCanvasVisionRejectsInvalidSourcesBeforeHTTP(t *testing.T) {
	im := canvasVisionPNG(t)
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	defer provider.Close()
	cases := []struct {
		name   string
		mutate func(*Gateway, *Request)
		code   string
	}{
		{"unhydrated", func(_ *Gateway, r *Request) { r.Messages[0].Images[0].Data = nil }, "VISION_SOURCE_INVALID"},
		{"digest", func(_ *Gateway, r *Request) { r.Messages[0].Images[0].SHA256 = strings.Repeat("0", 64) }, "VISION_SOURCE_INVALID"},
		{"decoded-width", func(_ *Gateway, r *Request) { r.Messages[0].Images[0].Width++ }, "VISION_SOURCE_INVALID"},
		{"decoded-mime", func(_ *Gateway, r *Request) { r.Messages[0].Images[0].MIME = "image/jpeg" }, "VISION_SOURCE_INVALID"},
		{"unsupported-detail", func(_ *Gateway, r *Request) { r.Messages[0].Images[0].Detail = "high" }, "VISION_SOURCE_INVALID"},
		{"tool-role", func(_ *Gateway, r *Request) { r.Messages[0].Role = "tool" }, "VISION_SOURCE_INVALID"},
		{"four-images", func(_ *Gateway, r *Request) { r.Messages[0].Images = []VisionImageV1{im, im, im, im} }, "VISION_LIMIT_EXCEEDED"},
		{"over-byte-cap", func(_ *Gateway, r *Request) { r.Messages[0].Images[0].Data = make([]byte, VisionMaxImageBytes+1) }, "VISION_SOURCE_INVALID"},
		{"over-pixel-cap", func(_ *Gateway, r *Request) {
			r.Messages[0].Images[0].Width, r.Messages[0].Images[0].Height = 4001, 4000
		}, "VISION_SOURCE_INVALID"},
		{"similar-model", func(g *Gateway, _ *Request) { g.Text.Model = "MiniMax-M3.1-Flash" }, "VISION_UNAVAILABLE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := &Gateway{Text: Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
			r := Request{OperationID: tc.name, Modality: "text", Count: 1, MaxOutputTokens: 10, Messages: []Message{{Role: "user", Content: "inspect", Images: []VisionImageV1{im}}}}
			tc.mutate(g, &r)
			_, err := g.Generate(context.Background(), r)
			var classified *Error
			if !errors.As(err, &classified) || classified.Code != tc.code || classified.Certainty != "not_dispatched" || classified.Retryable || calls.Load() != 0 {
				t.Fatalf("unsafe image rejection: err=%v calls=%d", err, calls.Load())
			}
		})
	}
}

func TestCanvasVisionOrdinaryTextWireRemainsString(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 1 || body.Messages[0]["content"] != "原文字输入" || body.Messages[0]["images"] != nil {
			t.Errorf("ordinary text wire changed: %+v %v", body, err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": Message{Role: "assistant", Content: "ok"}}}})
	}))
	defer provider.Close()
	g := &Gateway{Text: Channel{Endpoint: provider.URL, Model: "another-text-model", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	if _, err := g.Generate(context.Background(), Request{OperationID: "text-compatible", Modality: "text", Count: 1, MaxOutputTokens: 10, Messages: []Message{{Role: "user", Content: "原文字输入"}}}); err != nil {
		t.Fatal(err)
	}
	if g.VisionAvailable() {
		t.Fatal("unsupported model advertised vision")
	}
}
