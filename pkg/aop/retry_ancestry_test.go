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

	"github.com/longxi-go/ioc/pkg/aop"
)

func TestNestedCleanupFailureCannotBeHiddenByNewReplayHandle(t *testing.T) {
	failure := errors.New("owned cleanup failed")
	attempts := 0
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    &admissionHost{},
	}, func(ctx context.Context, outer *aop.Call) error {
		_ = aop.Run(aop.Options{
			Context: ctx,
			Host:    &admissionHost{},
		}, func(ctx context.Context, inner *aop.Call) error {
			node, err := inner.Node(ctx, nil)
			if err != nil {
				return err
			}
			return node.Execute(func(context.Context) error {
				return nil
			}, func() error {
				return failure
			})
		})
		return aop.Run(aop.Options{
			Context: ctx,
			Host:    &admissionHost{},
		}, func(ctx context.Context, replacement *aop.Call) error {
			return aop.Retry(ctx, aop.RetryOptions{
				MaxAttempts: 2,
				Retryable: func(error) bool {
					return true
				},
			}, func(context.Context) error {
				attempts++
				return nil
			})
		})
	})
	if attempts != 0 || !errors.Is(err, failure) {
		t.Fatalf("new inner invocation bypassed terminal ancestor: attempts=%d error=%v", attempts, err)
	}
	if err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    &admissionHost{},
	}, func(ctx context.Context, call *aop.Call) error {
		return aop.Retry(ctx, aop.RetryOptions{
			MaxAttempts: 1,
			Retryable: func(error) bool {
				return true
			},
		}, func(context.Context) error {
			attempts++
			return nil
		})
	}); err != nil || attempts != 1 {
		t.Fatalf("independent root was poisoned: attempts=%d error=%v", attempts, err)
	}
}

func TestNestedRetryKeepsIndependentTotalBudgets(t *testing.T) {
	failure := errors.New("retryable")
	attempts := 0
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    &admissionHost{},
	}, func(ctx context.Context, call *aop.Call) error {
		options := aop.RetryOptions{
			MaxAttempts: 3,
			Retryable: func(error) bool {
				return true
			},
		}
		return aop.Retry(ctx, options, func(ctx context.Context) error {
			return aop.Retry(ctx, options, func(context.Context) error {
				attempts++
				return failure
			})
		})
	})
	if err != failure || attempts != 9 {
		t.Fatalf("attempts=%d error=%v", attempts, err)
	}
}
