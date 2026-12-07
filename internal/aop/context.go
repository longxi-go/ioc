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

import (
	"context"
	"errors"
)

type releaseFunc = func()

type stopFunc = func() bool

// controlledContext retains candidate values and all mandatory cancellation inputs.
// candidate may add values or tighten cancellation. owners are previously
// admitted inputs whose deadlines and cancellation cannot be detached by Advice.
// The returned release must run after downstream work to detach notifications.
func controlledContext(candidate context.Context, owners ...context.Context) (context.Context, releaseFunc) {
	// 1. Keep the candidate's values but select the earliest required deadline.
	// Advice may narrow the execution window, never extend an owner's lifetime.
	deadline, timed := candidate.Deadline()
	for _, owner := range owners {
		if limit, ok := owner.Deadline(); ok && (!timed || limit.Before(deadline)) {
			deadline, timed = limit, true
		}
	}
	base := candidate
	var releaseDeadline context.CancelFunc
	if timed {
		base, releaseDeadline = context.WithDeadline(candidate, deadline)
	}
	// 2. Link every admitted owner's cancellation independently. A derived input
	// created with WithoutCancel may retain invocation identity/values, but that
	// must not detach application, scope or original caller cancellation.
	effective, cancel := context.WithCancelCause(base)
	stops := make([]stopFunc, 0, len(owners))
	for _, owner := range owners {
		stop := context.AfterFunc(owner, func() {
			cancel(cancellation(owner))
		})
		stops = append(stops, stop)
		// AfterFunc schedules asynchronously even for an already canceled
		// owner; close that admission window before returning the Context.
		if cause := cancellation(owner); cause != nil {
			cancel(cause)
		}
	}
	// 3. The caller releases notifications only after downstream work has exited.
	// Detaching them earlier could permit a live call to outlast its owner;
	// retaining them afterward would retain Contexts and cancellation callbacks.
	return effective, func() {
		for _, stop := range stops {
			stop()
		}
		cancel(nil)
		if releaseDeadline != nil {
			releaseDeadline()
		}
	}
}

func cancellation(ctx context.Context) error {
	err := ctx.Err()
	cause := context.Cause(ctx)
	if err == nil {
		return nil
	}
	if cause == nil || cause == err {
		return err
	}
	return errors.Join(err, cause)
}
