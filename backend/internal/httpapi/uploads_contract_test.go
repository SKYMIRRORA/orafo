package httpapi

import (
	"testing"

	"orafo/internal/domain"
	"orafo/internal/uploads"
)

func TestUploadKindsContractMatchesActualUploadLimits(t *testing.T) {
	schemas := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	for _, name := range []string{"UploadInput", "UploadSession"} {
		kind := schemas[name].(domain.Row)["properties"].(domain.Row)["kind"].(domain.Row)
		allowed := kind["enum"].([]string)
		actual := uploads.Limits()
		if len(allowed) != len(actual) {
			t.Fatalf("%s contract differs from real upload kinds: %v %v", name, allowed, actual)
		}
		for _, value := range allowed {
			if actual[value] <= 0 {
				t.Fatalf("%s advertises unsupported upload kind %q", name, value)
			}
		}
	}
}
