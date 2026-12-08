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

package main

import (
	"context"
	"errors"

	"github.com/longxi-go/gosr/pkg/aop"
	runtimeaop "github.com/longxi-go/ioc/pkg/aop"
)

// Retry is an explicitly configured Advice, not a default framework policy.
// Only the retry scenario grants repeated attempts. Other scenarios traverse
// this node once; ordinary typed Next elsewhere remains a single-use continuation.
// +at:aop:Around:value="audited()",order=0
func (*OrderAspect) Retry(ctx context.Context, point aop.ReplayJoinPoint[GetFunc], id string) (string, int, error) {
	if selectedScenario(ctx) != retryScenario {
		return point.Replay()(ctx, id)
	}
	var value string
	var attempts int
	execute := func(ctx context.Context) error {
		var err error
		// Replay re-enters inner Observe and Target with explicit typed inputs;
		// it does not repeat the outer authorization or normalization nodes.
		value, attempts, err = point.Replay()(ctx, id)
		return err
	}
	err := runtimeaop.Retry(ctx, runtimeaop.RetryOptions{
		MaxAttempts: totalAttempts,
		Retryable:   transientFailure,
	}, execute)
	// Preserve the complete last attempt tuple, including partial business data
	// on a permanent failure; Retry must not fabricate a successful result.
	return value, attempts, err
}

func transientFailure(err error) bool {
	return errors.Is(err, errUnavailable)
}
