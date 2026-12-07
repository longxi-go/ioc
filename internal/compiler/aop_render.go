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
	"slices"
	"strings"

	schemas "github.com/longxi-go/gosr/pkg/annotation/aop"
)

const aopMethodExpressionFormat = "(%s).%s"

func (e *emitter) aopBody(model *packageModel) (string, error) {
	// 1. Render both owner-local proxies and entry-owned foreign overrides from
	// the already-validated models. A dependency override is emitted here, never
	// written back to the package that originally declared its Bean.
	view := aopFileView{}
	for _, recipe := range append(slices.Clone(model.Recipes), model.Overrides...) {
		if recipe.Proxy != nil {
			proxy, err := e.aopProxy(model, recipe)
			if err != nil {
				return "", err
			}
			view.Proxies = append(view.Proxies, proxy)
		}
	}
	// 2. Retain Pointcut declarations and generate owner-local Advice bridges.
	// Bridges preserve access to private methods/types without exporting those
	// implementation details as application-facing APIs.
	if model.AOP != nil {
		for method, annotations := range model.AOP.methods {
			if _, marked := aopUsage(annotations, schemas.PointcutName); marked {
				receiver := method.Type().(*types.Signature).Recv().Type()
				view.Pointcuts = append(view.Pointcuts, fmt.Sprintf(aopMethodExpressionFormat, e.typ(receiver), method.Name()))
			}
		}
		for _, aspect := range model.AOP.aspects {
			for _, advice := range aspect.Advices {
				view.Bridges = append(view.Bridges, e.aopBridge(advice))
			}
		}
	}
	// 3. Emit no AOP fragment when nothing requires it. Import only capabilities
	// used by the actual fragment: an Aspect-only library needs bridge contracts
	// but must not acquire an unused runtime import or fabricate a target proxy.
	if len(view.Proxies) == 0 && len(view.Bridges) == 0 && len(view.Pointcuts) == 0 {
		return "", nil
	}
	if len(view.Proxies) > 0 {
		e.use(aopRuntimePackage, aopRuntimeAlias)
	}
	if len(view.Proxies) > 0 || len(view.Bridges) > 0 {
		e.use(joinPointPackage, aopContractsAlias)
	}
	// 4. Normalize map-derived declaration order before template execution.
	// Proxy method/variant ordering was established during static analysis.
	slices.Sort(view.Pointcuts)
	slices.SortFunc(view.Bridges, func(a, b aopBridgeView) int {
		return strings.Compare(a.Name, b.Name)
	})
	return executeTemplate(aopTemplate, view)
}
