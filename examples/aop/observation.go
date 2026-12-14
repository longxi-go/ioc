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
	"github.com/longxi-go/gosr/pkg/aop"
)

// OrderObserver records exits for annotated calls inside the retry boundary.
// Its optional callback cannot advance, veto or replace the business invocation.
// +at:ioc:Component
// +at:aop:Aspect:group=orders
type OrderObserver struct {
	// +at:ioc:Inject
	counts *InvocationCounts
}

// audited names the operation metadata selected by Observe.
// +at:aop:Pointcut="@annotation(self.Audited)"
func (*OrderObserver) audited() {}

// Observe counts returned attempts, including attempts that return an error.
// Panics and goroutine termination are excluded from the returned-attempt count.
// +at:aop:Observe:value="audited()",order=100
func (a *OrderObserver) Observe(observation aop.Observation) aop.ObservationExitFunc {
	metadata := aop.Lookup[Audited](observation.Signature())
	if !metadata.IsSome() || metadata.Unwrap().Value == "" {
		return nil
	}

	return func(outcome aop.Outcome) {
		if outcome.State() == aop.Returned {
			a.counts.observations.Add(1)
		}
	}
}
