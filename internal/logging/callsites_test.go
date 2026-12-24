package logging

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Aucun champ écrit dans le code ne doit être hors de la liste : il serait retiré en silence de la ligne. Aucun nom de
// champ français ni libre ne peut revenir sans faire échouer ce test.
func TestEveryFieldInTheCodeIsAllowed(t *testing.T) {
	// Les fonctions qui reçoivent des paires clé, valeur, et le rang de la première clé.
	first := map[string]int{
		"slog.Error": 1, "slog.Warn": 1, "slog.Info": 1, "slog.Debug": 1,
		"logging.Error": 4, "logging.Warn": 4, "logging.Info": 4, "logging.Debug": 4, "logging.Trace": 4,
		"emit": 2,
	}
	seen := 0
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				var args []ast.Expr
				from := -1
				switch x := n.(type) {
				case *ast.CallExpr:
					name := ""
					switch fn := x.Fun.(type) {
					case *ast.Ident:
						name = fn.Name
					case *ast.SelectorExpr:
						if id, ok := fn.X.(*ast.Ident); ok {
							name = id.Name + "." + fn.Sel.Name
						}
						if fn.Sel.Name == "Log" && len(x.Args) > 6 { // op.Log(ctx, at, level, service, event, msg, …)
							name, first["op.Log"] = "op.Log", 6
						}
					}
					if i, ok := first[name]; ok {
						args, from = x.Args, i
					}
				case *ast.CompositeLit: // []any{"clé", valeur, …}
					if at, ok := x.Type.(*ast.ArrayType); ok {
						if id, ok := at.Elt.(*ast.Ident); ok && id.Name == "any" {
							args, from = x.Elts, 0
						}
					}
				}
				if from < 0 {
					return true
				}
				for i := from; i < len(args); i += 2 {
					lit, ok := args[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						break // une suite construite ailleurs : vérifiée là où elle est écrite
					}
					key, _ := strconv.Unquote(lit.Value)
					seen++
					if !Allowed(key) {
						t.Errorf("%s : champ %q absent de la liste (internal/logging/fields.go)", path, key)
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 200 {
		t.Fatalf("%d champs relevés seulement : le relevé ne voit plus les appels", seen)
	}
}
