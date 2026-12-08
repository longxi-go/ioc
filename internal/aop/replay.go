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
	"time"

	"github.com/longxi-go/gosr/pkg/aop"
)

const invocationEndedMessage = "AOP invocation ended"

var errInvocationEnded = errors.New(invocationEndedMessage)

func (i *Invocation) stopReplay(cause error) {
	// Poison only this active ancestry. Starting another inner Replay must
	// not evade cleanup failure, while independent roots remain usable.
	for current := i; current != nil; current = current.parent {
		if !current.closed.Load() {
			current.stop(cause)
		}
	}
}

func (i *Invocation) replayGate(ctx context.Context) error {
	i.validate(ctx)
	// Inspect ancestors synchronously; their AfterFunc notifications may not
	// have run yet when an outer retry immediately asks for another attempt.
	for current := i; current != nil; current = current.parent {
		if cause := context.Cause(current.replayContext); cause != nil && cause != errInvocationEnded {
			return cause
		}
	}
	if cause := cancellation(ctx); cause != nil {
		return &aop.Error{
			Code:  aop.AdmissionRejected,
			Cause: cause,
		}
	}
	return nil
}

// replayRejectedFunc restores generated result state when admission fails.
type replayRejectedFunc = func(error) error

// Replay creates fresh downstream state through generated work while keeping the
// same target owner and node lifetime. It does not use the ordinary once permit.
func (n *Node) Replay(ctx context.Context, work aop.ProceedFunc, rejected replayRejectedFunc) error {
	// 1. Validate invocation identity before acquiring the sequential replay
	// permit. A nil callback is a protocol error, not a failed business attempt.
	n.call.validate(ctx)
	if work == nil {
		panic(&aop.Error{
			Code: aop.ProtocolMisuse,
		})
	}
	// 2. Keep the node's replay permit until downstream execution or rejection
	// handling has finished. Generated result slots are invocation-local mutable
	// state and must not be read/restored by concurrent attempts.
	n.gate.enterReplay()
	defer n.gate.finishReplay()
	// 3. Retain all required cancellation/deadline constraints even if Around
	// supplies a derived Context. Recheck ancestor termination immediately before
	// entering downstream; a prior cleanup failure cannot be bypassed by replay.
	effective, release := controlledContext(ctx, n.call.input, n.input)
	defer release()
	if err := n.call.replayGate(effective); err != nil {
		// Rejection restores the generated caller's last complete tuple while
		// the sequential permit still excludes another concurrent attempt.
		if rejected != nil {
			return rejected(err)
		}
		return err
	}
	// 4. Generated work creates fresh downstream execution/result state for this
	// attempt. Target ownership and scope identity remain those of this call;
	// replay does not create a new request scope or use the ordinary once permit.
	return work(effective)
}

// ReplayWait controls backoff using all invocation admission constraints. A
// timer firing never bypasses the final gate check before another attempt.
func ReplayWait(ctx context.Context, delay time.Duration) error {
	if ctx == nil {
		panic(&aop.Error{
			Code: aop.ProtocolMisuse,
		})
	}
	i, ok := ctx.Value(ancestryKey{}).(*Invocation)
	if !ok {
		panic(&aop.Error{
			Code: aop.ProtocolMisuse,
		})
	}
	effective, release := controlledContext(ctx, i.input, i.bound)
	defer release()
	if err := i.replayGate(effective); err != nil {
		return err
	}
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-effective.Done():
		case <-i.replayContext.Done():
		}
	}
	// Timer readiness can race cancellation or terminal cleanup notification.
	// Readiness alone must not authorize another attempt.
	return i.replayGate(effective)
}
