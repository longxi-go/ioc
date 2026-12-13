// Copyright © 2026-present the longxi-go/ioc authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package compiler

import (
	"go/ast"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/longxi-go/gosr/tools/pkg/packageload"
	"golang.org/x/tools/go/packages"
)

const (
	aopValueOriginFixturePath = "aop/value-origin"
	aopValueOriginAppPath     = "example.org/value-origin"
	aopValueOriginBridgePath  = "example.org/value-adapter/bridge"
	aopValueOriginSupportPath = "example.org/value-adapter/support"
	aopValueOriginGlobalPath  = "example.org/value-adapter/global"
	aopValueOriginValuePath   = "example.org/value-adapter/value"
)

func TestAOPValueSourceTypesSurviveDependencyHelpers(t *testing.T) {
	appDir := writeAOPValueOriginFixture(t)

	// 1. Match the compiler's root mode. Imported declarations are available for
	// type-checking, but dependency bodies are unavailable for tracing how a helper
	// constructs and returns an AOP Value.
	rootPackages := loadAOPValueOriginPackages(t, appDir, packageload.RootSyntaxMode)
	root := packageByPath(t, rootPackages, aopValueOriginAppPath)
	bridge := root.Imports[aopValueOriginBridgePath]
	if bridge == nil {
		t.Fatal("application did not import the helper dependency")
	}
	if bridge.Types == nil || bridge.Types.Scope().Lookup("Capture") == nil {
		t.Fatal("root-only loading did not expose imported helper declarations")
	}
	valuePackage := bridge.Imports[aopValueOriginValuePath]
	if valuePackage == nil || valuePackage.Types == nil {
		t.Fatal("root-only loading did not expose the helper's returned Value type")
	}
	valueObject := valuePackage.Types.Scope().Lookup("Value")
	if valueObject == nil {
		t.Fatal("helper dependency does not declare Value")
	}
	valueType := valueObject.Type()
	if !hasCallReturning(root, aopValueOriginBridgePath, "Capture", valueType) {
		t.Fatal("root syntax and imported signatures did not identify the Value helper call")
	}
	if len(bridge.Syntax) != 0 || bridge.TypesInfo != nil {
		t.Fatal("root-only loading unexpectedly exposed dependency source bodies")
	}

	// 2. Reload only the helper dependency as a root package. Its implementation
	// becomes inspectable without loading source for every transitive dependency.
	selectedPackages, err := loadAOPSourcePackagesWithConfig(
		&packages.Config{
			Dir:  appDir,
			Env:  aopValueOriginGoEnvironment(),
			Mode: packageload.RootSyntaxMode,
		},
		[]string{"."},
		func(value types.Type) bool {
			named, ok := types.Unalias(value).(*types.Named)
			return ok && named.Obj().Pkg() != nil &&
				named.Obj().Pkg().Path() == aopValueOriginValuePath && named.Obj().Name() == "Value"
		},
		func(function *types.Func) bool {
			return function.Pkg() != nil && function.Pkg().Path() == aopValueOriginValuePath && function.Name() == "ValueOf"
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	root = packageByPath(t, selectedPackages, aopValueOriginAppPath)
	bridge = packageByPath(t, selectedPackages, aopValueOriginBridgePath)
	support := packageByPath(t, selectedPackages, aopValueOriginSupportPath)
	global := packageByPath(t, selectedPackages, aopValueOriginGlobalPath)
	valuePackage = bridge.Imports[aopValueOriginValuePath]
	if len(bridge.Syntax) == 0 || bridge.TypesInfo == nil {
		t.Fatal("targeted helper loading did not expose its source type information")
	}
	if len(support.Syntax) == 0 || len(global.Syntax) == 0 {
		t.Fatal("nested helper and exported Value variable source were not selected")
	}
	if len(bridge.Syntax) == 0 {
		t.Fatal("exported Value-producing function variable source was not selected")
	}
	if valuePackage == nil || valuePackage.Types == nil || len(valuePackage.Syntax) != 0 || valuePackage.TypesInfo != nil {
		t.Fatalf("targeted helper loading unexpectedly loaded source for its dependency: syntax=%d typesInfo=%t",
			len(valuePackage.Syntax), valuePackage.TypesInfo != nil)
	}
	origins, err := aopValueOriginsWith(selectedPackages, func(function *types.Func) bool {
		return function.Pkg() != nil && function.Pkg().Path() == aopValueOriginValuePath && function.Name() == "ValueOf"
	})
	if err != nil {
		t.Fatal(err)
	}

	ioPackage := root.Imports["io"]
	readCloser := ioPackage.Types.Scope().Lookup("ReadCloser").Type()
	reader := ioPackage.Types.Scope().Lookup("Reader").Type()
	closer := ioPackage.Types.Scope().Lookup("Closer").Type()
	if !containsOrigin(origins, readCloser) || !containsOrigin(origins, reader) {
		t.Fatalf("ValueOf origins lost concrete or generic helper types: %v", origins)
	}
	captureSignature := bridge.Types.Scope().Lookup("Capture").Type().(*types.Signature)
	if !types.Identical(captureSignature.Params().At(0).Type(), readCloser) {
		t.Fatal("imported helper signature did not preserve its io.ReadCloser parameter")
	}
	if !types.AssignableTo(readCloser, reader) {
		t.Fatal("Go type checker rejected io.ReadCloser to io.Reader assignment")
	}
	if types.AssignableTo(reader, closer) {
		t.Fatal("Go type checker accepted io.Reader to io.Closer assignment")
	}

	// 3. A concrete helper records the source type directly on ValueOf[T].
	if !hasGenericCallWithType(support, "ValueOf", readCloser) {
		t.Fatal("dependency helper's ValueOf source type was not identified")
	}

	// 4. In a generic helper, ValueOf[T] records a type parameter. Resolve it
	// through the actual generic helper instantiation visible in the application.
	bridgeScopeObject := bridge.Types.Scope().Lookup("CaptureGeneric")
	if bridgeScopeObject == nil {
		t.Fatal("generic dependency helper is missing")
	}
	bridgeSignature := bridgeScopeObject.Type().(*types.Signature)
	if bridgeSignature.TypeParams().Len() != 1 {
		t.Fatalf("generic helper type parameters: %d", bridgeSignature.TypeParams().Len())
	}
	if !hasGenericCallWithType(bridge, "ValueOf", bridgeSignature.TypeParams().At(0)) {
		t.Fatal("generic helper's ValueOf origin does not retain its source type parameter")
	}
	applicationInstance, found := genericInstance(root, "CaptureGeneric")
	if !found || applicationInstance.TypeArgs.Len() != 1 || !types.Identical(applicationInstance.TypeArgs.At(0), readCloser) {
		t.Fatal("application generic call did not expose the concrete io.ReadCloser type argument")
	}
	instantiated, err := types.Instantiate(nil, bridgeSignature, []types.Type{applicationInstance.TypeArgs.At(0)}, true)
	if err != nil {
		t.Fatalf("instantiate helper signature: %v", err)
	}
	if !types.Identical(instantiated.(*types.Signature).Params().At(0).Type(), readCloser) {
		t.Fatal("generic helper parameter did not resolve to the source interface type")
	}

	// 5. Compile and execute a generated-shape bridge. Exact source extraction
	// followed by a normal Go assignment preserves nil interface semantics and
	// rejects a dynamic concrete type hidden behind a different source interface.
	command := exec.Command("go", "test", ".")
	command.Dir = appDir
	command.Env = aopValueOriginGoEnvironment()
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("generated bridge fixture: %v\n%s", err, output)
	}
}

func TestAOPTargetedSourceLoadingMatchesFullDependencySyntax(t *testing.T) {
	appDir := writeAOPValueOriginFixture(t)
	config := func() *packages.Config {
		return &packages.Config{
			Dir:  appDir,
			Env:  aopValueOriginGoEnvironment(),
			Mode: packageload.RootSyntaxMode,
		}
	}

	// Targeted loading starts with the application root and adds only source
	// packages that produce an AOP Value used by that root or another selected
	// helper. The final load keeps all selected packages in one type identity graph.
	var targetedBefore, targetedAfter runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&targetedBefore)
	targetedStart := time.Now()
	targeted, err := loadAOPSourcePackagesWithConfig(
		config(), []string{"."}, isAOPValue, isAOPValueConstructor,
	)
	if err != nil {
		t.Fatal(err)
	}
	targetedElapsed := time.Since(targetedStart)
	runtime.ReadMemStats(&targetedAfter)
	targetedSources := packagesWithSyntax(targeted)
	targetedOrigins, err := aopValueOrigins(targeted)
	if err != nil {
		t.Fatal(err)
	}

	// Full dependency syntax is a correctness reference, not the preferred
	// production mode: it asks go/packages for every imported package body.
	fullConfig := config()
	fullConfig.Mode |= packages.NeedDeps
	var fullBefore, fullAfter runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&fullBefore)
	fullStart := time.Now()
	full, err := packageload.Load(fullConfig, ".")
	if err != nil {
		t.Fatal(err)
	}
	if err := packageload.Errors(phaseTypeChecking, full); err != nil {
		t.Fatal(err)
	}
	fullElapsed := time.Since(fullStart)
	runtime.ReadMemStats(&fullAfter)
	fullSources := packagesWithSyntax(full)
	fullOrigins, err := aopValueOrigins(full)
	if err != nil {
		t.Fatal(err)
	}

	if !equalTypeLists(originKeys(targetedOrigins), originKeys(fullOrigins)) {
		t.Fatalf("source origins differ: targeted=%v full=%v", originKeys(targetedOrigins), originKeys(fullOrigins))
	}
	if len(targetedSources) >= len(fullSources) {
		t.Fatalf("targeted loading selected %d source packages; full loading selected %d",
			len(targetedSources), len(fullSources))
	}
	t.Logf("targeted: source_packages=%d elapsed=%s allocated=%d bytes",
		len(targetedSources), targetedElapsed, targetedAfter.TotalAlloc-targetedBefore.TotalAlloc)
	t.Logf("full dependency syntax: source_packages=%d elapsed=%s allocated=%d bytes",
		len(fullSources), fullElapsed, fullAfter.TotalAlloc-fullBefore.TotalAlloc)
}

