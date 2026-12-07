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
	"slices"

	"github.com/longxi-go/gosr/pkg/aop"
)

type Node struct {
	call      *Invocation
	input     context.Context
	arguments []aop.Argument
	gate      guard
}

func (i *Invocation) Node(ctx context.Context, arguments []aop.Argument) *Node {
	i.validate(ctx)
	return &Node{
		call:      i,
		input:     ctx,
		arguments: slices.Clone(arguments),
		gate: guard{
			active: true,
		},
	}
}

func (n *Node) Check() {
	n.gate.check()
	n.call.validate(n.input)
}

func (n *Node) Close() {
	n.gate.close()
}

// Execute retires continuation rights before releasing entry-owned resources.
// Shared request/application instances never enter this cleanup list.
func (n *Node) Execute(work aop.ProceedFunc, cleanup aop.CleanupFunc) error {
	n.Check()
	return n.call.unwind(func() error {
		return work(n.input)
	}, []aop.CleanupFunc{cleanup}, n.Close)
}

func (n *Node) Signature() aop.Signature {
	n.Check()
	return n.call.signature
}

func (n *Node) Args() []aop.Argument {
	n.Check()
	return slices.Clone(n.arguments)
}

// Step consumes this node's single-use continuation. ctx must retain the current
// invocation identity; work receives its values under all existing owner controls.
func (n *Node) Step(ctx context.Context, work aop.ProceedFunc) error {
	n.call.validate(ctx)
	n.gate.enter()
	defer n.gate.running.Done()
	effective, release := controlledContext(ctx, n.call.input, n.input)
	defer release()
	if cause := cancellation(effective); cause != nil {
		return &aop.Error{
			Code:  aop.AdmissionRejected,
			Cause: cause,
		}
	}
	return work(effective)
}
