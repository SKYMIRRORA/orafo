package domain

import (
	"strings"
	"testing"
)

func TestCreativeToolRequestProfilesAndSourceBoundaries(t *testing.T) {
	for _, profile := range []string{"ai-animation", "script-to-animation", "image-to-anime", "chibi-maker", "ugc-video", "ai-ads", "ai-film-maker", "ai-influencer"} {
		in := CreativeToolRequest{OperationID: ID(), Profile: profile, Prompt: "雨天邮局", Script: "  .INT. 邮局\r\n\r\n原稿\r\n", Subject: "绿色围巾的邮差", Product: "陶瓷杯", SellingPoints: "杯口圆润"}
		if profile == "image-to-anime" {
			in.ReferenceAssetID, in.SourceProjectID, in.SourceBranchID, in.SourceEntityID = ID(), ID(), ID(), ID()
		}
		got, e := NormalizeCreativeToolRequest(in)
		if e != nil {
			t.Fatal(profile, e)
		}
		if got.Script != in.Script || got.Title == "" || CompileCreativeToolPrompt(got) == "" {
			t.Fatal("lost source", profile)
		}
		if !CreativeToolImage(profile) && got.DurationSeconds != 30 {
			t.Fatal("duration", got)
		}
		if CreativeToolDerivedID(in.OperationID, "image") != CreativeToolDerivedID(in.OperationID, "image") {
			t.Fatal("unstable identity")
		}
	}
	for _, in := range []CreativeToolRequest{
		{OperationID: ID(), Profile: "image-to-anime", ReferenceAssetID: ID()},
		{OperationID: ID(), Profile: "ai-influencer", Prompt: "口播"},
		{OperationID: ID(), Profile: "ai-ads", Product: "杯子"},
		{OperationID: ID(), Profile: "script-to-animation", Script: " \r\n"},
		{OperationID: ID(), Profile: "chibi-maker", Subject: "人物", ReferenceAssetID: ID()},
		{OperationID: ID(), Profile: "ai-animation", Prompt: strings.Repeat("界", 2001)},
		{OperationID: ID(), Profile: "ai-animation", Prompt: "ok", Ratio: "adaptive"},
		{OperationID: ID(), Profile: "ai-animation", Prompt: "ok", DurationSeconds: 31},
		{OperationID: ID(), Profile: "ai-influencer;exec", Prompt: "ok"},
	} {
		if _, e := NormalizeCreativeToolRequest(in); e == nil {
			t.Fatal("accepted invalid input", in.Profile)
		}
	}
}
