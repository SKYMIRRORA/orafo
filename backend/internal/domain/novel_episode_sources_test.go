package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNovelEpisodeCommandTrustBoundary(t *testing.T) {
	uuid := func(n string) string { return n + n + n + n + n + n + n + n + "-1111-4111-8111-111111111111" }
	link := NovelEpisodeLinkInput{ID: uuid("1"), ParentProjectID: uuid("2"), ParentBranchID: uuid("3"), ParentScriptID: uuid("4"), HandoffNoteID: uuid("5")}
	reuse := NovelEpisodePropReuseInput{ID: uuid("1"), EntityID: uuid("2"), LinkID: uuid("3"), SourceEntityID: uuid("4"), SourceTakeID: uuid("5"), AssetID: uuid("6"), SHA256: strings.Repeat("a", 64), Label: strings.Repeat("钥", 300), X: -50, Y: 50}
	for _, item := range []struct {
		kind  string
		value any
	}{{NovelEpisodeLinkCommand, link}, {NovelEpisodePropReuseCommand, reuse}} {
		raw, err := json.Marshal(item.value)
		if err != nil {
			t.Fatal(err)
		}
		canonical, err := DecodeNovelEpisodeCommand(item.kind, raw)
		if err != nil {
			t.Fatal(item.kind, err)
		}
		if string(canonical) != string(raw) {
			t.Fatal("typed original intent changed", string(canonical))
		}
		for _, suffix := range []string{` {}`, ` null`} {
			if _, err = DecodeNovelEpisodeCommand(item.kind, append(append([]byte{}, raw...), []byte(suffix)...)); err == nil {
				t.Fatal("second JSON value admitted")
			}
		}
	}
	raw, _ := json.Marshal(reuse)
	for _, name := range []string{"unknown-grant", "storage-key", "missing-source", "bad-sha", "label-limit", "placement-limit"} {
		t.Run(name, func(t *testing.T) {
			var payload map[string]any
			if err := json.Unmarshal(raw, &payload); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "unknown-grant":
				payload["approved"] = true
			case "storage-key":
				payload["storageKey"] = "parent/private.png"
			case "missing-source":
				delete(payload, "sourceTakeId")
			case "bad-sha":
				payload["sha256"] = "https://untrusted.example/original"
			case "label-limit":
				payload["label"] = strings.Repeat("钥", 301)
			case "placement-limit":
				payload["x"] = 1000001
			}
			bad, _ := json.Marshal(payload)
			if _, err := DecodeNovelEpisodeCommand(NovelEpisodePropReuseCommand, bad); err == nil {
				t.Fatal("caller-controlled source or authority accepted", name)
			}
		})
	}
	if _, err := DecodeNovelEpisodeCommand("take.reuse", raw); err == nil {
		t.Fatal("ordinary reuse gained cross-project semantics")
	}
}
