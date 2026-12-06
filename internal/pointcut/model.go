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

package pointcut

import "slices"

// Kind distinguishes supported metadata predicates without a dynamic evaluator.
type Kind string

const (
	Annotation Kind = "annotation"
	Execution  Kind = "execution"
	wildcard        = "*"
)

// Atom contains canonical source identities, never file-local import spellings.
type Atom struct {
	Kind   Kind
	Type   string
	Method string
}

// ResolverFunc resolves one atom in its declaring file's type/annotation scope.
type ResolverFunc = func(Kind, string) (Atom, error)

// Declaration retains the defining file's scope across named references.
type Declaration struct {
	Expression string
	Resolve    ResolverFunc
}

// Input is one Aspect's closed set of declarations and an advice selector.
type Input struct {
	Declarations map[string]Declaration
	Expression   string
	Resolve      ResolverFunc
}

// Method contains all memberships of one Bean's logical method. Annotation
// conflict resolution has already completed before this view is constructed.
type Method struct {
	Name        string
	Interfaces  []string
	Annotations []string
}

type operation uint8

const (
	atomOperation operation = iota
	andOperation
	orOperation
	notOperation
)

type node struct {
	op          operation
	atom        Atom
	left, right *node
}

// Expression is immutable after compilation and retains no resolver callbacks.
type Expression struct {
	root *node
}

// Match evaluates metadata only; it never executes advice or reads call values.
func (e Expression) Match(method Method) bool {
	return matches(e.root, method, make(map[*node]bool))
}

func matches(n *node, method Method, cache map[*node]bool) bool {
	if n == nil {
		return false
	}
	if value, found := cache[n]; found {
		return value
	}
	value := matchNode(n, method, cache)
	cache[n] = value
	return value
}

func matchNode(n *node, method Method, cache map[*node]bool) bool {
	switch n.op {
	case andOperation:
		return matches(n.left, method, cache) && matches(n.right, method, cache)
	case orOperation:
		return matches(n.left, method, cache) || matches(n.right, method, cache)
	case notOperation:
		return !matches(n.left, method, cache)
	default:
		return matchesAtom(n.atom, method)
	}
}

func matchesAtom(atom Atom, method Method) bool {
	if atom.Kind == Annotation {
		return slices.Contains(method.Annotations, atom.Type)
	}
	return slices.Contains(method.Interfaces, atom.Type) &&
		(atom.Method == wildcard || atom.Method == method.Name)
}
