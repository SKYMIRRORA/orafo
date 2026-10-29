package httpapi

import (
	"net/http/httptest"
	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestSupplementalAPIWireContractAndBinaryOutput(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerSupplementalAPIOpenAPI(paths, schemas)
	capacity := schemas["BillingCapacityUsage"].(domain.Row)
	slots := capacity["properties"].(domain.Row)["generationInFlightSlots"].(domain.Row)
	if slots["type"] != "array" || slots["uniqueItems"] != true || slots["items"].(domain.Row)["type"] != "string" {
		t.Fatal("capacity requires scoped exact generation operation identities")
	}
	required := false
	for _, field := range capacity["required"].([]string) {
		if field == "generationInFlightSlots" {
			required = true
		}
	}
	if !required {
		t.Fatal("missing identities must not be interpreted as zero occupancy")
	}
	expectedPaths := []string{"/account/preferences", "/billing", "/billing/plan-intent", "/billing/projects/{projectID}/settled", "/billing/quote", "/billing/redemptions", "/billing/redemptions/{codeDigest}", "/billing/orders", "/billing/orders/{orderID}/cancel", "/billing/payment-webhook", "/assets/{assetID}/usages", "/projects/{projectID}/poster-export", "/openapi.json"}
	if len(paths) != len(expectedPaths) {
		t.Fatalf("direct handler contract drift: got %d paths", len(paths))
	}
	for _, path := range expectedPaths {
		if paths[path] == nil {
			t.Fatal("missing direct handler contract", path)
		}
	}
	for name, value := range map[string]any{"PosterExportLayout": artboard.PosterLayout{}, "PosterExportElement": artboard.PosterElement{}} {
		assertSupplementalJSONFields(t, name, schemas[name].(domain.Row), reflect.TypeOf(value))
	}
	purchase := schemas["BillingPurchase"].(domain.Row)["oneOf"].([]domain.Row)
	for _, variant := range purchase {
		assertSupplementalJSONFields(t, "BillingPurchase", variant, reflect.TypeOf(data.BillingPurchase{}))
	}
	usage := schemas["AssetLegacyUsage"].(domain.Row)["properties"].(domain.Row)
	for _, field := range []string{"clipId", "timelineId"} {
		variants, ok := usage[field].(domain.Row)["anyOf"].([]domain.Row)
		if !ok || len(variants) != 2 || variants[1]["type"] != "null" {
			t.Fatal("LEFT JOIN null must be preserved", field)
		}
	}
	post := paths["/projects/{projectID}/poster-export"].(domain.Row)["post"].(domain.Row)
	content := post["responses"].(domain.Row)["200"].(domain.Row)["content"].(domain.Row)
	if content["image/png"] == nil || content["application/zip"] == nil || content["application/json"] != nil {
		t.Fatal("poster export must remain a binary PNG-or-ZIP response")
	}
	if !strings.Contains(post["description"].(string), "no separate bearer write-scope guard") {
		t.Fatal("contract must describe actual CheckProject authorization, not invent a write guard")
	}
}

func TestSupplementalBillingWebhookUsesRawHMACHeadersAndTextErrors(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerSupplementalAPIOpenAPI(paths, schemas)
	op := paths["/billing/payment-webhook"].(domain.Row)["post"].(domain.Row)
	if security, ok := op["security"].([]domain.Row); !ok || len(security) != 0 {
		t.Fatal("webhook must override inherited session/bearer security")
	}
	headers := op["parameters"].([]domain.Row)
	for i, name := range []string{"X-Billing-Timestamp", "X-Billing-Signature"} {
		if headers[i]["name"] != name || headers[i]["required"] != true || headers[i]["in"] != "header" {
			t.Fatal("missing required payment signature header", name)
		}
	}
	t.Setenv("ORAFO_BILLING_WEBHOOK_SECRET", "")
	recorder := httptest.NewRecorder()
	(&Server{}).billingWebhook(recorder, httptest.NewRequest("POST", "/api/v1/billing/payment-webhook", strings.NewReader(`{}`)))
	if recorder.Code != 401 || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("actual invalid-signature wire response drifted: %d %v", recorder.Code, recorder.Header())
	}
	content := op["responses"].(domain.Row)["401"].(domain.Row)["content"].(domain.Row)
	if content["text/plain"] == nil || content["application/json"] != nil {
		t.Fatal("webhook signature errors cannot be presented as structured API errors")
	}
	cancel := paths["/billing/orders/{orderID}/cancel"].(domain.Row)["post"].(domain.Row)
	if cancel["requestBody"] != nil || cancel["parameters"].([]domain.Row)[0]["name"] != "orderID" {
		t.Fatal("cancel requires the original order path identity and no JSON request")
	}
	if paths["/openapi.json"].(domain.Row)["get"].(domain.Row)["security"] == nil {
		t.Fatal("OpenAPI document must be explicitly unauthenticated")
	}
}

func assertSupplementalJSONFields(t *testing.T, name string, schema domain.Row, typ reflect.Type) {
	t.Helper()
	props := schema["properties"].(domain.Row)
	count := 0
	for i := 0; i < typ.NumField(); i++ {
		field := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		if field == "" || field == "-" {
			continue
		}
		count++
		if props[field] == nil {
			t.Fatal("Go wire field undocumented", name, field)
		}
	}
	if len(props) != count || schema["additionalProperties"] != false {
		t.Fatal("schema invented wire fields or silently accepts unknown fields", name)
	}
}
