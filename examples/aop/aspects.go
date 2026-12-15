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

// +annotation:import:alias=self,path="github.com/longxi-go/ioc/examples/aop"
package main

import (
	"strings"

	"github.com/longxi-go/gosr/pkg/aop"
)

// AuthorizationAspect demonstrates a short-circuiting FunctionInterceptor.
// The denial scenario returns an error without entering the remaining chain.
// +at:ioc:Component
// +at:aop:Aspect:group=orders
type AuthorizationAspect struct{}

// Invoke rejects before normalization, observation or target execution when the
// scenario requests a denial. Other calls continue through the same invocation.
// +at:aop:Around:value="@annotation(self.Audited)",order=-200
func (*AuthorizationAspect) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	if selectedScenario(invocation.Context()) == deniedScenario {
		return aop.InvocationResult{
			Err: errDenied,
		}
	}

	return invocation.Proceed()
}

// NormalizationAspect replaces a business argument while retaining its compiler
// supplied parameter metadata and the current invocation context.
// +at:ioc:Component
// +at:aop:Aspect:group=orders
type NormalizationAspect struct{}

// Invoke trims the order ID and supplies the example's default for blank input.
// The target receives the replacement; the caller's original string is unchanged.
// +at:aop:Around:value="@annotation(self.Audited)",order=-100
func (*NormalizationAspect) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	arguments := invocation.Arguments()
	if len(arguments) != orderIDArgumentCount {
		return aop.InvocationResult{
			Err: &aop.Error{
				Code:   aop.InvalidArgument,
				Method: invocation.Signature().Identity(),
			},
		}
	}

	id, err := aop.ValueAs[string](arguments[0].Value())
	if err != nil {
		return aop.InvocationResult{
			Err: err,
		}
	}
	id = strings.TrimSpace(id)
	if id == "" {
		id = defaultOrderID
	}
	arguments[0] = arguments[0].WithValue(aop.ValueOf(id))

	return invocation.ProceedWith(invocation.Context(), arguments)
}
