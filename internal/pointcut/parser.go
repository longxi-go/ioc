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
	"strings"
	"unicode"
)

const (
	andToken                 = "&&"
	orToken                  = "||"
	notToken                 = "!"
	openToken                = "("
	closeToken               = ")"
	annotationPredicate      = "@annotation"
	executionPredicate       = "execution"
	maxNesting               = 128
	invalidSelectorFormat    = "pointcut at byte %d: %s"
	unexpectedTokenMessage   = "unexpected token"
	expectedPredicateMessage = "expected a metadata predicate or named reference"
	missingClosingMessage    = "missing closing parenthesis"
	missingResolverMessage   = "metadata resolver is unavailable"
	emptyPredicateMessage    = "predicate requires a type or method reference"
	invalidReferenceMessage  = "named pointcut references require empty parentheses"
	tooDeepMessage           = "selector nesting exceeds compilation limit"
	resolvePredicateFormat   = "pointcut %s(%s): %w"
)

type parser struct {
	text            string
	position, depth int
	resolve         ResolverFunc
	compiler        *compiler
}

func (p *parser) invalid(message string) error {
	return fmt.Errorf(invalidSelectorFormat, p.position, message)
}

func (p *parser) take(text string) bool {
	p.skipSpace()
	if !strings.HasPrefix(p.text[p.position:], text) {
		return false
	}
	p.position += len(text)
	return true
}

func (p *parser) skipSpace() {
	rest := p.text[p.position:]
	trimmed := strings.TrimLeftFunc(rest, unicode.IsSpace)
	p.position += len(rest) - len(trimmed)
}

func (p *parser) disjunction() (*node, error) {
	// Build every branch before evaluation. Short-circuit matching must not
	// hide malformed selectors or unresolved named Pointcuts in another branch.
	left, err := p.conjunction()
	for err == nil && p.take(orToken) {
		var right *node
		right, err = p.conjunction()
		left = &node{
			op:    orOperation,
			left:  left,
			right: right,
		}
	}
	return left, err
}

func (p *parser) conjunction() (*node, error) {
	// Parsing conjunctions inside disjunctions gives && higher precedence
	// than || without requiring callers to add redundant parentheses.
	left, err := p.unary()
	for err == nil && p.take(andToken) {
		var right *node
		right, err = p.unary()
		left = &node{
			op:    andOperation,
			left:  left,
			right: right,
		}
	}
	return left, err
}

func (p *parser) unary() (*node, error) {
	p.depth++
	defer func() {
		p.depth--
	}()
	// Bound recursive negation and grouping independently of expression width
	// so deeply nested untrusted source cannot exhaust the generator stack.
	if p.depth > maxNesting {
		return nil, p.invalid(tooDeepMessage)
	}
	if p.take(notToken) {
		child, err := p.unary()
		return &node{
			op:   notOperation,
			left: child,
		}, err
	}
	if p.take(openToken) {
		child, err := p.disjunction()
		if err == nil && !p.take(closeToken) {
			err = p.invalid(missingClosingMessage)
		}
		return child, err
	}
	return p.predicate()
}

func (p *parser) predicate() (*node, error) {
	p.skipSpace()
	start := p.position
	for p.position < len(p.text) {
		character := p.text[p.position]
		if character == '(' || character == ')' || character == ' ' || character == '\t' || character == '\n' || character == '\r' {
			break
		}
		p.position++
	}
	name := p.text[start:p.position]
	if name == "" || !p.take(openToken) {
		return nil, p.invalid(expectedPredicateMessage)
	}
	end := strings.Index(p.text[p.position:], closeToken)
	if end < 0 {
		return nil, p.invalid(missingClosingMessage)
	}
	value := strings.TrimSpace(p.text[p.position : p.position+end])
	p.position += end + len(closeToken)
	// Only built-in metadata predicates take an operand. Other names refer
	// to separately validated declarations and must use empty parentheses.
	if name != annotationPredicate && name != executionPredicate {
		if value != "" || !token.IsIdentifier(name) {
			return nil, p.invalid(invalidReferenceMessage)
		}
		return p.compiler.reference(name)
	}
	if value == "" {
		return nil, p.invalid(emptyPredicateMessage)
	}
	if p.resolve == nil {
		return nil, p.invalid(missingResolverMessage)
	}
	kind := Annotation
	if name == executionPredicate {
		kind = Execution
	}
	atom, err := p.resolve(kind, value)
	if err != nil {
		return nil, fmt.Errorf(resolvePredicateFormat, name, value, err)
	}
	return &node{
		atom: atom,
	}, nil
}
