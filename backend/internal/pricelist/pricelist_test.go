package pricelist

import "testing"

func TestPublishedQuotes(t *testing.T) {
	text, err := QuoteCall(Call{Modality: "text", Model: "MiniMax-M3", InputTokens: 4000, OutputTokens: 2000})
	if err != nil || text.Credits != 25 || text.Version != Version {
		t.Fatal(text, err)
	}
	image, err := QuoteCall(Call{Modality: "image", Model: "image-01", Images: 1})
	if err != nil || image.Credits != 25 {
		t.Fatal(image, err)
	}
	small, err := QuoteCall(Call{Modality: "image", Model: "doubao-seedream-5-0-pro-260628", Images: 1, Width: 1024, Height: 1024, InputImages: 1})
	if err != nil || small.Credits != 300 || small.SKU != "edit.seedream5.pro.le1.5k" {
		t.Fatal(small, err)
	}
	large, err := QuoteCall(Call{Modality: "image", Model: "doubao-seedream-5-0-pro-260628", Images: 1, Width: 2000, Height: 2000, InputImages: 3})
	if err != nil || large.Credits != 640 {
		t.Fatal(large, err)
	}
	speech, err := QuoteCall(Call{Modality: "speech", Model: "qwen3-tts-flash", Characters: 40})
	if err != nil || speech.Credits != 3 {
		t.Fatal(speech, err)
	}
	video, err := QuoteCall(Call{Modality: "video", Model: "MiniMax-H3", DurationSeconds: 6, Resolution: "768P", InputImages: 1})
	if err != nil || video.Credits != 3000 || video.Version != Version {
		t.Fatal(video, err)
	}
	max, err := QuoteCall(Call{Modality: "video", Model: "MiniMax-H3-Max", DurationSeconds: 6, Resolution: "480P", InputImages: 3})
	if err != nil || max.Credits != 2480 || max.SKU != "video.h3max.480" {
		t.Fatal(max, err)
	}
	wan, err := QuoteCall(Call{Modality: "video", Model: "wan3.0-video", DurationSeconds: 5, Resolution: "720P"})
	if err != nil || wan.Credits != 3000 {
		t.Fatal(wan, err)
	}
	seedance, err := QuoteCall(Call{Modality: "video", Model: "doubao-seedance-2-5-260628", DurationSeconds: 5, Resolution: "720p"})
	if err != nil || seedance.Credits != 7560 {
		t.Fatal(seedance, err)
	}
	older, err := QuoteCall(Call{Modality: "video", Model: "doubao-seedance-2-0-260128", DurationSeconds: 5, Resolution: "480p"})
	if err != nil || older.Credits != 2310 {
		t.Fatal(older, err)
	}
	pro, err := QuoteCall(Call{Modality: "image", Model: "qwen-image-3.0-pro", Images: 1, Width: 1024, Height: 1024, InputImages: 1})
	if err != nil || pro.Credits != 270 || pro.SKU != "image.qwen30.pro.1k" {
		t.Fatal(pro, err)
	}
	largeQwen, err := QuoteCall(Call{Modality: "image", Model: "qwen-image-3.0-pro", Images: 1, Width: 2048, Height: 2048})
	if err != nil || largeQwen.Credits != 500 || largeQwen.SKU != "image.qwen30.pro.2k" {
		t.Fatal(largeQwen, err)
	}
	standard, err := QuoteCall(Call{Modality: "image", Model: "qwen-image-3.0", Images: 1, Width: 1536, Height: 1024, InputImages: 2})
	if err != nil || standard.Credits != 220 || standard.SKU != "image.qwen30" {
		t.Fatal(standard, err)
	}
	local, err := QuoteCall(Call{Modality: "image", Model: "qwen-image-2.1", Images: 1, InputImages: 1})
	if err != nil || local.Credits != 1 || local.SKU != "image.local.qwen21" {
		t.Fatal(local, err)
	}
	for _, c := range []Call{{Modality: "dictation", Model: "qwen3-asr-flash"}, {Modality: "asr", Model: "asr-1.0"}, {Modality: "video", Model: "wan3.0-video-prime", DurationSeconds: 5, Resolution: "720P"}, {Modality: "video", Model: "viduq4-preview", DurationSeconds: 5, Resolution: "720p"}, {Modality: "text", Model: "other", InputTokens: 10, OutputTokens: 10}, {Modality: "image", Model: "comfy-local", Images: 1, Width: 1024, Height: 1024}} {
		if _, err = QuoteCall(c); err == nil {
			t.Fatal("unpriced call quoted", c)
		}
	}
}

func TestSovitsLocalSpeechQuote(t *testing.T) {
	small, err := QuoteCall(Call{Modality: "speech", Model: "gptsovits-v2", Characters: 40})
	if err != nil || small.Credits != 1 || small.SKU != "speech.sovits.local" || small.Version != "sovits-local-2026-10-30" {
		t.Fatal(small, err)
	}
	mid, err := QuoteCall(Call{Modality: "speech", Model: "gptsovits-v2", Characters: 1500})
	if err != nil || mid.Credits != 2 || mid.SKU != "speech.sovits.local" {
		t.Fatal(mid, err)
	}
	if _, err = QuoteCall(Call{Modality: "speech", Model: "gptsovits-v2", Characters: 0}); err == nil {
		t.Fatal("empty sovits text quoted")
	}
}

