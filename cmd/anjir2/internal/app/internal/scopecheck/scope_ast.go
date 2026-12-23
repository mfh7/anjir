package scopecheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/scopecheck/internal/langdecl"
)

// goFile is what the AST rule reads from one parsed .go file.
type goFile struct {
	file    *ast.File
	path    string
	dir     string
	pkgName string
	free    map[string]bool
	litKeys map[string]bool
	imports []goImport
	anySel  map[string]bool
	qualSel map[string]map[string]bool
}

// goImport is one import of a parsed file: its path and explicit alias, if any.
type goImport struct {
	path  string
	alias string
}

// goDef is one package-level declaration or method of a scope .go file.
type goDef struct {
	dir        string
	importPath string
	pkgName    string
	method     bool
}

// goCache parses each .go file at most once per Warnings call.
type goCache struct {
	repo  string
	fset  *token.FileSet
	files map[string]*goFile
	bad   map[string]error
}

func newGoCache(repo string) *goCache {
	return &goCache{repo: repo, fset: token.NewFileSet(), files: map[string]*goFile{}, bad: map[string]error{}}
}

// parse reads and parses rel from the repository; a failure stays cached for
// the call so the fallback rule runs at most once per file.
func (c *goCache) parse(rel string) (*goFile, error) {
	if gf, ok := c.files[rel]; ok {
		return gf, nil
	}
	if err, ok := c.bad[rel]; ok {
		return nil, err
	}
	content, err := os.ReadFile(filepath.Join(c.repo, filepath.FromSlash(rel)))
	if err != nil {
		c.bad[rel] = err
		return nil, err
	}
	af, err := parser.ParseFile(c.fset, rel, content, 0)
	if err != nil {
		c.bad[rel] = err
		return nil, err
	}
	gf := &goFile{
		file:    af,
		path:    rel,
		dir:     path.Dir(rel),
		pkgName: af.Name.Name,
		free:    map[string]bool{},
		litKeys: map[string]bool{},
		anySel:  map[string]bool{},
		qualSel: map[string]map[string]bool{},
	}
	for _, imp := range af.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		alias := ""
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		gf.imports = append(gf.imports, goImport{path: p, alias: alias})
	}
	for _, id := range af.Unresolved {
		gf.free[id.Name] = true
	}
	ast.Inspect(af, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.InterfaceType:
			for _, m := range x.Methods.List {
				for _, name := range m.Names {
					gf.anySel[name.Name] = true
				}
			}
		case *ast.SelectorExpr:
			gf.anySel[x.Sel.Name] = true
			if id, ok := x.X.(*ast.Ident); ok {
				if gf.qualSel[id.Name] == nil {
					gf.qualSel[id.Name] = map[string]bool{}
				}
				gf.qualSel[id.Name][x.Sel.Name] = true
			}
		case *ast.CompositeLit:
			switch x.Type.(type) {
			case *ast.MapType, *ast.ArrayType:
				for _, elt := range x.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					if id, ok := kv.Key.(*ast.Ident); ok && id.Obj == nil {
						gf.litKeys[id.Name] = true
					}
				}
			}
		}
		return true
	})
	c.files[rel] = gf
	return gf, nil
}

// goDefsOf lists the names a scope .go file declares at package level or as
// methods, keeping each definition's kind.
func goDefsOf(af *ast.File, def goDef, want map[string]bool) map[string][]goDef {
	out := map[string][]goDef{}
	add := func(name string, method bool) {
		if !want[name] {
			return
		}
		d := def
		d.method = method
		out[name] = append(out[name], d)
	}
	for _, decl := range af.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			add(d.Name.Name, d.Recv != nil)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					add(s.Name.Name, false)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						add(n.Name, false)
					}
				}
			}
		}
	}
	return out
}

// hasImportPath reports whether the file imports p, under any name.
func (g *goFile) hasImportPath(p string) bool {
	for _, imp := range g.imports {
		if imp.path == p {
			return true
		}
	}
	return false
}

// dotImports reports whether the file dot-imports p.
func (g *goFile) dotImports(p string) bool {
	for _, imp := range g.imports {
		if imp.path == p && imp.alias == "." {
			return true
		}
	}
	return false
}

// importName reports whether n is the local name of one of the file's imports.
func (g *goFile) importName(n string, d goDef) bool {
	for _, imp := range g.imports {
		switch imp.alias {
		case ".", "_":
			continue
		case "":
			if path.Base(imp.path) == n || (imp.path == d.importPath && d.pkgName == n) {
				return true
			}
		default:
			if imp.alias == n {
				return true
			}
		}
	}
	return false
}

// uses reports whether the file uses name n through definition d.
func (g *goFile) uses(n string, d goDef) bool {
	if d.method {
		if !g.anySel[n] {
			return false
		}
		if len(n) < langdecl.MinName && g.dir != d.dir && !g.hasImportPath(d.importPath) {
			return false
		}
		return true
	}
	if (g.dir == d.dir || g.dotImports(d.importPath)) && !g.importName(n, d) && (g.free[n] || g.litKeys[n]) {
		return true
	}
	for _, imp := range g.imports {
		if imp.path != d.importPath || imp.alias == "." || imp.alias == "_" {
			continue
		}
		name := imp.alias
		if name == "" {
			name = d.pkgName
		}
		if g.qualSel[name][n] {
			return true
		}
	}
	return false
}

// usesOutside reports whether an outside file counts as using n: parsed .go
// files by the AST rule, other files and unparseable .go files by the word rule.
func usesOutside(cache *goCache, file, n string, textDef bool, defs []goDef) bool {
	if strings.HasSuffix(file, ".go") {
		gf, err := cache.parse(file)
		if err != nil {
			return len(n) >= langdecl.MinName
		}
		for _, d := range defs {
			if gf.uses(n, d) {
				return true
			}
		}
		return textDef && len(n) >= langdecl.MinName
	}
	return len(n) >= langdecl.MinName
}

// moduleImportPath returns dir's import path: the module line of the nearest
// go.mod at or above dir, never above the repository root, plus dir's rest.
func moduleImportPath(repo, dir string) (string, bool) {
	dir = path.Clean(dir)
	if dir == "." {
		dir = ""
	}
	cur := dir
	for {
		mod, ok := readModulePath(filepath.Join(repo, filepath.FromSlash(cur), "go.mod"))
		if ok {
			if dir == cur {
				return mod, true
			}
			rest := dir
			if cur != "" {
				rest = strings.TrimPrefix(dir, cur+"/")
			}
			return mod + "/" + rest, true
		}
		if cur == "" {
			return "", false
		}
		parent := path.Dir(cur)
		if parent == "." {
			cur = ""
		} else {
			cur = parent
		}
	}
}

// readModulePath reads the module line of one go.mod file.
func readModulePath(file string) (string, bool) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "module" {
			return strings.Trim(f[1], "\"`"), true
		}
	}
	return "", false
}
