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
	"sync/atomic"
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/pkg/aop"
)

type admissionHost struct {
	released atomic.Bool
}

func (h *admissionHost) Admit(ctx context.Context) (aop.Admission, error) {
	return aop.Admission{
		Context: ctx,
		Release: func() {
			h.released.Store(true)
		},
	}, nil
}

func TestCallRequiresAdmissionAndPreservesResults(t *testing.T) {
	host := &admissionHost{}
	ctx, cancel := context.WithCancelCause(context.Background())
	cause := errors.New("request disconnected")
	err := aop.Run(aop.Options{
		Context: ctx,
		Host:    host,
	}, func(ctx context.Context, call *aop.Call) error {
		node := call.Node(ctx, nil)
		defer node.Close()
		cancel(cause)
		return node.Step(context.WithoutCancel(ctx), func(context.Context) error {
			t.Fatal("WithoutCancel removed owner cancellation")
			return nil
		})
	})
	if !errors.Is(err, cause) || !errors.Is(err, context.Canceled) || !host.released.Load() {
		t.Fatalf("admission or cancellation lost: %v", err)
	}
}

func TestContinuationIsSingleUseAndExpiresWithAdvice(t *testing.T) {
	host := &admissionHost{}
	var retained *aop.Node
	count := 0
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    host,
	}, func(ctx context.Context, call *aop.Call) error {
		retained = call.Node(ctx, nil)
		defer retained.Close()
		work := func(context.Context) error {
			count++
			return nil
		}
		if err := retained.Step(ctx, work); err != nil {
			return err
		}
		assertMisuse(t, func() {
			_ = retained.Step(ctx, work)
		})
		return nil
	})
	if err != nil || count != 1 {
		t.Fatal("continuation repeated", err, count)
	}
	assertMisuse(t, func() {
		_ = retained.Args()
	})
}

func assertMisuse(t *testing.T, work func()) {
	t.Helper()
	defer func() {
		failure, ok := recover().(*contract.Error)
		if !ok || failure.Code != contract.ProtocolMisuse {
			t.Fatalf("missing typed protocol panic: %#v", failure)
		}
	}()
	work()
}
