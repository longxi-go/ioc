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

import "go/types"

const (
	// Common Around has exactly Context and ProceedingJoinPoint inputs and
	// one error result; typed Around instead adds one JoinPoint to the target.
	commonAdviceParameterCount = 2
	commonAdviceResultCount    = 1
	commonAdviceJoinPointIndex = 1
	typedAdviceExtraParameters = 1
)

// Typed Around inserts exactly one JoinPoint without changing business slots,
// variadicness or results. Parameter names do not participate in Go identity.
func compatibleAdvice(advice, method *types.Func) bool {
	actual := advice.Type().(*types.Signature)
	expected := method.Type().(*types.Signature)
	if commonAdvice(actual) {
		return managedMethod(expected)
	}
	sameParameters := actual.Params().Len() == expected.Params().Len()+typedAdviceExtraParameters
	sameResults := actual.Results().Len() == expected.Results().Len()
	if !sameParameters || !sameResults || actual.Variadic() != expected.Variadic() {
		return false
	}
	// Placement follows the business signature, never the Advice's own guess.
	pointIndex := advicePointIndex(expected)
	point, ok := typedAdvicePoint(actual)
	if !ok || advicePointIndex(actual) != pointIndex {
		return false
	}
	if point.Obj().Name() == replayJoinPointType && !managedMethod(expected) {
		return false
	}
	next, ok := point.TypeArgs().At(0).Underlying().(*types.Signature)
	if !ok || !types.Identical(next, expected) {
		return false
	}
	for i := 0; i < expected.Params().Len(); i++ {
		actualIndex := i
		if i >= pointIndex {
			actualIndex++
		}
		if !types.Identical(actual.Params().At(actualIndex).Type(), expected.Params().At(i).Type()) {
			return false
		}
	}
	return types.Identical(actual.Results(), expected.Results())
}

func commonAdvice(signature *types.Signature) bool {
	if signature.Variadic() {
		return false
	}
	matchesArity := signature.Params().Len() == commonAdviceParameterCount &&
		signature.Results().Len() == commonAdviceResultCount
	if !matchesArity {
		return false
	}
	return leadingContext(signature) && trailingError(signature) &&
		isAOPType(signature.Params().At(commonAdviceJoinPointIndex).Type(), commonJoinPointType)
}

// Only first Context and final error are framework channels. Extra Context/error
// slots remain business data and cannot satisfy a missing boundary channel.
func managedMethod(signature *types.Signature) bool {
	return leadingContext(signature) && trailingError(signature)
}

func replayAdvice(signature *types.Signature) bool {
	point, ok := typedAdvicePoint(signature)
	return ok && point.Obj().Name() == replayJoinPointType
}
