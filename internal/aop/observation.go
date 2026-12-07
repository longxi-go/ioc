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

import "github.com/longxi-go/gosr/pkg/aop"

// Observe calls observer at entry, then advances work through the ordinary
// single-use permit. Only a successfully returned non-nil exit callback is owed.
func (n *Node) Observe(observer aop.Observer, work aop.ProceedFunc) (err error) {
	// 1. Enter observation before installing its exit callback. If Observe itself
	// panics, it has not returned a callback for the framework to invoke. A nil
	// callback is valid and requests entry-only observation.
	n.Check()
	onExit := observer.Observe(aop.NewObservation(n.call.signature, n.arguments))
	// A nil recovered value also occurs during Goexit; it is not evidence of
	// a normal return. A returned non-nil error still belongs to Returned.
	returned := false
	defer func() {
		// 2. Snapshot this node's actual exit, not the eventual outer result.
		// Returned includes a non-nil error; panic and Goexit have no returned
		// tuple. The exit callback receives the immutable classification once.
		primary := recover()
		outcome := aop.AbortedOutcome()
		if primary != nil {
			outcome = aop.PanickedOutcome(primary)
		} else if returned {
			outcome = aop.ReturnedOutcome(err)
		}
		secondary := finishObservation(onExit, outcome)
		if primary != nil || !returned {
			// 3a. Preserve the downstream panic or goroutine termination even if
			// telemetry itself fails while observing that exit.
			if secondary != nil {
				n.call.report(aop.Diagnostic{
					Phase:   aop.ObservationExit,
					Failure: secondary,
				})
			}
			if primary != nil {
				panic(primary)
			}
			return
		}
		if secondary != nil {
			// 3b. Without an existing exceptional exit, the observation callback's
			// own panic is primary and propagates unchanged. Telemetry failures
			// are not silently converted into business error returns.
			panic(secondary)
		}
	}()
	// 4. Observation advances downstream through the same once-only continuation
	// as Around. It does not own an additional independent route to the target.
	err = n.Step(n.input, work)
	returned = true
	return err
}

func finishObservation(onExit aop.ObservationExitFunc, outcome aop.Outcome) (failure any) {
	defer func() {
		failure = recover()
	}()
	if onExit != nil {
		onExit(outcome)
	}
	return nil
}
