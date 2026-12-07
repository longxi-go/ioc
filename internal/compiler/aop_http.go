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
	"fmt"
	"go/types"
	"maps"
	"slices"

	gs "github.com/longxi-go/gosr/pkg/ioc"
)

const nativeEntryPrefix = "IocHTTP"

func nativeControllerMethod(model *packageModel, recipe *recipe, name string) bool {
	for _, controller := range model.HTTP.Controllers {
		if controller.Definition.ID != recipe.Definition.ID {
			continue
		}
		for _, route := range controller.Routes {
			if route.Handler == name {
				return true
			}
		}
	}
	return false
}

func linkAspectFactories(g *generation) {
	aspects := map[*types.Named]*aspectModel{}
	for _, model := range append(slices.Clone(g.models), g.foreign...) {
		maps.Copy(aspects, model.AOP.aspects)
	}
	for _, model := range append(slices.Clone(g.models), g.foreign...) {
		for _, recipe := range model.Recipes {
			recipe.Aspect = aspects[namedReceiver(recipe.Result)]
		}
	}
}

// Native handlers retain their Go signature. The route binder calls a separate
// typed entry with an execution Context and failure channel; it does not nest a
// second business proxy invocation around the same logical method.
func compileNativeEntries(model *packageModel, recipe *recipe, advices []*adviceModel, metadata map[*types.Func]annotation) error {
	for i := range model.HTTP.Controllers {
		controller := &model.HTTP.Controllers[i]
		if controller.Definition.ID != recipe.Definition.ID {
			continue
		}
		var methods []*proxyMethod
		for _, route := range controller.Routes {
			selection := types.NewMethodSet(recipe.Result).Lookup(model.Pkg, route.Handler)
			if selection == nil {
				continue
			}
			if recipe.Proxy != nil {
				if existing := proxyMethodNamed(recipe.Proxy.Methods, route.Handler); existing != nil {
					methods = append(methods, existing)
					continue
				}
			}
			method := &proxyMethod{
				Native: true,
				Method: selection.Obj().(*types.Func),
			}
			method.Annotations = metadata[method.Method.Origin()].usages
			if err := selectMethodAdvices(method, advices); err != nil {
				return err
			}
			methods = append(methods, method)
		}
		// A native Controller needs no wrapper when no Advice matches. When
		// an interface proxy already exists, retain its single logical entry
		// instead of adding another Advice traversal at the HTTP boundary.
		matched := false
		for _, method := range methods {
			matched = matched || len(method.Advices) > 0
		}
		if !matched && recipe.Proxy == nil {
			continue
		}
		if recipe.Proxy == nil {
			recipe.Proxy = &proxyModel{
				Name: fmt.Sprintf(aopProxyNameFormat, len(model.Recipes)+i),
				Variants: []proxyVariant{
					{
						Type: recipe.Result,
					},
				},
			}
			recipe.Exposed = nil
			recipe.Definition.Contracts = nil
		}
		for _, method := range methods {
			// Replace an existing interface method with the same logical native
			// plan instead of applying the chain twice at the route boundary.
			replaceProxyMethod(&recipe.Proxy.Methods, method)
			for j := range recipe.Proxy.Variants {
				replaceProxyMethod(&recipe.Proxy.Variants[j].Methods, method)
			}
			for j := range controller.Routes {
				route := &controller.Routes[j]
				if route.Handler != method.Method.Name() {
					continue
				}
				route.Entry = nativeEntryPrefix + route.Handler
				proxyName := types.NewTypeName(method.Method.Pos(), model.Pkg, recipe.Proxy.Name, nil)
				proxyNamed := types.NewNamed(proxyName, types.NewStruct(nil, nil), nil)
				proxyType := types.NewPointer(proxyNamed)
				route.EntryContract = gs.Contract(canonical(proxyType))
				// Several routes may share this generated boundary contract.
				// Publish it once, keeping exposed types and contracts aligned.
				if !slices.Contains(recipe.Definition.Contracts, route.EntryContract) {
					recipe.Exposed = append(recipe.Exposed, proxyType)
					recipe.Definition.Contracts = append(recipe.Definition.Contracts, route.EntryContract)
				}
			}
		}
		controller.Definition = recipe.Definition
	}
	return nil
}

// Existing variant methods already contain merged interface and implementation
// metadata. Native route binding must not replace their selected Advice.
func replaceProxyMethod(methods *[]*proxyMethod, incoming *proxyMethod) {
	if proxyMethodNamed(*methods, incoming.Method.Name()) == nil {
		*methods = append(*methods, incoming)
	}
}

func proxyMethodNamed(methods []*proxyMethod, name string) *proxyMethod {
	for _, method := range methods {
		if method.Method.Name() == name {
			return method
		}
	}
	return nil
}
