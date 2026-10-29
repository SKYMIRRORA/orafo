package httpapi

import "orafo/internal/domain"

func registerDramaStorySeriesOpenAPI(schemas domain.Row) {
	selection := obj(domain.Row{"id": UUIDSchema(), "revision": rwfInt(1, 9007199254740991), "digest": rwfHash()}, "id", "revision", "digest")
	schemas["DramaStorySeriesSelection"] = selection
	schemas["DramaStorySeriesSummary"] = obj(domain.Row{"selection": ref("DramaStorySeriesSelection"), "count": rwfInt(1, 8), "contextDigest": rwfHash()}, "selection", "count", "contextDigest")
	if row, ok := schemas["DramaProductionPrepareRequest"].(domain.Row); ok {
		row["properties"].(domain.Row)["storySeriesSelection"] = nullable(ref("DramaStorySeriesSelection"))
	}
	if row, ok := schemas["DramaProductionPrepared"].(domain.Row); ok {
		row["properties"].(domain.Row)["storySeries"] = ref("DramaStorySeriesSummary")
	}
}
