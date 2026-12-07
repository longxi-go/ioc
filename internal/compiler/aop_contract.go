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

// Contract spellings identify Gosr declarations during source analysis. Emission
// reuses these names; runtime dispatch never resolves a declaration by string.
const (
	joinPointPackage    = "github.com/longxi-go/gosr/pkg/aop"
	typedJoinPointType  = "TypedJoinPoint"
	replayJoinPointType = "ReplayJoinPoint"
	commonJoinPointType = "ProceedingJoinPoint"
	observationType     = "Observation"
	observationExitType = "ObservationExitFunc"
	outcomeType         = "Outcome"
	assemblyTypeName    = "Assembly"
)

const (
	// Each typed JoinPoint carries one callable type argument, not a list
	// of business argument types.
	joinPointFunctionTypeArgumentCount = 1

	// An observation exit receives only Outcome and returns no replacement
	// value or error: it observes completion rather than mapping the result.
	observationExitParameterCount = 1
	observationExitResultCount    = 0
)

func isAOPType(t types.Type, name string) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	object := named.Obj()
	if object.Pkg() == nil {
		return false
	}
	return object.Pkg().Path() == joinPointPackage && object.Name() == name
}

func leadingContext(signature *types.Signature) bool {
	return signature.Params().Len() > 0 && isContext(signature.Params().At(0).Type())
}

func trailingError(signature *types.Signature) bool {
	results := signature.Results()
	return results.Len() > 0 && standardError(results.At(results.Len()-1).Type())
}

func standardError(t types.Type) bool {
	return types.Identical(t, types.Universe.Lookup(errorTypeName).Type())
}

func advicePointIndex(signature *types.Signature) int {
	if leadingContext(signature) {
		return 1
	}
	return 0
}

// A typed continuation is one of the two exact Gosr generic interfaces, with
// one callable type argument. Similar method sets do not grant that capability.
func typedAdvicePoint(signature *types.Signature) (*types.Named, bool) {
	index := advicePointIndex(signature)
	if signature.Params().Len() <= index {
		return nil, false
	}
	pointType := signature.Params().At(index).Type()
	supported := isAOPType(pointType, typedJoinPointType) || isAOPType(pointType, replayJoinPointType)
	if !supported {
		return nil, false
	}
	point := types.Unalias(pointType).(*types.Named)
	return point, point.TypeArgs().Len() == joinPointFunctionTypeArgumentCount
}

// ObservationExitFunc is a function alias. Unaliasing must accept another alias
// to the same signature while rejecting a distinct defined function type.
func observationExit(t types.Type) bool {
	signature, ok := types.Unalias(t).(*types.Signature)
	if !ok || signature.Variadic() || signature.TypeParams().Len() != 0 {
		return false
	}
	if signature.Params().Len() != observationExitParameterCount ||
		signature.Results().Len() != observationExitResultCount {
		return false
	}
	return isAOPType(signature.Params().At(0).Type(), outcomeType)
}
