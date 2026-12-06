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
	"go/types"
	"slices"
	"strings"

	gs "github.com/longxi-go/gosr/pkg/ioc"
)

// A binding has exactly one invocation form. Keeping it as a closed domain
// prevents contradictory Observe/Common/Replay flags in the render model.
type aopBindingKind uint8

const (
	aopTypedBinding aopBindingKind = iota
	aopReplayBinding
	aopCommonBinding
	aopObservationBinding
)

const (
	aopExecutionArgument   = "execution"
	aopPointArgument       = "point"
	aopObservationArgument = "observation"
)

func (e *emitter) aopBinding(function aopMethodView, advice *adviceModel) aopBindingView {
	signature := advice.Method.Type().(*types.Signature)
	kind := aopTypedBinding
	switch {
	case advice.Observe:
		kind = aopObservationBinding
	case commonAdvice(signature):
		kind = aopCommonBinding
	case replayAdvice(signature):
		kind = aopReplayBinding
	}
	prefix := e.use(advice.Aspect.Package.Path, typeAlias(advice.Aspect.Package.Path))
	binding := aopBindingView{
		Kind:        kind,
		ID:          advice.Bean.Definition.ID + definitionMemberSeparator + advice.Method.Name(),
		Bean:        advice.Bean.Definition.ID,
		Group:       advice.Aspect.Group,
		Bridge:      prefix + adviceBridgeName(advice.Method),
		Singleton:   advice.Bean.Definition.Scope == gs.Singleton,
		Arguments:   aopBindingArguments(function, kind),
		ResultNames: function.ResultNames,
	}
	switch kind {
	case aopObservationBinding:
		binding.ResultNames = ""
	case aopCommonBinding:
		binding.ResultNames = function.ErrorResult
	default:
		if function.Native {
			binding.ResultNames = ""
		}
	}
	if advice.Order != nil {
		binding.HasOrder = true
		binding.Order = *advice.Order
	}
	return binding
}

// Build slot sequences before formatting Go. String prefix removal cannot
// express parameter placement reliably when the signature shape changes.
func aopBindingArguments(function aopMethodView, kind aopBindingKind) string {
	switch kind {
	case aopObservationBinding:
		return aopObservationArgument
	case aopCommonBinding:
		return strings.Join([]string{aopExecutionArgument, aopPointArgument}, goArgumentSeparator)
	}
	arguments := slices.Clone(function.ArgumentList)
	pointIndex := 0
	if function.HasContext {
		arguments[0] = aopExecutionArgument
		pointIndex = 1
	}
	arguments = slices.Insert(arguments, pointIndex, aopPointArgument)
	return strings.Join(arguments, goArgumentSeparator)
}

func (v aopBindingView) Observe() bool {
	return v.Kind == aopObservationBinding
}

func (v aopBindingView) Common() bool {
	return v.Kind == aopCommonBinding
}

func (v aopBindingView) Replay() bool {
	return v.Kind == aopReplayBinding
}

func (v aopBindingView) ObservationParameter() string {
	return aopObservationArgument + goTypeSpace + aopContractsAlias + goSelector + observationType
}

func (v aopBindingView) ObservationResult() string {
	return aopContractsAlias + goSelector + observationExitType
}