func originKeys(origins []types.Type) []string {
	keys := make([]string, 0, len(origins))
	for _, origin := range origins {
		keys = append(keys, types.TypeString(origin, func(pkg *types.Package) string {
			if pkg == nil {
				return ""
			}
			return pkg.Path()
		}))
	}
	slices.Sort(keys)
	return keys
}

func equalTypeLists(left, right []string) bool {
	return strings.Join(left, "\x00") == strings.Join(right, "\x00")
}

func containsOrigin(origins []types.Type, expected types.Type) bool {
	for _, origin := range origins {
		if types.Identical(origin, expected) {
			return true
		}
	}
	return false
}

func writeAOPValueOriginFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := []string{
		"app/go.mod",
		"app/main.go.tmpl",
		"app/generated.go.tmpl",
		"app/main_test.go.tmpl",
		"adapter/go.mod",
		"adapter/global/global.go.tmpl",
		"adapter/value/value.go.tmpl",
		"adapter/bridge/bridge.go.tmpl",
		"adapter/support/support.go.tmpl",
	}
	for _, name := range files {
		data := fixtureSource(t, filepath.Join(aopValueOriginFixturePath, name))
		target := filepath.Join(root, filepath.FromSlash(name))
		if filepath.Ext(target) == ".tmpl" {
			target = target[:len(target)-len(filepath.Ext(target))]
		}
		write(t, target, data)
	}
	return filepath.Join(root, "app")
}

