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
	"slices"
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/pkg/aop"
)

type observing struct {
	onExit contract.ObservationExitFunc
}

func (o observing) Observe(contract.Observation) contract.ObservationExitFunc {
	return o.onExit
}

func TestObservationAndCleanupCannotReplaceDownstreamPanic(t *testing.T) {
	primary, secondary := new(int), new(int)
	host := &admissionHost{}
	var diagnostics []contract.Diagnostic
	observer := observing{
		onExit: func(outcome contract.Outcome) {
			value, panicked := outcome.Panic()
			if outcome.State() != contract.Panicked || !panicked || value != primary {
				t.Fatal("observation lost original panic")
			}
			panic(secondary)
		},
	}
	defer func() {
		if value := recover(); value != primary || !host.released.Load() {
			t.Fatalf("primary panic or owner protection lost: %v", value)
		}
		if len(diagnostics) != 2 || diagnostics[0].Phase != contract.ObservationExit || diagnostics[0].Failure != secondary || diagnostics[1].Phase != contract.Cleanup {
			t.Fatalf("additional failures lost: %#v", diagnostics)
		}
	}()
	_ = aop.Run(aop.Options{
		Context: context.Background(),
		Host:    host,
		Reporter: func(diagnostic contract.Diagnostic) {
			diagnostics = append(diagnostics, diagnostic)
			panic("reporter failure")
		},
		Cleanups: []contract.CleanupFunc{
			func() error {
				return errors.New("cleanup failure")
			},
		},
	}, func(ctx context.Context, call *aop.Call) error {
		node, err := call.Node(ctx, nil)
		if err != nil {
			return err
		}
		defer node.Close()
		return node.Observe(observer, func(context.Context) error {
			panic(primary)
		})
	})
}

func TestCleanupContinuesAndPreservesBusinessErrorIdentity(t *testing.T) {
	business, cleanup := errors.New("business"), errors.New("cleanup")
	var sequence []int
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    &admissionHost{},
		Cleanups: []contract.CleanupFunc{
			func() error {
				sequence = append(sequence, 1)
				return cleanup
			},
			func() error {
				sequence = append(sequence, 2)
				panic(cleanup)
			},
		},
	}, func(context.Context, *aop.Call) error {
		return business
	})
	if !errors.Is(err, business) || !errors.Is(err, cleanup) || !errors.Is(err, &contract.Error{
		Code: contract.CleanupFailed,
	}) || !slices.Equal(sequence, []int{2, 1}) {
		t.Fatal("cleanup suppressed causes or remaining callbacks", err, sequence)
	}
}
