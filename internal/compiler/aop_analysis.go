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
	"fmt"
	"go/types"
	"maps"
	"slices"
	"sort"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/internal/pointcut"
)

const (
	aopSourceFailureFormat       = "%v: %w"
	aopSignatureMismatchFormat   = "advice %s is incompatible with selected method %s"
	aopInterfaceFactoryMessage   = "AOP full metadata requires explicit factory implementation association or metadata=interface"
	aopProxyNameFormat           = "iocProxy%d"
	aopProcessorScopeFormat      = "assembly processor %s requires singleton ownership"
	aopScopedAdviceContextFormat = "AOP method %s selected by scoped advice %s requires a leading context.Context for owner admission"
	aopScopedContextFormat       = "AOP method %s on scope %s requires a leading context.Context for owner admission"
	aopAspectMethodSetFormat     = "aspect factory %s returns %s without advice method %s"
	aopErrorResultRequiredFormat = "proxied method %s must declare a trailing standard error result"
)

func compileAOPGeneration(ctx context.Context, g *generation) error {
	// 1. Unify source type identities before matching declarations across packages.
	// Collect owned and foreign method metadata into one lookup, then associate
	// Aspect declarations with their actual Bean factories. No Advice is executed.
	if err := unifyAOPModels(ctx, g); err != nil {
		return err
	}
	var advices []*adviceModel
	metadata := map[*types.Func]annotation{}
	for _, model := range append(slices.Clone(g.models), g.foreign...) {
		maps.Copy(metadata, model.AOP.methods)
	}
	linkAspectFactories(g)
	for _, model := range append(slices.Clone(g.models), g.foreign...) {
		for _, recipe := range model.Recipes {
			if recipe.Aspect == nil {
				continue
			}
			for _, source := range recipe.Aspect.Advices {
				if types.NewMethodSet(recipe.Result).Lookup(source.Method.Pkg(), source.Method.Name()) == nil {
					return fmt.Errorf(aopAspectMethodSetFormat, recipe.Definition.ID, recipe.Result, source.Method.Name())
				}
				advice := *source
				advice.Bean = recipe
				advices = append(advices, &advice)
			}
		}
	}
	// 2. Compile owned business proxies and native HTTP entries. Infrastructure
	// stays outside its own chain; scope checks run before output can be emitted.
	for _, model := range g.models {
		for i, recipe := range model.Recipes {
			recipe.AssemblyProcessor = assemblyProcessor(recipe.Result)
			if recipe.AssemblyProcessor && recipe.Definition.Scope != gs.Singleton {
				return fmt.Errorf(aopProcessorScopeFormat, recipe.Definition.ID)
			}
			infrastructure := recipe.Aspect != nil || recipe.AssemblyProcessor
			externalOptInMissing := externalProxyTarget(recipe, model) && !recipe.ProxyPolicy.Declared
			// Infrastructure cannot advise its own assembly. External targets
			// need explicit consent because generated wrappers change dispatch.
			if infrastructure || !recipe.ProxyPolicy.Enabled || externalOptInMissing {
				continue
			}
			if err := compileProxy(model, recipe, advices, i, metadata); err != nil {
				return err
			}
			if err := compileNativeEntries(model, recipe, advices, metadata); err != nil {
				return err
			}
		}
	}
	// 3. Add application-owned overrides for selected foreign Beans, then publish
	// the final exposed contracts. Downstream graph validation must see proxy
	// contracts rather than stale concrete contracts that could bypass Advice.
	if err := compileForeignProxies(g, advices, metadata); err != nil {
		return err
	}
	return syncAOPPublication(g)
}

