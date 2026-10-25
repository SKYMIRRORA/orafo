package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAgentMediaConfigurationPinsAccountAndImplementedReceipt(t *testing.T) {
	g := &Gateway{Image: Channel{Endpoint: "https://example.com/v1/image_generation", Model: "image-01", APIKey: "private-image-fixture"}, ImageProtocol: "minimax", ImageResponseFormat: "base64", Speech: Channel{Endpoint: "https://example.com/api/v1/services/aigc/multimodal-generation/generation", Model: "qwen3-tts-flash", APIKey: "private-voice-fixture"}, SpeechProtocol: "dashscope", SpeechVoice: "Cherry", Video: Channel{Endpoint: "https://example.com", Model: "MiniMax-H3", APIKey: "private-video-fixture"}, VideoProtocol: "minimax", Client: &http.Client{}}
	for _, modality := range []string{"image", "speech", "video"} {
		t.Run(modality, func(t *testing.T) {
			cap, first, err := g.AgentMediaConfiguration(modality)
			if err != nil || !cap.Available || len(first) != 64 {
				t.Fatalf("implemented route unavailable: %s %v", modality, err)
			}
			if modality == "image" {
				sizes := cap.Parameters["size"]
				if sizes.Default != "1024x1024" || len(sizes.Options) != 9 {
					t.Fatal("actual image policy omitted executable size controls")
				}
				for _, size := range sizes.Options {
					if !ImageSizeAllowed(g.ImageProtocol, size) {
						t.Fatalf("unimplemented size advertised: %s", size)
					}
				}
			}
			raw, _ := json.Marshal(cap)
			if strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "example.com") {
				t.Fatal("public capability disclosed routing credentials")
			}
			changed := *g
			switch modality {
			case "image":
				changed.Image.APIKey += "-other-account"
			case "speech":
				changed.Speech.APIKey += "-other-account"
			case "video":
				changed.Video.APIKey += "-other-account"
			}
			_, second, err := changed.AgentMediaConfiguration(modality)
			if err != nil || second == first {
				t.Fatal("account substitution did not change binding")
			}
		})
	}
	g.VideoProtocol, g.Video.Model = "wan", "wan3.0-video"
	if _, _, err := g.AgentMediaConfiguration("video"); err == nil {
		t.Fatal("unconnected durable receipt advertised as ready")
	}
	if _, _, err := g.AgentMediaConfiguration("music"); err == nil {
		t.Fatal("TTS advertised as music")
	}
	var missing *Gateway
	if _, _, err := missing.AgentMediaConfiguration("image"); err == nil {
		t.Fatal("missing route accepted")
	}
}
