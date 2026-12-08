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
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/longxi-go/ioc"
	managed "github.com/longxi-go/ioc/pkg/context"
)

func TestDefaultScenarioInvokesTargetOnce(t *testing.T) {
	var output bytes.Buffer
	if err := run(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	want := "scenario=success value=\"order:42\" target_calls=1 observations=1 result=success\n"
	if output.String() != want {
		t.Fatalf("default output = %q; want %q", output.String(), want)
	}
}

func TestScenarioRunsAreIsolated(t *testing.T) {
	cases := []struct {
		name scenario
		want string
	}{
		{
			successScenario,
			"scenario=success value=\"order:42\" target_calls=1 observations=1 result=success\n",
		},
		{
			deniedScenario,
			"scenario=denied value=\"\" target_calls=0 observations=0 result=denied\n",
		},
		{
			retryScenario,
			"scenario=retry value=\"order:42\" target_calls=3 observations=3 result=success\n",
		},
		// A second run must not inherit the previous app's failed attempts.
		{
			successScenario,
			"scenario=success value=\"order:42\" target_calls=1 observations=1 result=success\n",
		},
	}
	for _, test := range cases {
		t.Run(string(test.name), func(t *testing.T) {
			var output bytes.Buffer
			if err := runScenario(t.Context(), &output, test.name); err != nil {
				t.Fatal(err)
			}
			if output.String() != test.want {
				t.Fatalf("output = %q; want %q", output.String(), test.want)
			}
		})
	}
}

func TestRejectedScenarioHasNoTargetOrObservationSideEffects(t *testing.T) {
	application := startScenarioApplication(t)
	orders, err := application.GetBean[Orders](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	counts, err := application.GetBean[*InvocationCounts](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	value, attempt, err := orders.Get(withScenario(t.Context(), deniedScenario), "42")
	if !errors.Is(err, errDenied) || value != "" || attempt != 0 {
		t.Fatalf("denied tuple = %q, %d, %v", value, attempt, err)
	}
	if counts.targets.Load() != 0 || counts.observations.Load() != 0 {
		t.Fatal("denied call entered the downstream target or observation")
	}
}

func TestUnclassifiedErrorRetainsPartialTupleWithoutRetry(t *testing.T) {
	application := startScenarioApplication(t)
	orders, err := application.GetBean[Orders](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	counts, err := application.GetBean[*InvocationCounts](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	value, attempt, err := orders.Get(withScenario(t.Context(), retryScenario), "invalid")
	if !errors.Is(err, errInvalidOrder) || value != "order:invalid" || attempt != 1 {
		t.Fatalf("partial tuple = %q, %d, %v", value, attempt, err)
	}
	if counts.targets.Load() != 1 || counts.observations.Load() != 1 {
		t.Fatal("unclassified failure was replayed or not observed")
	}
}

func TestTypedNormalizationReplacesDownstreamValue(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			"blank default",
			"  ",
			"order:42",
		},
		{
			"trimmed id",
			" 7 ",
			"order:7",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			application := startScenarioApplication(t)
			orders, err := application.GetBean[Orders](t.Context())
			if err != nil {
				t.Fatal(err)
			}
			value, attempt, err := orders.Get(t.Context(), test.input)
			if err != nil || value != test.want || attempt != 1 {
				t.Fatalf("normalized tuple = %q, %d, %v", value, attempt, err)
			}
		})
	}
}

func TestCancelledCallDoesNotReachTarget(t *testing.T) {
	application := startScenarioApplication(t)
	orders, err := application.GetBean[Orders](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	counts, err := application.GetBean[*InvocationCounts](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	value, attempt, err := orders.Get(ctx, "42")
	if !errors.Is(err, context.Canceled) || value != "" || attempt != 0 {
		t.Fatalf("cancelled tuple = %q, %d, %v", value, attempt, err)
	}
	if counts.targets.Load() != 0 || counts.observations.Load() != 0 {
		t.Fatal("cancelled call entered the target or observation")
	}
}

func TestUnknownScenarioHasNoInvocationSummary(t *testing.T) {
	var output bytes.Buffer
	if err := runScenario(t.Context(), &output, scenario("unknown")); !errors.Is(err, errScenario) {
		t.Fatalf("unknown scenario: %v", err)
	}
	if output.Len() != 0 {
		t.Fatal("invalid scenario wrote an invocation summary")
	}
}

func startScenarioApplication(t *testing.T) *managed.Application {
	t.Helper()
	application, err := ioc.NewApplicationContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := application.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if err := application.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return application
}
