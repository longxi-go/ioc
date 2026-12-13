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
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
)

func TestReplayNilNodeReturnsProtocolMisuse(t *testing.T) {
	result := Replay(nil, context.Background(), nil)
	if !errors.Is(result.Err, &contract.Error{
		Code: contract.ProtocolMisuse,
	}) {
		t.Fatalf("nil node replay error = %v, want ProtocolMisuse", result.Err)
	}
}

func TestCompletedInvocationDetachesTerminalNotification(t *testing.T) {
	parent, err := New(Options{
		Context: context.Background(),
	})
	if err != nil {
		t.Fatal(err)
	}
	result := parent.ExecuteResult(func(ctx context.Context) contract.InvocationResult {
		child, err := New(Options{
			Context: ctx,
		})
		if err != nil {
			return contract.InvocationResult{
				Err: err,
			}
		}
		childResult := child.ExecuteResult(func(context.Context) contract.InvocationResult {
			return contract.InvocationResult{}
		}, nil)
		if childResult.Err != nil {
			return childResult
		}
		select {
		case <-child.replayContext.Done():
		default:
			t.Fatal("completed invocation retained live replay cancellation resources")
		}
		return contract.InvocationResult{}
	}, nil)
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	independent, err := New(Options{
		Context: parent.bound,
	})
	if err != nil {
		t.Fatal(err)
	}
	if independent.parent != nil {
		t.Fatal("expired invocation became a new call's active ancestor")
	}
	_ = independent.ExecuteResult(func(context.Context) contract.InvocationResult {
		return contract.InvocationResult{}
	}, []contract.CleanupFunc{})
}
