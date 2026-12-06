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

import (
	"fmt"
	"go/token"
	"slices"
)

const (
	invalidNameFormat        = "pointcut: invalid declaration %q"
	unknownReferenceFormat   = "pointcut: unknown reference %q"
	cyclicReferenceFormat    = "pointcut: cyclic reference %q"
	declarationErrorFormat   = "pointcut %s: %w"
	tooManyReferencesMessage = "pointcut reference nesting exceeds 128 levels"
	maxReferences            = 128
)

type compiler struct {
	input    Input
	resolved map[string]*node
	visiting map[string]bool
}

// Compile checks the entire Aspect declaration set before constructing the
// advice expression. Invalid unused declarations cannot hide behind a selector.
func Compile(input Input) (Expression, error) {
	c := compiler{
		input:    input,
		resolved: map[string]*node{},
		visiting: map[string]bool{},
	}
	names := make([]string, 0, len(input.Declarations))
	for name := range input.Declarations {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !token.IsIdentifier(name) || name == "_" {
			return Expression{}, fmt.Errorf(invalidNameFormat, name)
		}
		if _, err := c.reference(name); err != nil {
			return Expression{}, err
		}
	}
	root, err := c.parse(input.Expression, input.Resolve)
	return Expression{
		root: root,
	}, err
}

func (c *compiler) reference(name string) (*node, error) {
	if resolved := c.resolved[name]; resolved != nil {
		return resolved, nil
	}
	declaration, ok := c.input.Declarations[name]
	if !ok {
		return nil, fmt.Errorf(unknownReferenceFormat, name)
	}
	if c.visiting[name] {
		return nil, fmt.Errorf(cyclicReferenceFormat, name)
	}
	if len(c.visiting) >= maxReferences {
		return nil, fmt.Errorf("%s", tooManyReferencesMessage)
	}
	c.visiting[name] = true
	resolve := declaration.Resolve
	if resolve == nil {
		resolve = c.input.Resolve
	}
	resolved, err := c.parse(declaration.Expression, resolve)
	delete(c.visiting, name)
	if err != nil {
		return nil, fmt.Errorf(declarationErrorFormat, name, err)
	}
	c.resolved[name] = resolved
	return resolved, nil
}

func (c *compiler) parse(text string, resolve ResolverFunc) (*node, error) {
	p := parser{
		text:     text,
		resolve:  resolve,
		compiler: c,
	}
	root, err := p.disjunction()
	if err == nil && p.position < len(p.text) {
		return nil, p.invalid(unexpectedTokenMessage)
	}
	return root, err
}
