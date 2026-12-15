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

// RetryAttemptFunc executes one infrastructure-level retry attempt.
type RetryAttemptFunc func(context.Context) error

// BackoffFunc receives the completed attempt number, starting at one, and its
// retryable error. It returns a nonnegative delay; zero retries without waiting.
type BackoffFunc = func(int, error) time.Duration

// RetryOptions bounds total attempts, including the first. Nested calls retain
// independent limits. No error is retryable without an explicit predicate.
type RetryOptions struct {
	// MaxAttempts includes the first execution and must be positive.
	MaxAttempts int
	// Retryable must be non-nil; success and an exhausted budget bypass it.
	Retryable RetryableFunc
	// Backoff is optional. Waiting remains subject to invocation stop gates.
	Backoff BackoffFunc
}

// Retry replays the selected method through the same invocation frame and chain.
// Values from the last completed attempt survive exhaustion or a rejected next
// attempt. A framework interruption is joined with that attempt's error.
func Retry(ctx context.Context, options RetryOptions, attempt RetryAttemptFunc) error {
	if ctx == nil || attempt == nil || options.MaxAttempts < 1 || options.Retryable == nil {
		return &contract.Error{
			Code:    contract.ProtocolMisuse,
			Message: invalidRetryMessage,
		}
	}
	var last error
	for number := 1; number <= options.MaxAttempts; number++ {
		if err := engine.ReplayWait(ctx, 0); err != nil {
			return errors.Join(last, err)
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
			return errors.Join(last, &contract.Error{
				Code:    contract.ProtocolMisuse,
				Message: negativeBackoffMessage,
			})
		}
		if err := engine.ReplayWait(ctx, delay); err != nil {
			return errors.Join(last, err)
		}
	}
	return last
}

// RetryInvocation applies the same policy to a public FunctionInvocation while
// retaining the last complete values for the generated method bridge.
func RetryInvocation(
	ctx context.Context,
	options RetryOptions,
	invocation contract.ReplayFunctionInvocation,
	arguments []contract.Argument,
) contract.InvocationResult {
	if invocation == nil {
		return contract.InvocationResult{
			Err: &contract.Error{
				Code: contract.ProtocolMisuse,
			},
		}
	}
	var last contract.InvocationResult
	stop := Retry(ctx, options, func(attemptContext context.Context) error {
		last = invocation.Replay(attemptContext, arguments)
		return last.Err
	})
	last.Err = stop
	return last
}
