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

	contract "github.com/longxi-go/gosr/pkg/aop"
	engine "github.com/longxi-go/ioc/internal/aop"
)

const (
	invalidRetryMessage    = "retry requires a positive total attempt limit and an explicit error predicate"
	negativeBackoffMessage = "retry backoff must be nonnegative"
)

// RetryableFunc receives the completed attempt's non-nil error and decides
// whether another attempt is eligible. It does not override framework stop gates.
type RetryableFunc = func(error) bool

// BackoffFunc receives the completed attempt number, starting at one, and its
// retryable error. It returns a nonnegative delay; zero retries without waiting.
type BackoffFunc = func(int, error) time.Duration

// RetryOptions bounds the total attempts, including the first. Nested operations
// retain independent limits. No error is retryable without an explicit predicate.
type RetryOptions struct {
	// MaxAttempts includes the first execution and must be positive.
	MaxAttempts int
	// Retryable must be non-nil; success and an exhausted budget bypass it.
	Retryable RetryableFunc
	// Backoff is optional. Waiting remains subject to invocation stop gates.
	Backoff BackoffFunc
}

// Retry schedules explicit replay attempts within an active managed invocation.
// The typed caller retains its complete last tuple; this helper only controls
// error eligibility, total attempts and cancellable waiting. Normal exhaustion
// returns the original last error. Only an actual interruption adds its cause.
// ctx must belong to the active managed invocation. attempt must be non-nil and
// execute one point.Replay call, retaining its typed results in the caller.
// options fixes the total budget and error policy for this Retry entry.
func Retry(ctx context.Context, options RetryOptions, attempt contract.ProceedFunc) error {
	invalidInvocation := ctx == nil || attempt == nil
	invalidPolicy := options.MaxAttempts < 1 || options.Retryable == nil
	if invalidInvocation || invalidPolicy {
		return &contract.Error{
			Code:    contract.ProtocolMisuse,
			Message: invalidRetryMessage,
		}
	}
	// 1. Keep the last completed business error separate from stop failures.
	// A gate rejection may add its cause, while ordinary exhaustion preserves it.
	var last error
	for number := 1; number <= options.MaxAttempts; number++ {
		// 2. Recheck the entire active ancestry before starting each attempt.
		// Error mapping by outer Advice cannot revive unsafe cleanup state.
		if err := engine.ReplayWait(ctx, 0); err != nil {
			return combineStop(last, err)
		}
		last = attempt(ctx)
		// A completed tuple wins over later cancellation unless another
		// attempt is actually requested and blocked by the next gate.
		if last == nil || number == options.MaxAttempts || !options.Retryable(last) {
			return last
		}
		// 3. Only an eligible next attempt consults Backoff. Its delay remains
		// subject to caller cancellation, owner closure and terminal cleanup.
		delay := time.Duration(0)
		if options.Backoff != nil {
			delay = options.Backoff(number, last)
		}
		if delay < 0 {
			return combineStop(last, &contract.Error{
				Code:    contract.ProtocolMisuse,
				Message: negativeBackoffMessage,
			})
		}
		if err := engine.ReplayWait(ctx, delay); err != nil {
			return combineStop(last, err)
		}
	}
	return last
}

func combineStop(business, stop error) error {
	if business == nil {
		return stop
	}
	return errors.Join(business, stop)
}

// CombineReplayStop preserves a retained business error when a subsequent typed
// attempt is rejected before producing a new tuple. Generated bridges own values.
// business is the last completed error, which may be nil; stop is the actual
// admission/termination failure that prevented another tuple from being produced.
func CombineReplayStop(business, stop error) error {
	return combineStop(business, stop)
}

// ReplayAttempt keeps rejection handling inside the same sequential permit as
// execution. Generated bridges use Rejected to retain the last complete tuple
// when admission fails before another downstream attempt starts.
type ReplayAttempt struct {
	// Work enters fresh downstream nodes with the effective Context.
	Work contract.ProceedFunc
	// Rejected optionally restores prior typed results after admission fails.
	// It runs under the same sequential permit as Work, without entering it.
	Rejected ReplayRejectedFunc
}

// ReplayRejectedFunc maps an actual pre-attempt failure without entering Advice.
type ReplayRejectedFunc = func(error) error

// Replay executes one attempt or its rejection callback under the node permit.
// ctx must preserve the current invocation identity. attempt.Work is required;
// attempt.Rejected handles pre-attempt failure without executing downstream work.
func (n *Node) Replay(ctx context.Context, attempt ReplayAttempt) error {
	return n.core.Replay(ctx, attempt.Work, attempt.Rejected)
}
