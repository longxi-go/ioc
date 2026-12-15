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

package aop

import contract "github.com/longxi-go/gosr/pkg/aop"

const (
	invalidObserverMessage = "resolved observer Bean does not implement gosr Observer"
	invalidInterceptorCode = contract.AssemblyFailed
)

// AdaptObserver bridges the read-only Observer contract to the common method
// interceptor chain. It is used by statically generated observer bindings.
func AdaptObserver(value any) (contract.FunctionInterceptor, error) {
	observer, ok := value.(contract.Observer)
	if !ok {
		return nil, &contract.Error{
			Code:    invalidInterceptorCode,
			Message: invalidObserverMessage,
		}
	}
	return ObserverInterceptor(observer), nil
}

// ObserverInterceptor adapts read-only observation to the common method chain.
// It calls Proceed once after observer entry and reports a secondary exit panic
// without replacing a downstream panic or goroutine termination.
func ObserverInterceptor(observer contract.Observer) contract.FunctionInterceptor {
	return contract.FunctionInterceptorFunc(func(invocation contract.FunctionInvocation) (result contract.InvocationResult) {
		onExit := observer.Observe(contract.NewObservation(
			invocation.Signature(),
			invocation.Arguments(),
		))
		returned := false
		defer func() {
			primary := recover()
			outcome := contract.AbortedOutcome()
			if primary != nil {
				outcome = contract.PanickedOutcome(primary)
			} else if returned {
				outcome = contract.ReturnedOutcome(result.Err)
			}
			secondary := observationExit(onExit, outcome)
			if primary != nil || !returned {
				if secondary != nil {
					invocation.ReportDiagnostic(contract.Diagnostic{
						Phase:   contract.ObservationExit,
						Failure: secondary,
					})
				}
				if primary != nil {
					panic(primary)
				}
				return
			}
			if secondary != nil {
				panic(secondary)
			}
		}()
		result = invocation.Proceed()
		returned = true
		return result
	})
}

func observationExit(onExit contract.ObservationExitFunc, outcome contract.Outcome) (failure any) {
	defer func() {
		failure = recover()
	}()
	if onExit != nil {
		onExit(outcome)
	}
	return nil
}
