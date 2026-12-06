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

	"github.com/longxi-go/ioc/internal/pointcut"
)

func ExampleCompile() {
	selector, err := pointcut.Compile(pointcut.Input{
		Expression: "execution(orders.Reader.Get)",
		Resolve: func(kind pointcut.Kind, _ string) (pointcut.Atom, error) {
			return pointcut.Atom{
				Kind:   kind,
				Type:   "example.org/orders.Reader",
				Method: "Get",
			}, nil
		},
	})
	fmt.Println(err, selector.Match(pointcut.Method{
		Name:       "Get",
		Interfaces: []string{"example.org/orders.Reader"},
	}))
	// Output: <nil> true
}
