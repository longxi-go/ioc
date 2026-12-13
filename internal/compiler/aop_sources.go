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
	"context"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/longxi-go/gosr/tools/pkg/packageload"
	"golang.org/x/tools/go/packages"
)

const (
	aopValueTypeName   = "Value"
	aopValueOfFunction = "ValueOf"
)

func loadAOPSourcePackages(ctx context.Context, request packageLoad) ([]*packages.Package, error) {
	cfg := packageConfig(ctx, request)
	return loadAOPSourcePackagesWithConfig(cfg, request.Patterns, isAOPValue, isAOPValueConstructor)
}

// loadAOPSourcePackagesWithConfig adds only dependencies whose source must be
// inspected to trace an AOP Value returned by an application call. Each reload
// includes the complete root set, so the final go/types identities are shared.
func loadAOPSourcePackagesWithConfig(
	cfg *packages.Config,
	roots []string,
	isValue func(types.Type) bool,
	isConstructor func(*types.Func) bool,
) ([]*packages.Package, error) {
	patterns := slices.Clone(roots)
	for {
		cfg.Mode = packageload.RootSyntaxMode
		loaded, err := packageload.Load(cfg, patterns...)
		if err != nil {
			return nil, err
		}
		if err := packageload.Errors(phaseTypeChecking, loaded); err != nil {
			return nil, err
		}
		sourcePackages := packagesWithSyntax(loaded)
		selected := make(map[string]bool, len(sourcePackages))
		for _, pkg := range sourcePackages {
			selected[pkg.PkgPath] = true
		}
		var candidates []string
		for _, pkg := range sourcePackages {
			selectAOPValueHelpers(pkg, isValue, isConstructor, func(path string) {
				if !selected[path] {
					selected[path] = true
					candidates = append(candidates, path)
				}
			})
		}
		if len(candidates) == 0 {
			return loaded, nil
		}
		slices.Sort(candidates)
		patterns = append(patterns, candidates...)
	}
}

func selectAOPValueHelpers(pkg *packages.Package, isValue func(types.Type) bool, isConstructor func(*types.Func) bool, add func(string)) {
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(node ast.Node) bool {
			switch expression := node.(type) {
			case *ast.CallExpr:
				if !isValue(pkg.TypesInfo.TypeOf(expression)) {
					return true
				}
				function := calledFunction(pkg.TypesInfo, expression.Fun)
				if function != nil && function.Pkg() != nil && !isConstructor(function) {
					add(function.Pkg().Path())
					return true
				}
				// A package may export a function variable rather than a declared
				// function. Its initializer can still contain ValueOf[T], so select
				// that package's source before deriving the static origin set.
				selector, ok := expression.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				variable, ok := pkg.TypesInfo.Uses[selector.Sel].(*types.Var)
				if ok && variable.Pkg() != nil && valueFunction(variable.Type(), isValue) {
					add(variable.Pkg().Path())
				}
			case *ast.SelectorExpr:
				// Exported Value variables cross a module boundary without a call
				// expression. Their selected object's package owns the initializer
				// that can reveal the ValueOf source type.
				typeAndValue, found := pkg.TypesInfo.Types[expression]
				if !found || !typeAndValue.IsValue() || !isValue(typeAndValue.Type) {
					return true
				}
				object := pkg.TypesInfo.Uses[expression.Sel]
				if object != nil && object.Pkg() != nil {
					add(object.Pkg().Path())
				}
			}
			return true
		})
	}
}

func valueFunction(value types.Type, isValue func(types.Type) bool) bool {
	signature, ok := types.Unalias(value).Underlying().(*types.Signature)
	if !ok || signature.Results().Len() != 1 {
		return false
	}
	return isValue(signature.Results().At(0).Type())
}

func isAOPValue(value types.Type) bool {
	named, ok := types.Unalias(value).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == joinPointPackage && named.Obj().Name() == aopValueTypeName
}

func isAOPValueConstructor(function *types.Func) bool {
	return function != nil && function.Pkg() != nil &&
		function.Pkg().Path() == joinPointPackage && function.Name() == aopValueOfFunction
}

func aopValueOrigins(roots []*packages.Package) ([]types.Type, error) {
	return aopValueOriginsWith(roots, isAOPValueConstructor)
}

func aopValueOriginsWith(roots []*packages.Package, isConstructor func(*types.Func) bool) ([]types.Type, error) {
	sourcePackages := packagesWithSyntax(roots)
	instantiations := map[*types.Func][]map[*types.TypeParam]types.Type{}
	for _, pkg := range sourcePackages {
		for identifier, instance := range pkg.TypesInfo.Instances {
			function, _ := pkg.TypesInfo.Uses[identifier].(*types.Func)
			if function == nil || instance.TypeArgs.Len() == 0 {
				continue
			}
			signature, _ := function.Type().(*types.Signature)
			if signature == nil || signature.TypeParams().Len() != instance.TypeArgs.Len() {
				continue
			}
			bindings := make(map[*types.TypeParam]types.Type, instance.TypeArgs.Len())
			for index := 0; index < instance.TypeArgs.Len(); index++ {
				bindings[signature.TypeParams().At(index)] = instance.TypeArgs.At(index)
			}
			instantiations[function] = append(instantiations[function], bindings)
		}
	}

	var origins []types.Type
	for _, pkg := range sourcePackages {
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				function := calledFunction(pkg.TypesInfo, call.Fun)
				if function == nil || !isConstructor(function) {
					return true
				}
				identifier := genericFunctionIdentifier(call.Fun)
				instance, instantiated := pkg.TypesInfo.Instances[identifier]
				if !instantiated || instance.TypeArgs.Len() != 1 {
					return true
				}
				source := instance.TypeArgs.At(0)
				if !containsTypeParameter(source) {
					origins = appendUniqueType(origins, source)
					return true
				}

				owner := enclosingFunction(pkg, call.Pos())
				for _, bindings := range instantiations[owner] {
					resolved, changed := substituteTypeParameters(source, bindings)
					if changed && !containsTypeParameter(resolved) {
						origins = appendUniqueType(origins, resolved)
					}
				}
				return true
			})
		}
	}
	slices.SortFunc(origins, func(left, right types.Type) int {
		return strings.Compare(types.TypeString(left, sourceTypeQualifier), types.TypeString(right, sourceTypeQualifier))
	})
	return origins, nil
}

