package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestInterviewMethodOpenAPITypedReviewAndOriginalPaperPlan(t *testing.T) {
	api := OpenAPI()
	schemas := api["components"].(domain.Row)["schemas"].(domain.Row)
	paths := api["paths"].(domain.Row)
	count := 0
	for route := range paths {
		if strings.Contains(route, "/interview-methods") {
			count++
		}
	}
	if count != 25 {
		t.Fatal("dedicated routes incomplete", count)
	}
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	if props("InterviewPlanV1")["command"].(domain.Row)["$ref"] != "#/components/schemas/InterviewProgramCommandV1" {
		t.Fatal("private original interview command described as public union")
	}
	if props("InterviewOriginalCommandReceiptV1")["request"].(domain.Row)["$ref"] != "#/components/schemas/InterviewProgramCommandV1" {
		t.Fatal("read-only original receipt omitted private command shape")
	}
	if props("AudioDeliveryBusV1")["gainRange"].(domain.Row)["type"] != "array" {
		t.Fatal("actual gain pair incorrectly described")
	}
	if props("InterviewMethodSelectionV1")["dependencyLock"].(domain.Row)["$ref"] != "#/components/schemas/InterviewMethodDependencyLockV1" {
		t.Fatal("interview borrowed another method lock")
	}
	lock := props("InterviewMethodDependencyLockV1")["skill"].(domain.Row)["properties"].(domain.Row)["domainExecution"].(domain.Row)["properties"].(domain.Row)
	if lock["kind"].(domain.Row)["const"] != "interview-program" {
		t.Fatal("wrong execution union")
	}
	if props("InterviewPlanV1")["paper"].(domain.Row)["$ref"] != "#/components/schemas/PaperEditPlan" {
		t.Fatal("dedicated preview omitted original paper plan")
	}
	if props("InterviewMethodProposalV1")["decisions"].(domain.Row)["maxItems"] != 120 || props("InterviewMethodProposalV1")["chapters"].(domain.Row)["maxItems"] != 12 || props("InterviewMethodInputV1")["maxProgramDurationTick"].(domain.Row)["maximum"] != int64(3600000) {
		t.Fatal("whole source bounded contract missing")
	}
	action := schemas["InterviewMethodActionV1"].(domain.Row)["oneOf"].([]domain.Row)
	reviewFound := false
	for _, v := range action {
		p := v["properties"].(domain.Row)
		if p["kind"].(domain.Row)["const"] == "review" {
			reviewFound = true
			if p["checksDigest"] == nil || p["acknowledgedCheckIds"] == nil || v["additionalProperties"] != false {
				t.Fatal("review omitted exact independent checks")
			}
		}
	}
	if !reviewFound {
		t.Fatal("independent review absent")
	}
	var request InterviewMethodAdoptHTTPV1
	if json.Unmarshal([]byte(`{"plan":{},"humanApproved":true}`), &request) == nil {
		t.Fatal("caller approval bypass accepted")
	}
	var source domain.InterviewMethodSourceSelectionV1
	if json.Unmarshal([]byte(`{"transcriptId":"00000000-0000-4000-8000-000000000001","revision":1,"documentSHA256":"a","mediaSHA256":"a","clientPath":"C:/fake.wav"}`), &source) == nil {
		t.Fatal("client filesystem path accepted")
	}
}
