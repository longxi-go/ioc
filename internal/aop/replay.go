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
	if err := i.validate(ctx); err != nil {
		return err
	}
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

// ReplayWait controls backoff using all invocation admission constraints. A
// timer firing never bypasses the final gate check before another attempt.
func ReplayWait(ctx context.Context, delay time.Duration) error {
	if ctx == nil {
		return &aop.Error{
			Code: aop.ProtocolMisuse,
		}
	}
	i, ok := ctx.Value(ancestryKey{}).(*Invocation)
	if !ok {
		return &aop.Error{
			Code: aop.ProtocolMisuse,
		}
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
