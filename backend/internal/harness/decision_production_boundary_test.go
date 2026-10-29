package harness

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// These production callers retain their existing Run/Meter paths. A protocol
// SDK or optional fallback helper must not silently add an unbudgeted request.
// This source boundary complements the configured-SDK zero-wire helper test;
// it does not claim to exercise PostgreSQL-backed production execution.
func TestProductionDecisionCallsitesStayOnOriginalRunPath(t *testing.T) {
	blocked := map[string]bool{"SystemOne": true, "Choose": true, "Noul": true, "Score": true, "Decide": true, "DecideChoice": true, "DecideNoul": true, "PreserveToolCallOrder": true, "DecideConfidence": true}
	for _, file := range []string{"canvas_agent_actions.go", "collaboration_runtime.go", "drama_agents_runtime.go", "../council/service.go", "../../cmd/api/council.go"} {
		t.Run(filepath.ToSlash(file), func(t *testing.T) {
			fset := token.NewFileSet()
			root, err := parser.ParseFile(fset, file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(root, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := ""
				switch fn := call.Fun.(type) {
				case *ast.Ident:
					name = fn.Name
				case *ast.SelectorExpr:
					name = fn.Sel.Name
				}
				if blocked[name] {
					t.Errorf("unaccounted decision call %s at %s", name, fset.Position(call.Pos()))
				}
				return true
			})
		})
	}
}
