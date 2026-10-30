package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestEntityRevisionsOpenAPIReadonlyContract(t *testing.T) {
	document := OpenAPI()
	paths := document["paths"].(domain.Row)
	schemas := document["components"].(domain.Row)["schemas"].(domain.Row)
	for _, name := range []string{"EntityRevisionView", "EntityRevisionMeta", "EntityRevisionListV1"} {
		if schemas[name] == nil {
			t.Fatal("missing entity revision contract", name)
		}
	}
	list := paths["/projects/{projectID}/entities/{entityID}/revisions"].(domain.Row)
	if list["post"] != nil || list["put"] != nil || list["patch"] != nil || list["delete"] != nil {
		t.Fatal("entity revision list must stay read-only")
	}
	getList := list["get"].(domain.Row)
	params := getList["parameters"].([]domain.Row)
	if len(params) < 1 || params[0]["name"] != "branchId" || params[0]["required"] != true {
		t.Fatal("branchId must be required for revision list", params)
	}
	one := paths["/projects/{projectID}/entities/{entityID}/revisions/{revision}"].(domain.Row)
	if one["post"] != nil || one["put"] != nil || one["patch"] != nil || one["delete"] != nil {
		t.Fatal("entity revision get must stay read-only")
	}
	getOne := one["get"].(domain.Row)
	params = getOne["parameters"].([]domain.Row)
	if len(params) < 1 || params[0]["name"] != "branchId" || params[0]["required"] != true {
		t.Fatal("branchId must be required for revision get", params)
	}
	encoded, err := json.Marshal(schemas["EntityRevisionView"])
	if err != nil || strings.Contains(string(encoded), "storageKey") || strings.Contains(string(encoded), "storage_key") {
		t.Fatal("private storage identity leaked through entity revision contract", err)
	}
	desc, _ := getOne["description"].(string)
	if !strings.Contains(desc, "no-store") && !strings.Contains(desc, "Does not restore") {
		t.Fatal("revisit description must stay honest about read-only restore boundary", desc)
	}
}
