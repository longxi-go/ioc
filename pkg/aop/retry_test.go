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

package aop_test

import (
	"context"
	"errors"
	"testing"
	"time"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/pkg/aop"
)

func TestRetryPreservesLastFailureAndCountsTotalAttempts(t *testing.T) {
	cause := errors.New("retryable")
	attempts := 0
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    &admissionHost{},
	}, func(ctx context.Context, call *aop.Call) error {
		node, err := call.Node(ctx, nil)
		if err != nil {
			return err
		}
		return node.Execute(func(ctx context.Context) error {
			return aop.Retry(ctx, aop.RetryOptions{
				MaxAttempts: 3,
				Retryable: func(err error) bool {
					return err == cause
				},
			}, func(ctx context.Context) error {
				return node.Replay(ctx, aop.ReplayAttempt{
					Work: func(context.Context) error {
						attempts++
						return cause
					},
				})
			})
		}, nil)
	})
	if err != cause || attempts != 3 {
		t.Fatalf("attempts=%d error=%v", attempts, err)
	}
}

func TestCleanupFailureTerminatesReplayEvenAfterErrorMapping(t *testing.T) {
	cause := errors.New("cleanup")
	attempts := 0
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    &admissionHost{},
	}, func(ctx context.Context, call *aop.Call) error {
		node, err := call.Node(ctx, nil)
		if err != nil {
			return err
		}
		return node.Execute(func(ctx context.Context) error {
			_ = node.Replay(ctx, aop.ReplayAttempt{
				Work: func(ctx context.Context) error {
					inner, err := call.Node(ctx, nil)
					if err != nil {
						return err
					}
					return inner.Execute(func(context.Context) error {
						attempts++
						return nil
					}, func() error {
						return cause
					})
				},
			})
			return node.Replay(ctx, aop.ReplayAttempt{
				Work: func(context.Context) error {
					attempts++
					return nil
				},
			})
		}, nil)
	})
	if attempts != 1 || !errors.Is(err, cause) || !errors.Is(err, &contract.Error{
		Code: contract.CleanupFailed,
	}) {
		t.Fatalf("terminal cleanup was bypassed: %d %v", attempts, err)
	}
}

func TestRetryCancellationDuringBackoffPreservesPriorBusinessError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cause := errors.New("retryable")
	attempts := 0
	err := aop.Run(aop.Options{
		Context: ctx,
		Host:    &admissionHost{},
	}, func(ctx context.Context, call *aop.Call) error {
		return aop.Retry(ctx, aop.RetryOptions{
			MaxAttempts: 3,
			Retryable: func(error) bool {
				return true
			},
			Backoff: func(int, error) time.Duration {
				cancel()
				return time.Hour
			},
		}, func(context.Context) error {
			attempts++
			return cause
		})
	})
	if attempts != 1 || !errors.Is(err, cause) || !errors.Is(err, context.Canceled) {
		t.Fatalf("%d %v", attempts, err)
	}
}
