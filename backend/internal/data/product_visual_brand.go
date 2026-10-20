package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
)

type productVisualBrandPlacementKey struct{}
type productVisualBrandPlacement struct {
	CommandID, PayloadHash, DesignID string
	Layers                           map[string]domain.BrandLayerRef
}

// Called only after the method's fixed source, full design and actual original
// bytes have been verified in the current transaction. This is not a wire flag.
// Existing brand geometry/source checks still run after this one narrow grant.
func productVisualBrandContext(ctx context.Context, c domain.Command, design string, request domain.ProductVisualDesignRequestV1) context.Context {
	grant := productVisualBrandPlacement{CommandID: c.CommandID, PayloadHash: Hash(string(c.Payload)), DesignID: design, Layers: map[string]domain.BrandLayerRef{}}
	if request.Properties != nil {
		for _, layer := range request.Properties.Elements {
			if layer.BrandRef != nil {
				grant.Layers[layer.ID] = *layer.BrandRef
			}
		}
	}
	return context.WithValue(ctx, productVisualBrandPlacementKey{}, grant)
}
func productVisualBrandPlacementAllowed(x *commandTx, entity string, layer domain.Row) bool {
	grant, ok := x.ctx.Value(productVisualBrandPlacementKey{}).(productVisualBrandPlacement)
	if !ok || grant.CommandID != x.c.CommandID || grant.PayloadHash != Hash(string(x.c.Payload)) || grant.DesignID != entity {
		return false
	}
	expected, ok := grant.Layers[domain.String(layer, "id")]
	if !ok {
		return false
	}
	var actual domain.BrandLayerRef
	if json.Unmarshal(marshalJSON(layer["brandRef"]), &actual) != nil {
		return false
	}
	return reflect.DeepEqual(expected, actual) && domain.String(layer, "assetId") == actual.AssetID && domain.String(layer, "url") == "/api/v1/assets/"+actual.AssetID+"/file"
}
