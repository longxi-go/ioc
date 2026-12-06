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

package aop

import (
	"context"

	"github.com/longxi-go/gosr/pkg/aop"
)

type commonPoint struct {
	*Node
	work aop.ProceedFunc
}

// Common hides the generated return tuple behind the common error channel.
func Common(node *Node, work aop.ProceedFunc) aop.ProceedingJoinPoint {
	return &commonPoint{
		Node: node,
		work: work,
	}
}

func (p *commonPoint) Proceed(ctx context.Context) error {
	return p.Step(ctx, p.work)
}

type typedPoint[F any] struct {
	*Node
	next F
}

// Typed accepts a generated next whose body enters Node.Step before downstream.
func Typed[F any](node *Node, next F) aop.TypedJoinPoint[F] {
	return &typedPoint[F]{
		Node: node,
		next: next,
	}
}

func (p *typedPoint[F]) Next() F {
	p.core.Check()
	return p.next
}

type reboundPoint[F any] struct {
	aop.JoinPoint
	next F
}

// Rebind preserves the original guarded metadata view while an owner-local
// generated bridge converts an equivalent function signature to its named type.
func Rebind[F any](point aop.JoinPoint, next F) aop.TypedJoinPoint[F] {
	return &reboundPoint[F]{
		JoinPoint: point,
		next:      next,
	}
}

func (p *reboundPoint[F]) Next() F {
	_ = p.Signature()
	return p.next
}

type replayPoint[F any] struct {
	aop.JoinPoint
	attempt F
}

// Replaying accepts a generated attempt whose body enters Node.Replay. Every
// actual attempt must construct fresh downstream nodes and retain explicit inputs.
func Replaying[F any](node *Node, attempt F) aop.ReplayJoinPoint[F] {
	return &replayPoint[F]{
		JoinPoint: node,
		attempt:   attempt,
	}
}

// RebindReplay preserves node lifetime while an owner bridge converts the exact
// replay signature to the Advice author's equivalent named function type.
func RebindReplay[F any](point aop.JoinPoint, attempt F) aop.ReplayJoinPoint[F] {
	return &replayPoint[F]{
		JoinPoint: point,
		attempt:   attempt,
	}
}

func (p *replayPoint[F]) Replay() F {
	_ = p.Signature()
	return p.attempt
}
