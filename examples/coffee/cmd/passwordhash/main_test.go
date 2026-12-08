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
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestRunHashesStdinWithoutChangingPasswordSpaces(t *testing.T) {
	for _, ending := range []string{"", "\n", "\r\n"} {
		var output bytes.Buffer
		if err := run(strings.NewReader(" test-only-password "+ending), &output); err != nil {
			t.Fatal(err)
		}
		hash := strings.TrimSuffix(output.String(), "\n")
		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(" test-only-password ")); err != nil {
			t.Fatal(err)
		}
		if cost, err := bcrypt.Cost([]byte(hash)); err != nil || cost != bcrypt.DefaultCost {
			t.Fatalf("cost=%d %v", cost, err)
		}
	}
}

func TestRunRejectsEmptyMultilineAndLongInput(t *testing.T) {
	for _, input := range []string{"", "\n", "a\nb", "a\r", strings.Repeat("x", 73)} {
		var output bytes.Buffer
		if err := run(strings.NewReader(input), &output); err == nil || output.Len() != 0 {
			t.Fatalf("invalid input accepted, output bytes=%d", output.Len())
		}
	}
}
