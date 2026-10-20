package httpapi

import (
	"orafo/internal/domain"
	"regexp"
	"strings"
)

func openAPIMap(value any) domain.Row {
	switch value := value.(type) {
	case domain.Row:
		return value
	case map[string]any:
		return domain.Row(value)
	default:
		return nil
	}
}

func openAPIParameters(value any) []domain.Row {
	if rows, ok := value.([]domain.Row); ok {
		return rows
	}
	rows := []domain.Row{}
	if values, ok := value.([]any); ok {
		for _, value := range values {
			rows = append(rows, openAPIMap(value))
		}
	}
	return rows
}

// Preserve explicit non-UUID identifiers and endpoint-specific parameter
// schemas. Fill missing declarations without duplicating operation overrides.
func completeOpenAPIPathParameters(paths domain.Row) {
	variable := regexp.MustCompile(`\{([^}]+)\}`)
	for path, value := range paths {
		matches := variable.FindAllStringSubmatch(path, -1)
		if len(matches) == 0 {
			continue
		}
		item := openAPIMap(value)
		parameters := openAPIParameters(item["parameters"])
		has := func(parameters []domain.Row, name string) bool {
			for _, p := range parameters {
				if p["in"] == "path" && p["name"] == name {
					return true
				}
			}
			return false
		}
		for _, match := range matches {
			name := match[1]
			if has(parameters, name) {
				continue
			}
			schema := StringSchema()
			if strings.HasSuffix(name, "ID") || strings.HasSuffix(name, "Id") {
				schema = UUIDSchema()
			}
			if name == "resourceKind" {
				schema = domain.Row{"type": "string", "enum": []string{"timeline", "mask", "document"}}
			}
			parameter := domain.Row{"name": name, "in": "path", "required": true, "schema": schema}
			operations, override := []domain.Row{}, false
			for method, raw := range item {
				if method == "parameters" {
					continue
				}
				op := openAPIMap(raw)
				if op == nil {
					continue
				}
				operations = append(operations, op)
				override = override || has(openAPIParameters(op["parameters"]), name)
			}
			if !override {
				parameters = append(parameters, parameter)
				continue
			}
			for _, op := range operations {
				own := openAPIParameters(op["parameters"])
				if !has(own, name) {
					op["parameters"] = append(own, parameter)
				}
			}
		}
		item["parameters"] = parameters
	}
}
