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

func (n *Node) Observe(observer aop.Observer, work aop.ProceedFunc) (err error) {
	n.Check()
	onExit := observer.Observe(aop.NewObservation(n.call.signature, n.arguments))
	returned := false
	defer func() {
		primary := recover()
		outcome := aop.AbortedOutcome()
		if primary != nil {
			outcome = aop.PanickedOutcome(primary)
		} else if returned {
			outcome = aop.ReturnedOutcome(err)
		}
		secondary := finishObservation(onExit, outcome)
		if primary != nil || !returned {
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
			panic(secondary)
		}
	}()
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
