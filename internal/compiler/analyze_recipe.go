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
	"errors"
	"fmt"
	"go/token"
	"go/types"
	"slices"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/bean"
	"golang.org/x/tools/go/packages"
)

const (
	duplicateExposedContractFormat                   = "duplicate exposed contract %s"
	exposeFormat                                     = "expose %q: %w"
	exposedTypeLabel                                 = "exposed type"
	hookMustAcceptContextContextAndReturnErrorFormat = "%s hook must accept context.Context and return error"
	resultDoesNotImplementExposedFormat              = "result %s does not implement exposed %s"
	// Lifecycle hooks have the fixed shape func(context.Context) error. The
	// receiver is separate from Params; no business arguments/results are added.
	lifecycleHookParameterCount = 1
	lifecycleHookResultCount    = 1
)

func completeRecipe(pkg *packages.Package, r *recipe, a annotation, pos token.Pos) error {
	// 1. Freeze annotation policy and definition identity before resolving any
	// references. A default display name may change independently of the stable
	// package/member ID used by graph edges and generated registration.
	policy, err := compileProxyPolicy(pkg, pos, a)
	if err != nil {
		return at(pkg, pos, err)
	}
	r.ProxyPolicy = policy
	r.ListenerType = a.flag(markerListener)
	name := r.Function
	if name == "" {
		name = r.Component
	}
	d := &r.Definition
	d.ID = pkg.PkgPath + definitionMemberSeparator + name
	d.Name = a.one(markerName)
	if d.Name == "" {
		d.Name = name
	}
	d.Aliases = a.strings(markerAlias)
	d.Qualifiers = a.strings(markerQualifier)
	d.Scope = gs.ScopeID(a.one(markerScope))
	if d.Scope == "" {
		d.Scope = gs.Singleton
	}
	d.Primary = a.flag(markerPrimary)
	d.Lazy = a.flag(markerLazy)
	d.Source = source(pkg, pos)
	if a.order != nil {
		d.Order = *a.order
	}
	// 2. Publish only assignable, distinct contracts. Keep the concrete result
	// available for exact-type lookup while explicitly exposed interfaces define
	// additional dependency candidates and the proxy's business method surface.
	r.Exposed = []types.Type{r.Result}
	d.Contracts = []gs.Contract{contract(r.Result)}
	for _, text := range a.strings(markerExpose) {
		exposed, err := resolveTypeReference(pkg, pos, text, exposedTypeLabel, a.source)
		if err != nil {
			return at(pkg, pos, fmt.Errorf(exposeFormat, text, err))
		}
		if !types.AssignableTo(r.Result, exposed) {
			return at(pkg, pos, fmt.Errorf(resultDoesNotImplementExposedFormat, r.Result, text))
		}
		c := contract(exposed)
		if slices.Contains(d.Contracts, c) {
			return at(pkg, pos, fmt.Errorf(duplicateExposedContractFormat, c))
		}
		r.Exposed = append(r.Exposed, exposed)
		d.Contracts = append(d.Contracts, c)
	}
	// 3. Compile activation conditions and prerequisite names as metadata. These
	// declarations must not construct Beans while the generator analyzes them.
	prerequisites, err := compilePrerequisiteNames(a)
	if err != nil {
		return at(pkg, pos, err)
	}
	d.DependsOn = prerequisites
	conditions, err := compileConditions(pkg, pos, r.Result, a)
	if err != nil {
		return at(pkg, pos, err)
	}
	r.Conditions = append(r.Conditions, conditions...)
	// 4. Classify lifecycle hooks independently of exposed business contracts.
	// Validate arity before indexing tuples, then verify the exact Context/error
	// channels. Start is restricted to eager singletons so startup owns activation
	// and can compensate a partially failed Start during rollback.
	for _, hook := range []lifecycleHook{initHook, startHook, stopHook, destroyHook} {
		selection := types.NewMethodSet(r.Result).Lookup(nil, string(hook))
		if selection == nil {
			continue
		}
		sig := selection.Obj().Type().(*types.Signature)
		matchesArity := sig.Params().Len() == lifecycleHookParameterCount &&
			sig.Results().Len() == lifecycleHookResultCount
		if !matchesArity {
			return at(pkg, pos, fmt.Errorf(hookMustAcceptContextContextAndReturnErrorFormat, hook))
		}
		acceptsContext := isContext(sig.Params().At(0).Type())
		returnsError := types.Identical(sig.Results().At(0).Type(), types.Universe.Lookup(errorTypeName).Type())
		if !acceptsContext || !returnsError {
			return at(pkg, pos, fmt.Errorf(hookMustAcceptContextContextAndReturnErrorFormat, hook))
		}
		r.Hooks = append(r.Hooks, hook)
		if hook == startHook && (d.Scope != gs.Singleton || d.Lazy) {
			return at(pkg, pos, errors.New(bean.EagerSingletonStartMessage))
		}
	}
	// 5. Apply shared definition invariants after all derived metadata is present,
	// retaining the source position for contract errors reported by Gosr.
	if err := d.Validate(); err != nil {
		return at(pkg, pos, err)
	}
	return nil
}
