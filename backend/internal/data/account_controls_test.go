package data

import (
	"context"
	"strconv"
	"strings"
	"testing"
)

func TestParseRedeemCatalog(t *testing.T) {
	empty, err := ParseRedeemCatalog("  ")
	if err != nil || len(empty) != 0 {
		t.Fatal(empty, err)
	}
	catalog, err := ParseRedeemCatalog(" welcome=1000:30, TEAM-1=5000:90 ")
	if err != nil || catalog["WELCOME"].Credits != 1000 || catalog["WELCOME"].Days != 30 || catalog["TEAM-1"].Credits != 5000 {
		t.Fatal(catalog, err)
	}
	for _, raw := range []string{"AB=10:1", "WELCOME=0:30", "WELCOME=10:0", "WELCOME=10", "WELCOME=10:30,WELCOME=11:30"} {
		if _, err = ParseRedeemCatalog(raw); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestNormalizeAccountPreferences(t *testing.T) {
	prefs, err := NormalizeAccountPreferences(AccountPreferences{Appearance: "light", WatermarkShow: false, WatermarkText: " 预览 ", PluginIDs: []string{"service-text", "remote", "service-text"}, BudgetEnabled: true, BudgetThreshold: 2500, Generation: "automatic"})
	if err != nil || prefs.Appearance != "light" || prefs.WatermarkText != "预览" || len(prefs.PluginIDs) != 1 || prefs.PluginIDs[0] != "service-text" || prefs.Generation != "automatic" {
		t.Fatal(prefs, err)
	}
	if _, err = NormalizeAccountPreferences(AccountPreferences{WatermarkText: "AI生成", BudgetThreshold: 0}); err == nil {
		t.Fatal("threshold")
	}
}

func TestNormalizeComposerModelPreferences(t *testing.T) {
	for _, id := range []string{"bad id", " bad", "bad\tmodel", strings.Repeat("x", 81)} {
		prefs := DefaultAccountPreferences()
		prefs.ComposerModels = &ComposerModelPreferences{Image: id}
		if _, err := NormalizeAccountPreferences(prefs); err == nil {
			t.Fatalf("invalid model ID accepted: %q", id)
		}
	}
	prefs := DefaultAccountPreferences()
	prefs.ComposerModels = &ComposerModelPreferences{Image: "qwen-image-2.0", Audio: "seed-audio-1.0"}
	got, err := NormalizeAccountPreferences(prefs)
	if err != nil || got.ComposerModels == nil || got.ComposerModels.Image != "qwen-image-2.0" {
		t.Fatal(got, err)
	}
}

func TestProjectSettledCreditsRejectsBadID(t *testing.T) {
	_, err := (&Store{}).ProjectSettledCredits(context.Background(), "workspace", "not-a-uuid")
	if err == nil || !strings.Contains(err.Error(), "项目编号无效") {
		t.Fatal(err)
	}
}

func TestNormalizeStarredSkillIds(t *testing.T) {
	prefs := DefaultAccountPreferences()
	bad := []string{"bad id"}
	prefs.StarredSkillIds = &bad
	if _, err := NormalizeAccountPreferences(prefs); err == nil {
		t.Fatal("whitespace skill id accepted")
	}
	ok := []string{"skill-a", "skill-b", "skill-a"}
	prefs.StarredSkillIds = &ok
	got, err := NormalizeAccountPreferences(prefs)
	if err != nil || got.StarredSkillIds == nil || len(*got.StarredSkillIds) != 2 || (*got.StarredSkillIds)[0] != "skill-a" {
		t.Fatal(got, err)
	}
	over := make([]string, 65)
	for i := range over {
		over[i] = "skill-" + strconv.Itoa(i)
	}
	prefs.StarredSkillIds = &over
	if _, err = NormalizeAccountPreferences(prefs); err == nil {
		t.Fatal("65 skills accepted")
	}
}
