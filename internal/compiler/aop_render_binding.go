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

import gs "github.com/longxi-go/gosr/pkg/ioc"

type aopBindingKind uint8

const (
	aopObservationArgument = "observation"
	aopObserverAdapter     = "AdaptObserver"
	aopExecutionArgument   = "execution"
)

const (
	aopInterceptorBinding aopBindingKind = iota
	aopObservationBinding
)

func (e *emitter) aopBinding(_ aopMethodView, advice *adviceModel) aopBindingView {
	kind := aopInterceptorBinding
	adapter := ""
	if advice.Observe {
		kind = aopObservationBinding
		adapter = aopRuntimeAlias + goSelector + aopObserverAdapter
	}
	return aopBindingView{
		Kind:      kind,
		ID:        advice.Bean.Definition.ID + definitionMemberSeparator + advice.Method.Name(),
		Bean:      advice.Bean.Definition.ID,
		Group:     advice.Aspect.Group,
		Singleton: advice.Bean.Definition.Scope == gs.Singleton,
		Adapter:   adapter,
		HasOrder:  advice.Order != nil,
		Order:     orderValue(advice.Order),
	}
}

func orderValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func (v aopBindingView) Observe() bool {
	return v.Kind == aopObservationBinding
}

func observationTypeName() string {
	return aopContractsAlias + goSelector + observationType
}

func (v aopBindingView) ObservationParameter() string {
	return aopObservationArgument + goTypeSpace + observationTypeName()
}

func (v aopBindingView) ObservationResult() string {
	return aopContractsAlias + goSelector + observationExitType
}