func loadAOPValueOriginPackages(t *testing.T, dir string, mode packages.LoadMode, patterns ...string) []*packages.Package {
	t.Helper()
	if len(patterns) == 0 {
		patterns = []string{"."}
	}
	loaded, err := packages.Load(&packages.Config{
		Dir:  dir,
		Env:  aopValueOriginGoEnvironment(),
		Mode: mode,
	}, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) == 0 {
		t.Fatal("package loading returned no roots")
	}
	for _, pkg := range loaded {
		for _, pkgError := range pkg.Errors {
			t.Errorf("package %s: %v", pkg.PkgPath, pkgError)
		}
	}
	return loaded
}

func packageByPath(t *testing.T, roots []*packages.Package, path string) *packages.Package {
	t.Helper()
	seen := map[string]bool{}
	var visit func(*packages.Package) *packages.Package
	visit = func(pkg *packages.Package) *packages.Package {
		if pkg == nil || seen[pkg.PkgPath] {
			return nil
		}
		seen[pkg.PkgPath] = true
		if pkg.PkgPath == path {
			return pkg
		}
		for _, imported := range pkg.Imports {
			if found := visit(imported); found != nil {
				return found
			}
		}
		return nil
	}
	for _, root := range roots {
		if found := visit(root); found != nil {
			return found
		}
	}
	t.Fatalf("package %s was not loaded", path)
	return nil
}

func hasGenericCallWithType(pkg *packages.Package, functionName string, expected types.Type) bool {
	for identifier, instance := range pkg.TypesInfo.Instances {
		function, ok := pkg.TypesInfo.Uses[identifier].(*types.Func)
		if !ok || function.Name() != functionName || instance.TypeArgs.Len() != 1 {
			continue
		}
		if types.Identical(instance.TypeArgs.At(0), expected) {
			return true
		}
	}
	return false
}

func hasCallReturning(pkg *packages.Package, packagePath, functionName string, expected types.Type) bool {
	for _, file := range pkg.Syntax {
		found := false
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			function, ok := pkg.TypesInfo.Uses[selector.Sel].(*types.Func)
			if !ok || function.Pkg().Path() != packagePath || function.Name() != functionName {
				return true
			}
			found = types.Identical(pkg.TypesInfo.TypeOf(call), expected)
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

func genericInstance(pkg *packages.Package, functionName string) (types.Instance, bool) {
	for identifier, instance := range pkg.TypesInfo.Instances {
		function, ok := pkg.TypesInfo.Uses[identifier].(*types.Func)
		if ok && function.Name() == functionName && instance.TypeArgs.Len() == 1 {
			return instance, true
		}
	}
	return types.Instance{}, false
}

func aopValueOriginGoEnvironment() []string {
	environment := replaceEnvironment(os.Environ(), "GOWORK", "off")
	environment = replaceEnvironment(environment, "GOPROXY", "off")
	return replaceEnvironment(environment, "GOSUMDB", "off")
}
