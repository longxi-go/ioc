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
)

const (
	aopBridgePrefix         = "IocAround"
	aopBridgeDigestLength   = 16
	aopBridgeReceiverSuffix = "Receiver"
	aopBridgePointFormat    = "%s %s.%s[%s]"
	aopBridgeRebindFormat   = "%s.%s[%s](%s, %s(%s.%s()))"
	aopRebindFunction       = "Rebind"
	aopRebindReplayFunction = "RebindReplay"
	aopNextMethod           = "Next"
	aopReplayMethod         = "Replay"
	aopContextArgument      = "ctx"
	aopErrorArgument        = "err"
	goFunctionKeyword       = "func"
)

func adviceBridgeName(method *types.Func) string {
	return aopBridgePrefix + digest([]byte(method.FullName()))[:aopBridgeDigestLength]
}

func (e *emitter) aopBridge(advice *adviceModel) aopBridgeView {
	e.use(joinPointPackage, aopContractsAlias)
	signature := advice.Method.Type().(*types.Signature)
	view := aopBridgeView{
		Name:           adviceBridgeName(advice.Method),
		Receiver:       adviceBridgeName(advice.Method) + aopBridgeReceiverSuffix,
		ReceiverMethod: advice.Method.Name() + strings.TrimPrefix(e.typ(signature), goFunctionKeyword),
		Method:         advice.Method.Name(),
	}
	if advice.Observe {
		view.Parameters = aopObservationArgument + goTypeSpace + aopContractsAlias + goSelector + observationType
		view.Results = aopContractsAlias + goSelector + observationExitType
		view.Arguments = aopObservationArgument
		return view
	}
	if commonAdvice(signature) {
		view.Parameters = strings.Join([]string{
			aopContextArgument + goTypeSpace + contextPackage + goSelector + contextType,
			aopPointArgument + goTypeSpace + aopContractsAlias + goSelector + commonJoinPointType,
		}, goArgumentSeparator)
		view.Results = aopErrorArgument + goTypeSpace + errorTypeName
		view.Arguments = strings.Join([]string{aopContextArgument, aopPointArgument}, goArgumentSeparator)
		return view
	}
	return e.aopTypedBridge(view, advice.Method)
}

func (e *emitter) aopTypedBridge(view aopBridgeView, advice *types.Func) aopBridgeView {
	signature := advice.Type().(*types.Signature)
	e.use(aopRuntimePackage, aopRuntimeAlias)
	pointIndex := advicePointIndex(signature)
	pointType, _ := typedAdvicePoint(signature)
	nextType := pointType.TypeArgs().At(0)
	next := nextType.Underlying().(*types.Signature)
	method := types.NewFunc(advice.Pos(), advice.Pkg(), view.Method, next)
	function := e.aopFunction(method, 0)
	pointKind, rebind, advance := typedJoinPointType, aopRebindFunction, aopNextMethod
	if replayAdvice(signature) {
		pointKind, rebind, advance = replayJoinPointType, aopRebindReplayFunction, aopReplayMethod
	}
	point := fmt.Sprintf(aopBridgePointFormat, aopPointArgument, aopContractsAlias, pointKind, function.Function)
	parameters := slices.Insert(slices.Clone(function.ParameterList), pointIndex, point)
	rebound := fmt.Sprintf(aopBridgeRebindFormat, aopRuntimeAlias, rebind, e.typ(nextType),
		aopPointArgument, e.typ(nextType), aopPointArgument, advance)
	arguments := slices.Insert(slices.Clone(function.ArgumentList), pointIndex, rebound)
	view.Parameters = strings.Join(parameters, goArgumentSeparator)
	view.Results = function.Results
	view.Arguments = strings.Join(arguments, goArgumentSeparator)
	return view
}
