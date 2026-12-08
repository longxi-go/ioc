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

package main

import "github.com/longxi-go/gosr/pkg/aop"

// Observe optionally records each entered downstream attempt. Observation grants
// no Proceed/Next rights: the framework advances even when this method returns
// nil. The binding sits inside Retry, so a three-attempt retry produces three
// exits rather than one whole-operation exit. Removing this binding does not
// alter authorization, normalization, retries or business results.
// +at:aop:Observe:value="audited()",order=100
func (a *OrderAspect) Observe(observation aop.Observation) aop.ObservationExitFunc {
	metadata := observation.Signature().Lookup[Audited]()
	if !metadata.IsSome() || metadata.Unwrap().Value == "" {
		// No exit work is requested; the framework still invokes downstream.
		return nil
	}
	return func(outcome aop.Outcome) {
		// Returned includes non-nil errors. Failed transient and permanent
		// attempts count as returned observations, just as successful attempts do.
		if outcome.State() == aop.Returned {
			a.counts.observations.Add(1)
		}
	}
}
