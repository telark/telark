package authz

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/base"
	"github.com/telark/telark/internal/rest/router"
	"github.com/telark/telark/services/exporter/internal/authz"
)

const (
	modulePath   = "github.com/telark/telark"
	moduleRoot   = "../../../../.."
	servicesDir  = "services"
	testsDir     = "tests"
	goSuffix     = ".go"
	testSuffix   = "_test.go"
	clientsPath  = modulePath + "/internal/rest/clients/"
	authzPath    = modulePath + "/services/exporter/internal/authz"
	endpointType = modulePath + "/internal/rest/base.Endpoint"
	routerKey    = modulePath + "/internal/rest/router.Key"
	keyArguments = 2
)

// Telark's packages, type-checked from source. Every other import is an empty package and the errors it leaves are
// dropped: a rest client, its functions and the endpoint constants are Telark's own, so their uses still resolve.
type module struct {
	fset     *token.FileSet
	info     *types.Info
	packages map[string]*types.Package
	files    map[string][]*ast.File
	clients  map[*types.Func]*ast.FuncDecl
}

func newModule() *module {
	return &module{
		fset:     token.NewFileSet(),
		info:     &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}},
		packages: map[string]*types.Package{},
		files:    map[string][]*ast.File{},
		clients:  map[*types.Func]*ast.FuncDecl{},
	}
}

func (m *module) Import(importPath string) (*types.Package, error) {
	if pkg, loaded := m.packages[importPath]; loaded {
		return pkg, nil
	}
	dir, own := strings.CutPrefix(importPath, modulePath+"/")
	if !own {
		pkg := types.NewPackage(importPath, path.Base(importPath))
		pkg.MarkComplete()
		m.packages[importPath] = pkg
		return pkg, nil
	}
	files, err := m.parse(filepath.Join(moduleRoot, filepath.FromSlash(dir)))
	if err != nil {
		return nil, err
	}
	config := types.Config{Importer: m, Error: func(error) { /* the empty packages leave errors that change no Telark use */ }}
	pkg, _ := config.Check(importPath, m.fset, files, m.info)
	m.packages[importPath], m.files[importPath] = pkg, files
	if strings.HasPrefix(importPath, clientsPath) {
		m.declare(files)
	}
	return pkg, nil
}

func (m *module) parse(dir string) ([]*ast.File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, goSuffix) || strings.HasSuffix(name, testSuffix) {
			continue
		}
		file, err := parser.ParseFile(m.fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

func (m *module) declare(files []*ast.File) {
	for _, file := range files {
		for _, declaration := range file.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok {
				if defined, ok := m.info.Defs[function.Name].(*types.Func); ok {
					m.clients[defined] = function
				}
			}
		}
	}
}

// The endpoint constants in the rest client functions a service's code names, and in the client functions those call.
// A wrapper counts even when nothing calls it, and the analyzer, in Python, is out of reach.
func (m *module) endpoints(t *testing.T, service string) map[*types.Const]bool {
	t.Helper()
	files, clients := m.service(t, service)
	found, seen := map[*types.Const]bool{}, map[*types.Func]bool{}
	var walk func(node ast.Node, client bool)
	visit := func(function *types.Func) {
		if body, declared := m.clients[function]; declared && !seen[function] {
			seen[function] = true
			walk(body, true)
		}
	}
	walk = func(node ast.Node, client bool) {
		ast.Inspect(node, func(n ast.Node) bool {
			if ident, ok := n.(*ast.Ident); ok {
				m.use(m.info.Uses[ident], client, clients, found, visit)
			}
			return true
		})
	}
	for _, file := range files {
		walk(file, false)
	}
	return found
}

func (m *module) use(object types.Object, client bool, clients []string, found map[*types.Const]bool, visit func(*types.Func)) {
	switch used := object.(type) {
	case *types.Const:
		if client && used.Type().String() == endpointType {
			found[used] = true
		}
	case *types.Func:
		visit(used.Origin())
		for _, method := range m.implementations(used, clients) {
			visit(method)
		}
	default:
	}
}

