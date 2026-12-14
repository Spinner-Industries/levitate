package handlers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryServerErrorLogsItsCause keeps a 500 from reaching the logs as nothing
// but its access log line. The response body ("database error") says nothing
// about what failed, so every http.Error(…, 500) in this package must come
// straight after a telemetry.Logf (or log.Printf) of the cause, in the same
// block. The DB tracer covers failed queries; this covers everything else.
func TestEveryServerErrorLogsItsCause(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var list []ast.Stmt
			switch b := n.(type) {
			case *ast.BlockStmt:
				list = b.List
			case *ast.CaseClause:
				list = b.Body
			default:
				return true
			}
			for i, s := range list {
				if !isServerError(s) {
					continue
				}
				if i == 0 || !isLogCall(list[i-1]) {
					t.Errorf("%s: 500 without a log line for its cause just before it; add telemetry.Logf(r.Context(), \"Handler.Method: %%v\", err)",
						fset.Position(s.Pos()))
				}
			}
			return true
		})
	}
}

func isServerError(s ast.Stmt) bool {
	call := stmtCall(s)
	if call == nil || len(call.Args) != 3 {
		return false
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Error" || exprName(sel.X) != "http" {
		return false
	}
	switch code := call.Args[2].(type) {
	case *ast.SelectorExpr:
		return code.Sel.Name == "StatusInternalServerError"
	case *ast.BasicLit:
		return code.Value == "500"
	}
	return false
}

func isLogCall(s ast.Stmt) bool {
	call := stmtCall(s)
	if call == nil {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch exprName(sel.X) {
	case "telemetry":
		return sel.Sel.Name == "Logf"
	case "log":
		return strings.HasPrefix(sel.Sel.Name, "Print")
	}
	return false
}

func stmtCall(s ast.Stmt) *ast.CallExpr {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call, _ := es.X.(*ast.CallExpr)
	return call
}

func exprName(e ast.Expr) string {
	id, _ := e.(*ast.Ident)
	if id == nil {
		return ""
	}
	return id.Name
}
