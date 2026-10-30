package data

import (
	"context"
	"testing"
)

func TestStarredSkillPreferencesPGOlderClientPreservesStars(t *testing.T) {
	store, owner := controlsPGOwner(t)
	ctx := context.Background()
	input := DefaultAccountPreferences()
	stars := []string{"skill-alpha", "skill-beta"}
	input.StarredSkillIds = &stars
	first, err := store.SaveAccountPreferences(ctx, owner, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	if first.StarredSkillIds == nil || len(*first.StarredSkillIds) != 2 {
		t.Fatal("stars not saved", first)
	}
	older := DefaultAccountPreferences()
	older.WatermarkText = "旧客户端"
	saved, err := store.SaveAccountPreferences(ctx, owner, first.Revision, older)
	if err != nil || saved.StarredSkillIds == nil || len(*saved.StarredSkillIds) != 2 || (*saved.StarredSkillIds)[0] != "skill-alpha" {
		t.Fatal("older client erased starred skills", saved, err)
	}
	empty := []string{}
	older.StarredSkillIds = &empty
	cleared, err := store.SaveAccountPreferences(ctx, owner, saved.Revision, older)
	if err != nil || cleared.StarredSkillIds == nil || len(*cleared.StarredSkillIds) != 0 {
		t.Fatal("explicit empty starred skills could not clear under CAS", cleared, err)
	}
}
