package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestFadesV4OpenAPIExactEnvelopeAndIndependentArms(t *testing.T) {
	raw, e := json.Marshal(OpenAPI())
	if e != nil {
		t.Fatal(e)
	}
	var api domain.Row
	if e = json.Unmarshal(raw, &api); e != nil {
		t.Fatal(e)
	}
	row := domain.DecodeRow
	schemas := row(row(api["components"])["schemas"])
	props := func(name string) domain.Row { return row(row(schemas[name])["properties"]) }
	if row(props("RenderPlanV4")["schemaVersion"])["const"] != float64(4) || row(props("RenderPlanV3")["schemaVersion"])["const"] != float64(3) {
		t.Fatal("version documentation drift")
	}
	a := props("RenderAudioV4")
	if row(a["envelopeEngine"])["const"] != domain.RenderAudioEnvelopeEngineV4 || row(a["policyVersion"])["const"] != domain.RenderAudioPolicyVersionV4 {
		t.Fatal("envelope fixed engine")
	}
	c := props("RenderAudioContributorV4")
	if c["usageId"] == nil || c["envelope"] == nil || c["RenderAudioContributor"] != nil {
		t.Fatal("embedded contributor is not flattened", c)
	}
	required := row(schemas["RenderAudioContributorV4"])["required"].([]any)
	found := false
	for _, v := range required {
		if v == "envelope" {
			found = true
		}
	}
	if !found {
		t.Fatal("nullable envelope not required")
	}
	if row(props("RenderAudioEnvelopeV4")["audioFades"])["$ref"] != "#/components/schemas/ClipAudioFades" {
		t.Fatal("fade schema weakened")
	}
	if row(a["gainRange"])["minItems"] != float64(2) {
		t.Fatal("gain tuple became object")
	}
	paths := row(api["paths"])
	for _, suffix := range []string{"/prepare", "/requests/{requestID}", "/tickets/{ticketID}", "/tickets/{ticketID}/file"} {
		if paths["/projects/{projectID}/render-preview/program-v4"+suffix] == nil {
			t.Fatal("missing V4 route", suffix)
		}
	}
	render := row(row(paths["/projects/{projectID}/render"])["post"])
	content := row(row(row(render["requestBody"])["content"])["application/json"])
	arms := row(content["schema"])["oneOf"].([]any)
	if len(arms) != 5 {
		t.Fatal("render arms", len(arms))
	}
	for i, v := range arms {
		p := row(row(v)["properties"])
		if row(p["schemaVersion"])["const"] != float64(i+2) {
			t.Fatal("wrong schema arm", i)
		}
	}
}
