package data

import (
	"context"
	"testing"
)

func TestComposerPreferencesPGOlderClientPreservesNewModelChoices(t *testing.T) {
	store, owner := controlsPGOwner(t)
	ctx := context.Background()
	input := DefaultAccountPreferences()
	input.ComposerModels = &ComposerModelPreferences{Image: "qwen-image-2.0"}
	first, err := store.SaveAccountPreferences(ctx, owner, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	older := DefaultAccountPreferences()
	older.WatermarkText = "旧客户端"
	saved, err := store.SaveAccountPreferences(ctx, owner, first.Revision, older)
	if err != nil || saved.ComposerModels == nil || saved.ComposerModels.Image != "qwen-image-2.0" {
		t.Fatal("older client erased newer model preferences", saved, err)
	}
	older.ComposerModels = &ComposerModelPreferences{}
	cleared, err := store.SaveAccountPreferences(ctx, owner, saved.Revision, older)
	if err != nil || cleared.ComposerModels != nil {
		t.Fatal("explicit empty model preferences could not clear under CAS", cleared, err)
	}
}
