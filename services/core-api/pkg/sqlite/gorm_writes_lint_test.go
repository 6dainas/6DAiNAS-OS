package sqlite

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// gormWrites are the gorm methods that write. Their result (a *gorm.DB)
// carries the error, so errcheck-style linters cannot see it is dropped.
var gormWrites = map[string]bool{
	"Create": true, "CreateInBatches": true, "Save": true, "Update": true,
	"Updates": true, "UpdateColumn": true, "UpdateColumns": true,
	"Delete": true, "Exec": true, "FirstOrCreate": true,
}

// dbNames are the names the services give their *gorm.DB values.
var dbNames = map[string]bool{"db": true, "gdb": true, "tx": true, "_db": true, "_gdb": true, "persistDB": true}

// TestNoIgnoredGormWrites is the lint rule for #53, for every service: a gorm write used as a
// bare statement throws its error away. Check .Error instead, or assign
// the result to _ where ignoring it is deliberate.
func TestNoIgnoredGormWrites(t *testing.T) {
	root := filepath.Join("..", "..", "..") // services/
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "codegen") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			stmt, ok := n.(*ast.ExprStmt)
			if !ok {
				return true
			}
			call, ok := stmt.X.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && gormWrites[sel.Sel.Name] && onGormDB(sel.X) {
				t.Errorf("%s: result of gorm %s ignored; check .Error", fset.Position(call.Pos()), sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// onGormDB reports whether a call chain such as s.db.Where(...).Model(...)
// starts from a value named like a *gorm.DB.
func onGormDB(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return dbNames[x.Name]
		case *ast.SelectorExpr:
			if dbNames[x.Sel.Name] {
				return true
			}
			e = x.X
		case *ast.CallExpr:
			e = x.Fun
		case *ast.ParenExpr:
			e = x.X
		default:
			return false
		}
	}
}