func compileProxy(model *packageModel, recipe *recipe, advices []*adviceModel, index int, metadata map[*types.Func]annotation) error {
	// 1. Restrict the callable surface to explicitly exposed, nonempty interfaces.
	// A concrete method existing on the implementation is not itself an opt-in
	// to interception and must not expand the application's published contracts.
	if len(advices) == 0 {
		return nil
	}
	var interfaces []types.Type
	for _, exposed := range recipe.Exposed {
		iface, ok := exposed.Underlying().(*types.Interface)
		if ok && iface.Complete().NumMethods() != 0 {
			interfaces = append(interfaces, exposed)
		}
	}
	if len(interfaces) == 0 {
		return nil
	}
	if !possibleProxy(interfaces, advices) {
		// Avoid demanding implementation associations from opaque factories
		// when no Pointcut can select any of their exposed methods.
		return nil
	}
	// 2. Resolve the permitted implementations only after the conservative
	// Pointcut check succeeds. Opaque factories unrelated to every Pointcut do
	// not need an implementation association merely because AOP is enabled.
	implementations, err := proxyImplementations(recipe)
	if err != nil {
		return fmt.Errorf(aopSourceFailureFormat, recipe.Definition.Source, err)
	}
	proxy := &proxyModel{
		Name: fmt.Sprintf(aopProxyNameFormat, index),
	}
	matched := false
	// 3. Build a method model per implementation, merge declaration metadata and
	// validate every matching Advice signature. Different implementations can have
	// different annotation matches, so they must not share one mutable method set.
	for _, implementation := range implementations {
		methods := exposedProxyMethods(interfaces)
		for _, method := range methods {
			method.Native = nativeControllerMethod(model, recipe, method.Method.Name())
			method.Annotations, err = effectiveMethodAnnotations(implementation, method, metadata)
			if err != nil {
				return err
			}
			if err := selectMethodAdvices(method, advices); err != nil {
				return err
			}
			matched = matched || len(method.Advices) != 0
		}
		proxy.Variants = append(proxy.Variants, proxyVariant{
			Type:    implementation,
			Methods: methods,
		})
	}
	if !matched {
		return nil
	}
	// 4. Validate the union of possible bindings against ownership requirements,
	// then replace the raw publication surface only if some method is advised.
	// Unmatched methods remain in each variant so the proxy still implements the
	// complete exposed interfaces without inventing an Advice chain for them.
	proxy.Methods = mergeProxyMethods(proxy.Variants)
	if err := validateProxyOwner(recipe, proxy.Methods); err != nil {
		return err
	}
	recipe.Proxy = proxy
	// Publishing the raw concrete contract alongside the proxy would offer
	// callers an unguarded route around the selected Advice chain.
	recipe.Exposed = interfaces
	recipe.Definition.Contracts = nil
	for _, iface := range interfaces {
		recipe.Definition.Contracts = append(recipe.Definition.Contracts, contract(iface))
	}
	return nil
}

func possibleProxy(interfaces []types.Type, advices []*adviceModel) bool {
	for _, method := range exposedProxyMethods(interfaces) {
		view := pointcut.Method{
			Name: method.Method.Name(),
		}
		for _, iface := range method.Interfaces {
			view.Interfaces = append(view.Interfaces, canonical(iface))
		}
		for _, advice := range advices {
			if advice.Selector.MayMatch(view) {
				return true
			}
		}
	}
	return false
}

func exposedProxyMethods(interfaces []types.Type) []*proxyMethod {
	// One concrete Go method may satisfy several exposed interfaces. Merge
	// memberships into one logical entry so interface choice cannot bypass AOP.
	methods := map[string]*proxyMethod{}
	for _, exposed := range interfaces {
		iface := exposed.Underlying().(*types.Interface).Complete()
		for method := range iface.Methods() {
			if methods[method.Name()] == nil {
				methods[method.Name()] = &proxyMethod{
					Method: method,
				}
			}
			methods[method.Name()].Interfaces = append(methods[method.Name()].Interfaces, exposed)
		}
	}
	result := make([]*proxyMethod, 0, len(methods))
	for _, method := range methods {
		result = append(result, method)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Method.Name() < result[j].Method.Name()
	})
	return result
}

