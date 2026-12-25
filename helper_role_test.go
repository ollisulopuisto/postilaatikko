package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// The helper is started by launchd, without a window server or a user. The
// role must be decided before the app reads its flags, takes the
// single-instance lock, moves the data folder or starts Wails.
func TestHelperRoleIsDecidedBeforeAnythingElse(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv != nil || function.Name.Name != "main" {
			continue
		}
		if statement, ok := function.Body.List[0].(*ast.ExprStmt); ok {
			if call, ok := statement.X.(*ast.CallExpr); ok {
				if name, ok := call.Fun.(*ast.Ident); ok && name.Name == "runAsHelper" {
					return
				}
			}
		}
		t.Fatal("main() must call runAsHelper() first")
	}
	t.Fatal("main.go has no main()")
}
