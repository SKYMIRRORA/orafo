package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestPictureMotionV5OpenAPIExactNullableIntentAndFlatProfile(t *testing.T) {
	raw, e := json.Marshal(OpenAPI())
	if e != nil {
		t.Fatal(e)
	}
	var api domain.Row
	_ = json.Unmarshal(raw, &api)
	row := domain.DecodeRow
	schemas := row(row(api["components"])["schemas"])
	props := func(n string) domain.Row { return row(row(schemas[n])["properties"]) }
	profile := props("RenderExecutionProfileV5")
	for _, key := range []string{"id", "rendererVersion", "digest", "probeSchemaVersion", "ffmpegBuildDigest", "ffprobeBuildDigest", "captionEngineVersion", "motionSamplingPolicy", "motionExecutor", "motionPixelPolicy", "maxMotionSamples", "maxMotionGraphBytes"} {
		if profile[key] == nil {
			t.Fatal("missing flat profile", key)
		}
	}
	if profile["RenderExecutionProfile"] != nil || row(profile["id"])["const"] != domain.RenderProfileIDV5 || row(profile["maxMotionSamples"])["const"] != float64(100000) || row(profile["maxMotionGraphBytes"])["const"] != float64(32<<20) {
		t.Fatal(profile)
	}
	if len(row(schemas["RenderVisualV5"])["oneOf"].([]any)) != 3 {
		t.Fatal("missing distinct layer contracts")
	}
	receipt := row(schemas["ClipPictureMotionCommandReceipt"])
	required := receipt["required"].([]any)
	for _, key := range []string{"visual", "pictureMotion", "usageRevision", "durationTick", "actorId", "branchId", "result"} {
		found := false
		for _, r := range required {
			found = found || r == key
		}
		if !found {
			t.Fatal("missing receipt field", key)
		}
	}
	for _, version := range []string{"V3", "V4"} {
		p := props("RenderExecutionProfile" + version)
		if p["motionSamplingPolicy"] != nil || p["maxMotionSamples"] != nil {
			t.Fatal("old profile was changed")
		}
	}
	if row(props("RenderReportV5")["toolchain"])["$ref"] != "#/components/schemas/RenderExecutionProfileV5" || props("RenderReportV5")["durationSeconds"] == nil {
		t.Fatal("report embedding not flattened")
	}
	paths := row(api["paths"])
	for _, suffix := range []string{"/prepare", "/requests/{requestID}", "/tickets/{ticketID}", "/tickets/{ticketID}/file"} {
		if paths["/projects/{projectID}/render-preview/program-v5"+suffix] == nil {
			t.Fatal(suffix)
		}
	}
	if paths["/projects/{projectID}/render/{exportID}/cancel"] == nil {
		t.Fatal("missing strict cancellation")
	}
}