func selectMethodAdvices(method *proxyMethod, advices []*adviceModel) error {
	view := pointcut.Method{
		Name: method.Method.Name(),
	}
	for _, iface := range method.Interfaces {
		view.Interfaces = append(view.Interfaces, canonical(iface))
	}
	for _, usage := range method.Annotations {
		view.Annotations = append(view.Annotations, usage.Definition.PackagePath+definitionMemberSeparator+usage.Definition.Name)
	}
	for _, advice := range advices {
		if !advice.Selector.Match(view) {
			continue
		}
		if !method.Native && !trailingError(method.Method.Type().(*types.Signature)) {
			return at(advice.Aspect.Package.AOP.pkg, advice.Method.Pos(), fmt.Errorf(aopErrorResultRequiredFormat, method.Method.FullName()))
		}
		if !compatibleBinding(advice, method) {
			// A Pointcut match is a declared binding, not an opportunity to
			// silently skip Advice whose typed signature is incompatible.
			return at(advice.Aspect.Package.AOP.pkg, advice.Method.Pos(), fmt.Errorf(aopSignatureMismatchFormat, advice.Method.FullName(), method.Method.FullName()))
		}
		method.Advices = append(method.Advices, advice)
	}
	return nil
}

func compatibleBinding(advice *adviceModel, method *proxyMethod) bool {
	if advice.Observe {
		return true
	}
	return compatibleAdvice(advice.Method, method.Method)
}

// The runtime switch covers all possible bindings; each implementation still
// assembles only its own statically selected chain and metadata.
func mergeProxyMethods(variants []proxyVariant) []*proxyMethod {
	var methods []*proxyMethod
	byName := map[string]*proxyMethod{}
	for _, variant := range variants {
		for _, source := range variant.Methods {
			method := byName[source.Method.Name()]
			if method == nil {
				copy := *source
				copy.Advices = nil
				method = &copy
				byName[source.Method.Name()] = method
				methods = append(methods, method)
			}
			for _, advice := range source.Advices {
				found := false
				for _, previous := range method.Advices {
					if previous.Bean == advice.Bean && previous.Method == advice.Method {
						found = true
						break
					}
				}
				if !found {
					method.Advices = append(method.Advices, advice)
				}
			}
		}
	}
	return methods
}

func syncAOPPublication(g *generation) error {
	for _, model := range g.models {
		for _, recipe := range append(slices.Clone(model.Recipes), model.Overrides...) {
			for i := range g.recipes {
				if g.recipes[i].Definition.ID != recipe.Definition.ID {
					continue
				}
				g.recipes[i].Definition = recipe.Definition
				g.recipes[i].Types = nil
				for _, exposed := range recipe.Exposed {
					reference, err := describeType(exposed)
					if err != nil {
						return err
					}
					g.recipes[i].Types = append(g.recipes[i].Types, reference)
				}
			}
		}
	}
	return nil
}

// Named-scope calls require the caller's explicit owner identity. A captured
// allocation owner cannot authorize a Context-free call from another request.
func validateProxyOwner(recipe *recipe, methods []*proxyMethod) error {
	for _, method := range methods {
		signature := method.Method.Type().(*types.Signature)
		if method.Native || leadingContext(signature) {
			continue
		}
		if scopeRequiresContext(recipe.Definition.Scope) {
			return fmt.Errorf(aopScopedContextFormat, method.Method.FullName(), recipe.Definition.Scope)
		}
		for _, advice := range method.Advices {
			if scopeRequiresContext(advice.Bean.Definition.Scope) {
				return fmt.Errorf(aopScopedAdviceContextFormat, method.Method.FullName(), advice.Bean.Definition.ID)
			}
		}
	}
	return nil
}

func scopeRequiresContext(scope gs.ScopeID) bool {
	return scope != gs.Singleton && scope != gs.Prototype
}
