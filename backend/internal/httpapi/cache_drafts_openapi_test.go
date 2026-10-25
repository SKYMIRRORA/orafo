package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestCacheDraftOpenAPIWireAndPrivateScope(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerCacheDraftsOpenAPI(paths, schemas)
	for name, value := range map[string]any{"CacheBootstrap": data.CacheBootstrap{}, "CacheDraftScope": data.DraftScope{}, "CacheDraftSourceRef": data.DraftSourceRef{}, "CacheUserDraft": data.UserDraft{}, "CacheSaveUserDraft": data.SaveUserDraftInput{}, "CacheUserDraftResult": data.UserDraftResult{}} {
		assertSupplementalJSONFields(t, name, schemas[name].(domain.Row), reflect.TypeOf(value))
	}
	request := schemas["CacheSaveUserDraft"].(domain.Row)["properties"].(domain.Row)
	for _, key := range []string{"workspaceId", "actorId", "revision", "run", "approved", "adopted"} {
		if request[key] != nil {
			t.Fatal("draft input must not supply authority or execution facts", key)
		}
	}
	if request["expectedRevision"].(domain.Row)["pattern"] == nil {
		t.Fatal("CAS must be a lossless decimal string")
	}
	operations := 0
	for _, raw := range paths {
		for _, rawOp := range raw.(domain.Row) {
			operations++
			operation := rawOp.(domain.Row)
			if operation["security"] == nil || operation["responses"].(domain.Row)["403"] == nil || operation["responses"].(domain.Row)["409"] == nil {
				t.Fatal("private scope/conflict contract missing")
			}
		}
	}
	if operations != 4 {
		t.Fatal("draft router operation drift", operations)
	}
}
