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
func controlledContext(candidate context.Context, owners ...context.Context) (context.Context, releaseFunc) {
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
	effective, cancel := context.WithCancelCause(base)
	stops := make([]stopFunc, 0, len(owners))
	for _, owner := range owners {
		stop := context.AfterFunc(owner, func() {
			cancel(cancellation(owner))
		})
		stops = append(stops, stop)
		if cause := cancellation(owner); cause != nil {
			cancel(cause)
		}
	}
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
