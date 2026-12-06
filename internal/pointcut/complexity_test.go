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

package pointcut_test

import (
	"fmt"
	"testing"

	"github.com/longxi-go/ioc/internal/pointcut"
)

func TestSharedReferencesDoNotExpandAnExponentialTree(t *testing.T) {
	declarations := map[string]pointcut.Declaration{
		"P0": {
			Expression: "execution(Orders.Get)",
		},
	}
	for i := 1; i <= 32; i++ {
		previous := fmt.Sprintf("P%d()", i-1)
		declarations[fmt.Sprintf("P%d", i)] = pointcut.Declaration{
			Expression: previous + " || " + previous,
		}
	}
	selector, err := pointcut.Compile(pointcut.Input{
		Declarations: declarations,
		Expression:   "P32()",
		Resolve: func(kind pointcut.Kind, _ string) (pointcut.Atom, error) {
			return pointcut.Atom{
				Kind:   kind,
				Type:   "example.org/Orders",
				Method: "Get",
			}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	miss := pointcut.Method{
		Name:       "Save",
		Interfaces: []string{"example.org/Orders"},
	}
	if selector.Match(miss) || selector.MayMatch(miss) {
		t.Fatal("named reference changed method selection")
	}
	hit := pointcut.Method{
		Name:       "Get",
		Interfaces: miss.Interfaces,
	}
	if !selector.Match(hit) || !selector.MayMatch(hit) {
		t.Fatal("shared declaration lost its positive match")
	}
}
