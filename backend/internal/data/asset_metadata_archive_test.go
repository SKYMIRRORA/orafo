package data

import (
	"orafo/internal/domain"
	"testing"
)

func TestAssetMetadataArchiveRejectsMalformedFields(t *testing.T) {
	for _, row := range []domain.Row{{"displayName": "x", "tags": []any{3}, "purpose": ""}, {"displayName": "x", "tags": []string{}, "purpose": 3}, {"displayName": "x", "tags": nil, "purpose": ""}} {
		if _, e := assetMetadataArchiveValues(row); e == nil {
			t.Fatal("malformed metadata silently coerced", row)
		}
	}
}
