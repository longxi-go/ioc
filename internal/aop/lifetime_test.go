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
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
)

func TestCompletedInvocationDetachesTerminalNotification(t *testing.T) {
	parent := New(Options{
		Context: context.Background(),
	})
	err := parent.Execute(func(ctx context.Context) error {
		child := New(Options{
			Context: ctx,
		})
		if err := child.Execute(func(context.Context) error {
			return nil
		}, nil); err != nil {
			return err
		}
		select {
		case <-child.replayContext.Done():
		default:
			t.Fatal("completed invocation retained live replay cancellation resources")
		}
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	independent := New(Options{
		Context: parent.bound,
	})
	if independent.parent != nil {
		t.Fatal("expired invocation became a new call's active ancestor")
	}
	_ = independent.Execute(func(context.Context) error {
		return nil
	}, []contract.CleanupFunc{})
}
