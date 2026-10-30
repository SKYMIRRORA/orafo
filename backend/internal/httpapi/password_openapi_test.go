package httpapi

import (
	"testing"

	"orafo/internal/domain"
)

func TestPasswordOpenAPIUsesUTF8ByteLimitsAcrossAuthPaths(t *testing.T) {
	api := OpenAPI()
	paths := api["paths"].(domain.Row)
	check := func(t *testing.T, password domain.Row, minimum int) {
		t.Helper()
		if password["type"] != "string" || password["format"] != "password" || password["writeOnly"] != true || password["minLength"] != 1 || password["maxLength"] != 72 || password["x-orafo-min-utf8-bytes"] != minimum || password["x-orafo-max-utf8-bytes"] != 72 {
			t.Fatalf("password contract lost exact byte bounds: %#v", password)
		}
	}
	var invitation domain.Row
	for _, fixture := range []struct {
		path    string
		minimum int
	}{
		{"/auth/setup", 10}, {"/auth/register", 10}, {"/auth/login", 1},
		{"/invitations/accept", 1}, {"/auth/contacts/code", 1}, {"/auth/contacts/{method}/remove", 1},
	} {
		t.Run(fixture.path, func(t *testing.T) {
			op := paths[fixture.path].(domain.Row)["post"].(domain.Row)
			schema := op["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
			check(t, schema["properties"].(domain.Row)["password"].(domain.Row), fixture.minimum)
			if fixture.path == "/invitations/accept" {
				invitation = schema
			}
		})
	}
	branches := invitation["oneOf"].([]domain.Row)
	if len(branches) != 2 {
		t.Fatal("invitation account-mode branches changed")
	}
	check(t, branches[1]["properties"].(domain.Row)["password"].(domain.Row), 10)
	if branches[0]["properties"].(domain.Row)["accountMode"].(domain.Row)["const"] != "existing" || branches[1]["properties"].(domain.Row)["accountMode"].(domain.Row)["const"] != "new" {
		t.Fatal("explicit existing/new account ownership branches changed")
	}
	schemas := api["components"].(domain.Row)["schemas"].(domain.Row)
	method := schemas["ContactLoginMethods"].(domain.Row)["properties"].(domain.Row)["password"].(domain.Row)
	if method["type"] != "boolean" || method["const"] != true {
		t.Fatal("password login availability is a boolean, not a credential")
	}
}
