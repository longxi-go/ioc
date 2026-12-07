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
	"context"
	"errors"
	"sync/atomic"

	"github.com/longxi-go/gosr/pkg/aop"
	runtimeaop "github.com/longxi-go/ioc/pkg/aop"
)

// OrderAspect keeps stable binding order separate from per-invocation state.
// +at:ioc:Component
// +at:aop:Aspect:group=orders
type OrderAspect struct {
	observed atomic.Int32
}

// +at:aop:Pointcut="@annotation(self.Audited)"
func (*OrderAspect) audited() {}

// Normalize supplies an empty id before Retry enters the downstream chain.
// ctx retains this invocation's ownership; point.Next applies the replacement
// without changing the caller's value argument.
// +at:aop:Around:value="audited()",order=-100
func (*OrderAspect) Normalize(ctx context.Context, point aop.TypedJoinPoint[GetFunc], id string) (string, int, error) {
	if id == "" {
		id = defaultOrderID
	}
	return point.Next()(ctx, id)
}

// Retry repeats only explicitly classified storage failures, up to totalAttempts.
// point grants typed Replay; ctx carries the same owner across all attempts.
// Each attempt supplies id explicitly and replaces the retained complete tuple.
// +at:aop:Around:value="audited()",order=0
func (*OrderAspect) Retry(ctx context.Context, point aop.ReplayJoinPoint[GetFunc], id string) (string, int, error) {
	var value string
	var attempts int
	retryable := func(err error) bool {
		return errors.Is(err, errUnavailable)
	}
	execute := func(ctx context.Context) error {
		var err error
		// Replay re-enters the inner Observe and target, not outer Normalize.
		value, attempts, err = point.Replay()(ctx, id)
		return err
	}
	err := runtimeaop.Retry(ctx, runtimeaop.RetryOptions{
		MaxAttempts: totalAttempts,
		Retryable:   retryable,
	}, execute)
	return value, attempts, err
}

// Observe counts returned downstream attempts for the Audited operation label.
// observation provides metadata without continuation rights; the framework calls
// the returned callback after each entered attempt exits. This binding is optional.
// +at:aop:Observe:value="audited()",order=100
func (a *OrderAspect) Observe(observation aop.Observation) aop.ObservationExitFunc {
	label := observation.Signature().Lookup[Audited]().Unwrap().Value
	return func(outcome aop.Outcome) {
		// Returned includes non-nil errors; the first two failed attempts
		// count here just like the third, successful attempt.
		if label == defaultLabel && outcome.State() == aop.Returned {
			a.observed.Add(1)
		}
	}
}
