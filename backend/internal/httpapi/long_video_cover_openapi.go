package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerLongVideoCoverOpenAPI(paths, schemas domain.Row) {
	b := researchSchemaBuilder{schemas: schemas}
	for _, v := range []any{harness.LongVideoCoverRequestV1{}, harness.LongVideoCoverPlanV1{}, harness.LongVideoCoverCandidateV1{}, harness.LongVideoCoverReceiptV1{}, harness.LongVideoCoverReviewPreviewRequestV1{}, harness.LongVideoCoverReviewPlanV1{}, harness.LongVideoCoverReviewRequestV1{}, harness.LongVideoCoverReviewReceiptV1{}, harness.LongVideoCoverReviewLookupV1{}, harness.LongVideoCoverCollectionV1{}} {
		t := reflect.TypeOf(v)
		schemas[t.Name()] = b.structure(t)
	}
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	constant := func(v any) domain.Row { return domain.Row{"const": v} }
	sha := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	integer := func(min, max int64) domain.Row { return domain.Row{"type": "integer", "minimum": min, "maximum": max} }
	for _, n := range []string{"LongVideoCoverRequestV1", "LongVideoCoverPlanV1", "LongVideoCoverReceiptV1", "LongVideoCoverReviewPreviewRequestV1", "LongVideoCoverReviewPlanV1", "LongVideoCoverReviewReceiptV1", "LongVideoCoverReviewLookupV1", "LongVideoCoverCollectionV1", "LongVideoCoverFrameV1", "LongVideoCoverCropV1"} {
		p := props(n)
		p["schemaVersion"] = constant(1)
		for _, key := range []string{"invocationId", "operationId", "branchId", "variantBranchId", "designId", "coverOperationId", "usageId"} {
			if _, exists := p[key]; exists {
				p[key] = UUIDSchema()
			}
		}
		for _, key := range []string{"digest", "adoptionDigest", "sourceDigest", "usageDigest", "coverPlanDigest", "sourceSHA256", "sha256", "sourceFrameSHA256", "decoderSHA256", "decoderLogSHA256"} {
			if _, exists := p[key]; exists {
				p[key] = sha
			}
		}
	}
	for _, key := range []string{"runId", "assetId", "takeId", "frameAssetId", "frameTakeId", "cropAssetId", "cropTakeId"} {
		props("LongVideoCoverCandidateV1")[key] = UUIDSchema()
	}
	for _, key := range []string{"sha256", "planDigest", "inputDigest", "profileDigest", "designDigest"} {
		props("LongVideoCoverCandidateV1")[key] = sha
	}
	props("LongVideoCoverRequestV1")["sourceTick"] = integer(0, 3600000)
	props("LongVideoCoverRequestV1")["title"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 120}
	props("LongVideoCoverPlanV1")["kind"] = constant("long-video-cover-preview")
	props("LongVideoCoverReceiptV1")["kind"] = constant("long-video-cover-admission")
	props("LongVideoCoverReceiptV1")["state"] = domain.Row{"enum": []string{"accepted", "not_found"}}
	props("LongVideoCoverReceiptV1")["jobState"] = domain.Row{"enum": []string{"", "queued", "running", "unknown", "cancelled", "delivered"}}
	props("LongVideoCoverReviewPlanV1")["kind"] = constant("long-video-cover-review-preview")
	props("LongVideoCoverReviewReceiptV1")["kind"] = constant("long-video-cover-review")
	props("LongVideoCoverReviewReceiptV1")["state"] = domain.Row{"enum": []string{"applied", "rejected"}}
	props("LongVideoCoverReviewLookupV1")["kind"] = constant("long-video-cover-review-lookup")
	props("LongVideoCoverReviewLookupV1")["state"] = domain.Row{"enum": []string{"found", "not_found"}}
	props("LongVideoCoverCollectionV1")["kind"] = constant("long-video-cover-history")
	checks := []string{"actual-source-frame", "current-crop", "complete-readable-title"}
	props("LongVideoCoverReviewPlanV1")["checkIds"] = constant(checks)
	props("LongVideoCoverReviewRequestV1")["acknowledgedCheckIds"] = constant(checks)
	props("LongVideoCoverReviewRequestV1")["viewedActualImage"] = constant(true)
	for _, key := range []string{"width", "height"} {
		props("LongVideoCoverPlanV1")[key] = domain.Row{"enum": []int{1080, 1920}}
		props("LongVideoCoverCandidateV1")[key] = domain.Row{"enum": []int{1080, 1920}}
	}
	for _, n := range []string{"LongVideoCoverPlanV1", "LongVideoCoverReviewPlanV1"} {
		props(n)["methodRevision"] = integer(1, 9007199254740991)
	}
	props("LongVideoCoverPlanV1")["usageRevision"] = integer(1, 9007199254740991)
	props("LongVideoCoverReviewPlanV1")["designRevision"] = integer(1, 9007199254740991)
	props("LongVideoCoverFrameV1")["timebase"] = domain.Row{"type": "string", "pattern": "^[1-9][0-9]*/[1-9][0-9]*$"}
	for _, key := range []string{"requestedSourceTick", "allowedStartTick", "allowedEndTick"} {
		props("LongVideoCoverFrameV1")[key] = integer(0, 3600000)
	}
	for _, n := range []string{"LongVideoCoverFrameV1", "LongVideoCoverCropV1"} {
		props(n)["size"] = integer(1, 32<<20)
	}
	props("LongVideoCoverCandidateV1")["bytes"] = integer(1, 32<<20)
	for _, key := range []string{"covers", "reviews"} {
		props("LongVideoCoverCollectionV1")[key].(domain.Row)["maxItems"] = 256
	}
	route := func(path, method, in, out string) {
		entry, ok := paths[path].(domain.Row)
		if !ok {
			entry = domain.Row{}
			paths[path] = entry
		}
		op := domain.Row{"responses": domain.Row{"200": domain.Row{"description": "Original typed record; image existence is not independent human review", "content": domain.Row{"application/json": domain.Row{"schema": ref(out)}}}, "403": domain.Row{"description": "Current authority denied"}, "409": domain.Row{"description": "Original source, cut, design or pending operation differs"}, "503": domain.Row{"description": "Fixed renderer or original proof unavailable"}}}
		if method == "get" {
			op["parameters"] = []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}
		} else {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(in)}}}
		}
		entry[method] = op
	}
	const inv = "/projects/{projectID}/long-video-methods/invocations/{invocationID}"
	route(inv+"/cover-preview", "post", "LongVideoCoverRequestV1", "LongVideoCoverPlanV1")
	route(inv+"/covers", "post", "LongVideoCoverPlanV1", "LongVideoCoverReceiptV1")
	route(inv+"/covers", "get", "", "LongVideoCoverCollectionV1")
	route(inv+"/covers/{operationID}", "get", "", "LongVideoCoverReceiptV1")
	route(inv+"/cover-review-preview", "post", "LongVideoCoverReviewPreviewRequestV1", "LongVideoCoverReviewPlanV1")
	route(inv+"/cover-reviews", "post", "LongVideoCoverReviewRequestV1", "LongVideoCoverReviewReceiptV1")
	route(inv+"/cover-reviews/{operationID}", "get", "", "LongVideoCoverReviewLookupV1")
}