func sourceTypeQualifier(pkg *types.Package) string {
	if pkg == nil {
		return ""
	}
	return pkg.Path()
}

func genericFunctionIdentifier(expression ast.Expr) *ast.Ident {
	switch typed := expression.(type) {
	case *ast.IndexExpr:
		return genericFunctionIdentifier(typed.X)
	case *ast.IndexListExpr:
		return genericFunctionIdentifier(typed.X)
	case *ast.Ident:
		return typed
	case *ast.SelectorExpr:
		return typed.Sel
	default:
		return nil
	}
}

func enclosingFunction(pkg *packages.Package, position token.Pos) *types.Func {
	var selected *types.Func
	var width token.Pos
	for _, file := range pkg.Syntax {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Body == nil || position < function.Body.Pos() || position > function.Body.End() {
				continue
			}
			object, _ := pkg.TypesInfo.Defs[function.Name].(*types.Func)
			span := function.Body.End() - function.Body.Pos()
			if object != nil && (selected == nil || span < width) {
				selected = object
				width = span
			}
		}
	}
	return selected
}

func appendUniqueType(values []types.Type, candidate types.Type) []types.Type {
	for _, value := range values {
		if types.Identical(value, candidate) {
			return values
		}
	}
	return append(values, candidate)
}

func containsTypeParameter(value types.Type) bool {
	if _, ok := types.Unalias(value).(*types.TypeParam); ok {
		return true
	}
	switch typed := value.(type) {
	case *types.Pointer:
		return containsTypeParameter(typed.Elem())
	case *types.Slice:
		return containsTypeParameter(typed.Elem())
	case *types.Array:
		return containsTypeParameter(typed.Elem())
	case *types.Map:
		return containsTypeParameter(typed.Key()) || containsTypeParameter(typed.Elem())
	case *types.Chan:
		return containsTypeParameter(typed.Elem())
	case *types.Named:
		for index := 0; index < typed.TypeArgs().Len(); index++ {
			if containsTypeParameter(typed.TypeArgs().At(index)) {
				return true
			}
		}
	}
	return false
}

func substituteTypeParameters(value types.Type, bindings map[*types.TypeParam]types.Type) (types.Type, bool) {
	if parameter, ok := types.Unalias(value).(*types.TypeParam); ok {
		resolved, found := bindings[parameter]
		return resolved, found
	}
	switch typed := value.(type) {
	case *types.Pointer:
		return substituteComposite(typed.Elem(), bindings, func(element types.Type) types.Type {
			return types.NewPointer(element)
		})
	case *types.Slice:
		return substituteComposite(typed.Elem(), bindings, func(element types.Type) types.Type {
			return types.NewSlice(element)
		})
	case *types.Array:
		element, changed := substituteTypeParameters(typed.Elem(), bindings)
		if changed {
			return types.NewArray(element, typed.Len()), true
		}
	case *types.Map:
		key, keyChanged := substituteTypeParameters(typed.Key(), bindings)
		element, elementChanged := substituteTypeParameters(typed.Elem(), bindings)
		if keyChanged || elementChanged {
			return types.NewMap(key, element), true
		}
	case *types.Chan:
		return substituteComposite(typed.Elem(), bindings, func(element types.Type) types.Type {
			return types.NewChan(typed.Dir(), element)
		})
	case *types.Named:
		arguments := make([]types.Type, typed.TypeArgs().Len())
		changed := false
		for index := range arguments {
			argument, substituted := substituteTypeParameters(typed.TypeArgs().At(index), bindings)
			arguments[index] = argument
			changed = changed || substituted
		}
		if changed {
			instantiated, err := types.Instantiate(nil, typed.Origin(), arguments, true)
			return instantiated, err == nil
		}
	}
	return value, false
}

func substituteComposite(
	element types.Type,
	bindings map[*types.TypeParam]types.Type,
	construct func(types.Type) types.Type,
) (types.Type, bool) {
	resolved, changed := substituteTypeParameters(element, bindings)
	if changed {
		return construct(resolved), true
	}
	return element, false
}

func calledFunction(info *types.Info, expression ast.Expr) *types.Func {
	switch typed := expression.(type) {
	case *ast.Ident:
		function, _ := info.Uses[typed].(*types.Func)
		return function
	case *ast.SelectorExpr:
		function, _ := info.Uses[typed.Sel].(*types.Func)
		return function
	case *ast.IndexExpr:
		return calledFunction(info, typed.X)
	case *ast.IndexListExpr:
		return calledFunction(info, typed.X)
	default:
		return nil
	}
}

func packagesWithSyntax(roots []*packages.Package) []*packages.Package {
	seen := make(map[string]bool)
	var result []*packages.Package
	var visit func(*packages.Package)
	visit = func(pkg *packages.Package) {
		if pkg == nil || seen[pkg.ID] {
			return
		}
		seen[pkg.ID] = true
		if len(pkg.Syntax) > 0 {
			result = append(result, pkg)
		}
		for _, imported := range pkg.Imports {
			visit(imported)
		}
	}
	for _, root := range roots {
		visit(root)
	}
	return result
}
