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
	"errors"
	"testing"

	"github.com/longxi-go/ioc/internal/pointcut"
)

func TestCompositionUsesCanonicalAtomsAndValidatesUnreachableBranches(t *testing.T) {
	resolved := []string{}
	resolve := func(kind pointcut.Kind, name string) (pointcut.Atom, error) {
		resolved = append(resolved, name)
		switch name {
		case "audit.Audited":
			return pointcut.Atom{
				Kind: kind,
				Type: "example.com/audit.Audited",
			}, nil
		case "orders.Reader.Get":
			return pointcut.Atom{
				Kind:   kind,
				Type:   "example.com/orders.Reader",
				Method: "Get",
			}, nil
		default:
			return pointcut.Atom{}, errors.New("unknown type")
		}
	}
	selectors, err := pointcut.Compile(pointcut.Input{
		Declarations: map[string]pointcut.Declaration{
			"audited": {
				Expression: "@annotation(audit.Audited)",
			},
		},
		Expression: "audited() && (execution(orders.Reader.Get) || !audited())",
		Resolve:    resolve,
	})
	if err != nil {
		t.Fatal(err)
	}
	method := pointcut.Method{
		Name:        "Get",
		Interfaces:  []string{"example.com/orders.Reader"},
		Annotations: []string{"example.com/audit.Audited"},
	}
	if !selectors.Match(method) {
		t.Fatal("composition lost interface or annotation identity")
	}
	method.Name = "Save"
	if selectors.Match(method) {
		t.Fatal("method membership leaked across one logical method")
	}
	_, err = pointcut.Compile(pointcut.Input{
		Expression: "@annotation(audit.Audited) || execution(missing.Reader.Get)",
		Resolve:    resolve,
	})
	if err == nil {
		t.Fatal("invalid OR branch bypassed static validation")
	}
	if len(resolved) < 3 {
		t.Fatal("type resolution was deferred until invocation")
	}
}

func TestMalformedAndCyclicSelectorsAreRejected(t *testing.T) {
	for _, expression := range []string{"", "()", "unknown()", "execution()", "x(1)", "!", "x() & x()", "x() trailing"} {
		t.Run(expression, func(t *testing.T) {
			_, err := pointcut.Compile(pointcut.Input{
				Expression: expression,
				Declarations: map[string]pointcut.Declaration{
					"x": {
						Expression: "x()",
					},
				},
			})
			if err == nil {
				t.Fatal("invalid selector accepted")
			}
		})
	}
	_, err := pointcut.Compile(pointcut.Input{
		Expression: "a()",
		Declarations: map[string]pointcut.Declaration{
			"a": {
				Expression: "b()",
			},
			"b": {
				Expression: "a()",
			},
		},
	})
	if err == nil {
		t.Fatal("cyclic named selectors accepted")
	}
}
