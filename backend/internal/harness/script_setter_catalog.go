package harness

import (
	_ "embed"
	"encoding/json"
)

//go:embed script_setter_catalog.json
var scriptSetterCatalogJSON []byte

var setterBundledCatalog = func() SetterCatalog {
	var out SetterCatalog
	if json.Unmarshal(scriptSetterCatalogJSON, &out) != nil {
		panic("invalid bundled script setter catalog")
	}
	return out
}()

// Return a fresh copy so callers cannot mutate the authoritative catalog.
func ScriptSetterCatalog() SetterCatalog {
	var out SetterCatalog
	if json.Unmarshal(scriptSetterCatalogJSON, &out) != nil {
		panic("invalid bundled script setter catalog")
	}
	return out
}
