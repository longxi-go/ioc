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
	"errors"

	"github.com/longxi-go/gosr/pkg/aop"
	runtimeaop "github.com/longxi-go/ioc/pkg/aop"
)

// RetryAspect enables bounded replay only for the named retry scenario.
// Ordinary calls proceed once; this aspect does not apply a default retry policy.
// +at:ioc:Component
// +at:aop:Aspect:group=orders
type RetryAspect struct{}

// Invoke replays only failures classified as transient. Replay starts after this
// interceptor, so authorization and normalization run once while inner observers
// and the target run once per attempt.
// +at:aop:Around:value="@annotation(self.Audited)",order=0
func (*RetryAspect) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	if selectedScenario(invocation.Context()) != retryScenario {
		return invocation.Proceed()
	}
	replay, ok := invocation.(aop.ReplayFunctionInvocation)
	if !ok {
		return aop.InvocationResult{
			Err: &aop.Error{
				Code: aop.InvalidSignature,
			},
		}
	}

	return runtimeaop.RetryInvocation(
		invocation.Context(),
		runtimeaop.RetryOptions{
			MaxAttempts: totalAttempts,
			Retryable:   transientFailure,
		},
		replay,
		invocation.Arguments(),
	)
}

func transientFailure(err error) bool {
	return errors.Is(err, errUnavailable)
}
