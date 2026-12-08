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
	"errors"
	"testing"
)

func TestCommandSelectsScenarios(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			"default",
			nil,
			"scenario=success value=\"order:42\" target_calls=1 observations=1 result=success\n",
		},
		{
			"explicit success",
			[]string{"-scenario", "success"},
			"scenario=success value=\"order:42\" target_calls=1 observations=1 result=success\n",
		},
		{
			"denied",
			[]string{"-scenario", "denied"},
			"scenario=denied value=\"\" target_calls=0 observations=0 result=denied\n",
		},
		{
			"retry",
			[]string{"-scenario", "retry"},
			"scenario=retry value=\"order:42\" target_calls=3 observations=3 result=success\n",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var output, diagnostics bytes.Buffer
			if err := runCLI(t.Context(), test.args, &output, &diagnostics); err != nil {
				t.Fatal(err)
			}
			if output.String() != test.want || diagnostics.Len() != 0 {
				t.Fatalf("output = %q; diagnostics = %q", output.String(), diagnostics.String())
			}
		})
	}
}

func TestCommandRejectsInvalidSelectionWithoutRunningTarget(t *testing.T) {
	cases := [][]string{
		{
			"-scenario",
			"unknown",
		},
		{
			"unexpected-argument",
		},
	}
	for _, args := range cases {
		t.Run(args[0], func(t *testing.T) {
			var output, diagnostics bytes.Buffer
			if err := runCLI(t.Context(), args, &output, &diagnostics); !errors.Is(err, errScenario) {
				t.Fatalf("invalid selection error = %v", err)
			}
			if output.Len() != 0 {
				t.Fatal("invalid selection wrote an invocation summary")
			}
		})
	}
}
