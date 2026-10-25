package httpapi

import (
	"strings"

	"orafo/internal/domain"
)

const runtimeDependencyErrorDescription = "RUNTIME_UNAVAILABLE: a dependency is unavailable or the original operation outcome has not been verified. This does not establish that a write was refused or never occurred. Preserve original operation IDs and query original records; do not automatically resubmit or redispatch."

// Run after every Runtime registrar: their independent operation builders may
// replace an earlier response set. Keep all module responses and schemas intact.
func completeRuntimeDependencyErrorResponses(paths domain.Row) {
	clone := func(value any) domain.Row {
		out := domain.Row{}
		for key, value := range openAPIMap(value) {
			out[key] = value
		}
		return out
	}
	for path, value := range paths {
		if !strings.HasPrefix(path, "/runtime/") {
			continue
		}
		if openAPIMap(value) == nil {
			continue
		}
		// Registrars may reuse maps across Runtime and platform paths. Copy
		// only the maps we annotate so outside contracts remain unchanged.
		item := clone(value)
		paths[path] = item
		for _, method := range []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"} {
			op := openAPIMap(item[method])
			if op == nil {
				continue
			}
			op = clone(op)
			item[method] = op
			responses := clone(op["responses"])
			op["responses"] = responses
			response := clone(responses["503"])
			responses["503"] = response
			description, _ := response["description"].(string)
			if !strings.Contains(description, runtimeDependencyErrorDescription) {
				if description != "" {
					description += " "
				}
				response["description"] = description + runtimeDependencyErrorDescription
			}
			if response["$ref"] == nil {
				content := openAPIMap(response["content"])
				if content["application/json"] == nil {
					content = clone(content)
					content["application/json"] = domain.Row{"schema": ref("RuntimeCoreError")}
					response["content"] = content
				}
			}
		}
	}
}
