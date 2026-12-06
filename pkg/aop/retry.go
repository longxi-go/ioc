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

// RetryableFunc decides whether a completed non-nil business error permits another attempt.
type RetryableFunc = func(error) bool

// BackoffFunc receives the completed attempt number, starting at one.
type BackoffFunc = func(int, error) time.Duration

// RetryOptions bounds the total attempts, including the first. Nested operations
// retain independent limits. No error is retryable without an explicit predicate.
type RetryOptions struct {
	MaxAttempts int
	Retryable   RetryableFunc
	Backoff     BackoffFunc
}

// Retry schedules explicit replay attempts within an active managed invocation.
// The typed caller retains its complete last tuple; this helper only controls
// error eligibility, total attempts and cancellable waiting. Normal exhaustion
// returns the original last error. Only an actual interruption adds its cause.
func Retry(ctx context.Context, options RetryOptions, attempt contract.ProceedFunc) error {
	invalidInvocation := ctx == nil || attempt == nil
	invalidPolicy := options.MaxAttempts < 1 || options.Retryable == nil
	if invalidInvocation || invalidPolicy {
		return &contract.Error{
			Code:    contract.ProtocolMisuse,
			Message: invalidRetryMessage,
		}
	}
	var last error
	for number := 1; number <= options.MaxAttempts; number++ {
		if err := engine.ReplayWait(ctx, 0); err != nil {
			return combineStop(last, err)
		}
		last = attempt(ctx)
		if last == nil || number == options.MaxAttempts || !options.Retryable(last) {
			return last
		}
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
func CombineReplayStop(business, stop error) error {
	return combineStop(business, stop)
}

// ReplayAttempt keeps rejection handling inside the same sequential permit as
// execution. Generated bridges use Rejected to retain the last complete tuple
// when admission fails before another downstream attempt starts.
type ReplayAttempt struct {
	Work     contract.ProceedFunc
	Rejected ReplayRejectedFunc
}

// ReplayRejectedFunc maps an actual pre-attempt failure without entering Advice.
type ReplayRejectedFunc = func(error) error

// Replay executes one attempt or its rejection callback under the node permit.
func (n *Node) Replay(ctx context.Context, attempt ReplayAttempt) error {
	return n.core.Replay(ctx, attempt.Work, attempt.Rejected)
}
