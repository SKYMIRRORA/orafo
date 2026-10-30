package creativeteam

import (
	"fmt"
	"orafo/internal/drama"
)

func ValidateRuntimeSelection(selection *RuntimeSelection) error {
	if selection == nil {
		return nil
	}
	if selection.RecipeRef.Kind != RecipeKind || !ValidRef(selection.RecipeRef) || selection.RecipeRef.Revision > 9007199254740991 || !KnownWorkType(selection.RecipeRef.ID) || !keyPattern.MatchString(selection.SlotID) {
		return fmt.Errorf("explicit recipe selection needs a known fixed recipe reference and exact slot")
	}
	return nil
}

func ParseRuntimeSelection(raw string) (*RuntimeSelection, error) {
	if raw == "" {
		return nil, nil
	}
	var selection RuntimeSelection
	if err := drama.StrictDecode([]byte(raw), &selection); err != nil {
		return nil, err
	}
	if err := ValidateRuntimeSelection(&selection); err != nil {
		return nil, err
	}
	return &selection, nil
}
