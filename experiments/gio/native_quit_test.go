package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// The normal AppKit termination guard must be installed before starting the
// database owner. Installing on the first visible frame alone leaves a window
// during startup migration in which Dock Quit can bypass Go cleanup.
func TestNativeQuitGuardPrecedesStartup(t *testing.T) {
	source, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range source.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" {
			continue
		}
		prepared := false
		for _, statement := range fn.Body.List {
			switch s := statement.(type) {
			case *ast.ExprStmt:
				call, ok := s.X.(*ast.CallExpr)
				if !ok {
					continue
				}
				callee, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				receiver, ok := callee.X.(*ast.Ident)
				if ok && receiver.Name == "desktop" && callee.Sel.Name == "PrepareNativeApplication" {
					prepared = true
				}
			case *ast.GoStmt:
				if !prepared {
					t.Fatal("native termination guard is installed after the database owner starts")
				}
				return
			}
		}
	}
	t.Fatal("main does not establish the startup/termination order")
}
