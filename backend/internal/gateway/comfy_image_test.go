package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const comfyTestPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

func comfyFindCap(t *testing.T, caps []Capability, id string) Capability {
	t.Helper()
	for _, c := range caps {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("capability %s missing", id)
	return Capability{}
}

func comfyTestServer(t *testing.T, promptID string, imageName string, history func(call int) map[string]any, viewData []byte) *httptest.Server {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/prompt" && r.Method == http.MethodPost:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			client, _ := body["client_id"].(string)
			if client == "" {
				t.Error("comfy prompt missing client_id")
			}
			prompt, _ := body["prompt"].(map[string]any)
			if prompt == nil {
				t.Error("comfy prompt missing workflow")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": promptID})
		case r.URL.Path == "/history/"+promptID:
			_ = json.NewEncoder(w).Encode(history(int(calls.Add(1))))
		case r.URL.Path == "/view" && imageName != "" && r.URL.Query().Get("filename") == imageName:
			if viewData != nil {
				_, _ = w.Write(viewData)
				return
			}
			raw, _ := base64.StdEncoding.DecodeString(comfyTestPNG)
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	}))
	return server
}

func comfyCompleted(id, filename string) map[string]any {
	return map[string]any{id: map[string]any{"status": map[string]any{"completed": true, "status_str": "success"}, "outputs": map[string]any{"9": map[string]any{"images": []map[string]any{{"filename": filename, "type": "output", "subfolder": ""}}}}}}
}

func comfyReq(provider, size, content string) Request {
	return Request{OperationID: "op-" + provider, Modality: "image", Count: 1, ImageProvider: provider, Size: size, MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: content}}}
}

func TestComfyImageCapabilityFollowsConfiguration(t *testing.T) {
	if c := comfyFindCap(t, (&Gateway{}).Capabilities(), "image.comfy"); c.Available || c.Model != "comfy-local" {
		t.Fatal(c)
	}
	g := &Gateway{ComfyImage: Channel{Endpoint: "http://127.0.0.1:8188", Model: "comfy-local", APIKey: "loopback", AllowHTTP: true}}
	if !comfyFindCap(t, g.Capabilities(), "image.comfy").Available {
		t.Fatal("configured loopback comfy must be available")
	}
	blocked := &Gateway{ComfyImage: Channel{Endpoint: "http://10.0.0.5:8188", Model: "comfy-local", APIKey: "k", AllowHTTP: true}}
	if comfyFindCap(t, blocked.Capabilities(), "image.comfy").Available {
		t.Fatal("non-loopback http comfy must stay unavailable")
	}
}

func TestComfyImageGeneratesPNGFromHistory(t *testing.T) {
	server := comfyTestServer(t, "p1", "orafo_00001_.png", func(call int) map[string]any {
		if call < 2 {
			return map[string]any{}
		}
		return comfyCompleted("p1", "orafo_00001_.png")
	}, nil)
	defer server.Close()
	g := &Gateway{ComfyImage: Channel{server.URL, "comfy-local", "k", true}, Client: server.Client()}
	result, err := g.Generate(context.Background(), comfyReq("comfy-local", "1024x1024", "三更天，城门紧闭。"))
	if err != nil || result.Outcome != "confirmed_succeeded" || len(result.Artifacts) != 1 || result.Artifacts[0].MIME != "image/png" {
		t.Fatal(err, result.Outcome)
	}
	if result.Execution == nil || result.Execution.ProviderAdapter != comfyImageAdapter {
		t.Fatal(result.Execution)
	}
}

func TestComfyImagePromptEscapingKeepsWorkflowJSON(t *testing.T) {
	var capturedPrompt string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/prompt":
			var body map[string]any
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Error("workflow JSON broken:", err)
			}
			prompt, _ := body["prompt"].(map[string]any)
			enc, _ := prompt["6"].(map[string]any)
			inputs, _ := enc["inputs"].(map[string]any)
			capturedPrompt, _ = inputs["text"].(string)
			_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": "p2"})
		case r.URL.Path == "/history/p2":
			_ = json.NewEncoder(w).Encode(comfyCompleted("p2", "orafo_00001_.png"))
		case r.URL.Path == "/view":
			raw, _ := base64.StdEncoding.DecodeString(comfyTestPNG)
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	g := &Gateway{ComfyImage: Channel{server.URL, "comfy-local", "k", true}, Client: server.Client()}
	tricky := "她说：\"关门\"，\n 立即"
	result, err := g.Generate(context.Background(), comfyReq("comfy-local", "", tricky))
	if err != nil || result.Outcome != "confirmed_succeeded" {
		t.Fatal(err, result.Outcome)
	}
	if capturedPrompt != tricky {
		t.Fatal("prompt not round-tripped:", capturedPrompt)
	}
}

func TestComfyImageHistoryErrorIsConfirmedFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/prompt" {
			_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": "p3"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"p3": map[string]any{"status": map[string]any{"completed": false, "status_str": "error"}, "messages": []any{}}})
	}))
	defer server.Close()
	g := &Gateway{ComfyImage: Channel{server.URL, "comfy-local", "k", true}, Client: server.Client()}
	_, err := g.Generate(context.Background(), comfyReq("comfy-local", "", "test"))
	if err == nil {
		t.Fatal("comfy error accepted")
	}
	if ge, ok := err.(*Error); !ok || ge.Certainty != "confirmed_failed" {
		t.Fatal(err)
	}
}

func TestComfyImagePollTimeoutIsUnknownOutcome(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/prompt" {
			_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": "p4"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{})
	}))
	defer server.Close()
	g := &Gateway{ComfyImage: Channel{server.URL, "comfy-local", "k", true}, Client: server.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err := g.Generate(ctx, comfyReq("comfy-local", "", "test"))
	if err == nil {
		t.Fatal("timeout accepted")
	}
	if ge, ok := err.(*Error); !ok || ge.Certainty != "unknown_outcome" {
		t.Fatal(err)
	}
}

func TestComfyImageRejectsNonImageOutput(t *testing.T) {
	server := comfyTestServer(t, "p5", "orafo_00001_.png", func(call int) map[string]any {
		return comfyCompleted("p5", "orafo_00001_.png")
	}, []byte("not-an-image"))
	defer server.Close()
	g := &Gateway{ComfyImage: Channel{server.URL, "comfy-local", "k", true}, Client: server.Client()}
	_, err := g.Generate(context.Background(), comfyReq("comfy-local", "", "test"))
	if err == nil {
		t.Fatal("non-image bytes accepted")
	}
	if ge, ok := err.(*Error); !ok || ge.Certainty != "confirmed_failed" {
		t.Fatal(err)
	}
}

func TestComfyImageRejectsUnsupportedSize(t *testing.T) {
	g := &Gateway{ComfyImage: Channel{Endpoint: "http://127.0.0.1:8188", Model: "comfy-local", APIKey: "k", AllowHTTP: true}}
	err := g.Validate(comfyReq("comfy-local", "512x512", "test"))
	if err == nil {
		t.Fatal("unsupported comfy size accepted")
	}
	if ge, ok := err.(*Error); !ok || ge.Code != "CONTROL_UNSUPPORTED" {
		t.Fatal(err)
	}
}
