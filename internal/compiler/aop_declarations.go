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
	"go/types"
	"slices"
	"strconv"
	"strings"

	schemas "github.com/longxi-go/gosr/pkg/annotation/aop"
	"github.com/longxi-go/ioc/internal/pointcut"
)

const (
	invalidAdviceSignatureMessage      = "advice signature requires a compatible typed JoinPoint or context.Context and ProceedingJoinPoint returning error"
	invalidObservationSignatureMessage = "observation signature requires func(Observation) ObservationExitFunc"

	// Observe accepts one entry snapshot and returns one optional exit callback.
	observerParameterCount = 1
	observerResultCount    = 1
)

func validateAspectDeclarations(model *packageModel) error {
	// 1. Sort map-owned declarations so invalid Aspects report deterministically.
	aspects := make([]*aspectModel, 0, len(model.AOP.aspects))
	for _, aspect := range model.AOP.aspects {
		aspects = append(aspects, aspect)
	}
	slices.SortFunc(aspects, func(a, b *aspectModel) int {
		return strings.Compare(a.Type.Obj().Name(), b.Type.Obj().Name())
	})
	// 2. Validate signatures before compiling selectors. An unmatched Advice is
	// still a declared contract and cannot escape validation.
	for _, aspect := range aspects {
		for _, advice := range aspect.Advices {
			if advice.Observe {
				if !validObserverDeclaration(advice.Method) {
					return at(model.AOP.pkg, advice.Method.Pos(), errors.New(invalidObservationSignatureMessage))
				}
			} else if !validAdviceDeclaration(advice.Method) {
				return at(model.AOP.pkg, advice.Method.Pos(), errors.New(invalidAdviceSignatureMessage))
			}
			schema := schemas.AroundName
			if advice.Observe {
				schema = schemas.ObserveName
			}
			usage, _ := aopUsage(advice.Annotation, schema)
			if attributePresent(usage, schemas.OrderAttribute) {
				literal := strings.ReplaceAll(attributeText(usage, schemas.OrderAttribute), integerLiteralSeparator, "")
				value, err := strconv.ParseInt(literal, 0, strconv.IntSize)
				if err != nil {
					return err
				}
				advice.Order = new(int(value))
			}
			var err error
			advice.Selector, err = pointcut.Compile(pointcut.Input{
				Declarations: aspect.Pointcuts,
				Expression:   attributeText(usage, schemas.ValueAttribute),
				Resolve:      aspectResolver(model.AOP.pkg, advice.Method.Pos(), advice.Annotation.source, model.Annotations),
			})
			if err != nil {
				return at(model.AOP.pkg, advice.Method.Pos(), err)
			}
		}
		// 3. Compile the declaration catalog even when no Advice references it;
		// unused Pointcuts must still reject cycles and unresolved references.
		names := make([]string, 0, len(aspect.Pointcuts))
		for name := range aspect.Pointcuts {
			names = append(names, name)
		}
		slices.Sort(names)
		if len(names) > 0 {
			_, err := pointcut.Compile(pointcut.Input{
				Declarations: aspect.Pointcuts,
				Expression:   names[0] + goCallOpen + goCallClose,
			})
			if err != nil {
				return at(model.AOP.pkg, aspect.Type.Obj().Pos(), err)
			}
		}
	}
	return nil
}

func validAdviceDeclaration(method *types.Func) bool {
	signature := method.Type().(*types.Signature)
	if signature.TypeParams().Len() != 0 {
		return false
	}
	if commonAdvice(signature) {
		return true
	}
	point, ok := typedAdvicePoint(signature)
	if !ok {
		return false
	}
	next, ok := point.TypeArgs().At(0).Underlying().(*types.Signature)
	if !ok {
		return false
	}
	return compatibleAdvice(method, types.NewFunc(method.Pos(), method.Pkg(), method.Name(), next))
}

func validObserverDeclaration(method *types.Func) bool {
	signature := method.Type().(*types.Signature)
	if signature.TypeParams().Len() > 0 || signature.Variadic() {
		return false
	}
	if signature.Params().Len() != observerParameterCount ||
		signature.Results().Len() != observerResultCount {
		return false
	}
	return isAOPType(signature.Params().At(0).Type(), observationType) &&
		observationExit(signature.Results().At(0).Type())
}
