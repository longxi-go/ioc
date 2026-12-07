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
)

const inaccessibleAOPContractFormat = "AOP target %s requires an owner-local bridge for inaccessible contract %s"

func compileForeignProxies(g *generation, advices []*adviceModel, metadata map[*types.Func]annotation) error {
	// 1. Foreign overrides belong to the application entry package. Libraries
	// cannot emit application-specific wrappers into a dependency's source tree.
	if g.entry == nil || len(advices) == 0 {
		return nil
	}
	for _, owner := range g.foreign {
		for _, original := range owner.Recipes {
			// 2. Infrastructure is never a business proxy target. External
			// concrete targets additionally require an explicit proxy opt-in;
			// merely matching a Pointcut must not alter third-party dispatch.
			if original.Aspect != nil || assemblyProcessor(original.Result) || !original.ProxyPolicy.Enabled {
				continue
			}
			if externalProxyTarget(original, owner) && !original.ProxyPolicy.Declared {
				continue
			}
			// 3. Compile against a private recipe/definition. The published
			// owner's metadata remains authoritative and may be reused by
			// other targets during the same generation pass.
			recipe := *original
			recipe.Definition = original.Definition.Clone()
			recipe.Proxy = nil
			if err := compileProxy(owner, &recipe, advices, len(g.entry.Recipes)+len(g.entry.Overrides), metadata); err != nil {
				return err
			}
			if recipe.Proxy == nil {
				continue
			}
			// Owner-local Advice is already represented by the owner's generated
			// proxy. Emit an entry override only for a cross-module binding;
			// rebuilding an owner-only chain would wrap the same enhancement twice.
			if !foreignOverrideNeeded(owner, &recipe) {
				continue
			}
			// 4. Validate every exposed contract before emitting the override.
			// Published concrete targets stay private to their owner. An application
			// proxy calls only its legally accessible exposed interface method set.
			for _, exposed := range recipe.Exposed {
				spec, err := describeType(exposed)
				if err != nil {
					return err
				}
				if !accessibleFrom(g.entry.Path, spec) {
					return fmt.Errorf(inaccessibleAOPContractFormat, recipe.Definition.ID, canonical(exposed))
				}
			}
			recipe.Proxy.TargetOverride = types.NewInterfaceType(nil, recipe.Exposed).Complete()
			g.entry.Overrides = append(g.entry.Overrides, &recipe)
		}
	}
	return nil
}

func foreignOverrideNeeded(owner *packageModel, recipe *recipe) bool {
	modulePath := moduleIdentity(owner)
	for _, method := range recipe.Proxy.Methods {
		for _, advice := range method.Advices {
			if modulePath != moduleIdentity(advice.Aspect.Package) {
				return true
			}
		}
	}
	return false
}