// A service's own files, tests left out, and the rest client packages they import.
func (m *module) service(t *testing.T, service string) (files []*ast.File, clients []string) {
	t.Helper()
	root := filepath.Join(moduleRoot, servicesDir, service)
	err := filepath.WalkDir(root, func(dir string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		if entry.Name() == testsDir {
			return filepath.SkipDir
		}
		importPath := path.Join(modulePath, servicesDir, service, filepath.ToSlash(strings.TrimPrefix(dir, root)))
		_, err = m.Import(importPath)
		files = append(files, m.files[importPath]...)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		for _, spec := range file.Imports {
			if imported := strings.Trim(spec.Path.Value, `"`); strings.HasPrefix(imported, clientsPath) {
				clients = append(clients, imported)
			}
		}
	}
	return files, clients
}

// A call through an interface reaches the rest client types that satisfy it, among the packages the service imports.
func (m *module) implementations(method *types.Func, clients []string) (reached []*types.Func) {
	receiver := method.Signature().Recv()
	if receiver == nil {
		return nil
	}
	called, ok := receiver.Type().Underlying().(*types.Interface)
	if !ok {
		return nil
	}
	for _, client := range clients {
		scope := m.packages[client].Scope()
		for _, name := range scope.Names() {
			declared, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || !types.Implements(types.NewPointer(declared.Type()), called) {
				continue
			}
			found, _, _ := types.LookupFieldOrMethod(types.NewPointer(declared.Type()), true, declared.Pkg(), method.Name())
			if function, ok := found.(*types.Func); ok {
				reached = append(reached, function)
			}
		}
	}
	return reached
}

// The route keys the exporter's own requirements build from each endpoint constant, read from their router.Key calls.
func (m *module) routes(t *testing.T) map[*types.Const][]string {
	t.Helper()
	if _, err := m.Import(authzPath); err != nil {
		t.Fatal(err)
	}
	served, routes := authz.Requirements(), map[*types.Const][]string{}
	for _, file := range m.files[authzPath] {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != keyArguments || m.constOf(call.Fun) != nil || m.nameOf(call.Fun) != routerKey {
				return true
			}
			method, endpoint := m.constOf(call.Args[0]), m.constOf(call.Args[1])
			if method == nil || endpoint == nil {
				t.Errorf("%s: a route key built from something other than two constants", m.fset.Position(call.Pos()))
				return true
			}
			key := router.Key(base.Method(constant.StringVal(method.Val())), base.Endpoint(constant.StringVal(endpoint.Val())))
			if _, found := served[key]; found && !slices.Contains(routes[endpoint], key) {
				routes[endpoint] = append(routes[endpoint], key)
			}
			return true
		})
	}
	return routes
}

func (m *module) used(expr ast.Expr) types.Object {
	if selector, ok := expr.(*ast.SelectorExpr); ok {
		return m.info.Uses[selector.Sel]
	}
	return nil
}

func (m *module) constOf(expr ast.Expr) *types.Const {
	if declared, ok := m.used(expr).(*types.Const); ok {
		return declared
	}
	return nil
}

func (m *module) nameOf(expr ast.Expr) string {
	if function, ok := m.used(expr).(*types.Func); ok {
		return function.FullName()
	}
	return ""
}

// A service's token counts only on the routes its map lists, so a route its rest clients can call and its map lacks
// answers 403 in production. An endpoint the exporter serves under several methods needs each of them listed.
func TestEveryRouteAServiceCallsIsInItsMap(t *testing.T) {
	m := newModule()
	routes, callers := m.routes(t), authz.Callers()
	for _, service := range []string{dataconstants.ServiceAuth, dataconstants.ServiceDiscovery, dataconstants.ServiceNotifier} {
		called := false
		for endpoint := range m.endpoints(t, service) {
			for _, key := range routes[endpoint] {
				called = true
				if !slices.Contains(callers[key], service) {
					t.Errorf("%s can call %q (%s.%s), which its routes in capabilities.go lack", service, key, endpoint.Pkg().Name(), endpoint.Name())
				}
			}
		}
		if !called {
			t.Errorf("found no exporter route that %s calls: the source walk reads nothing", service)
		}
	}
}
