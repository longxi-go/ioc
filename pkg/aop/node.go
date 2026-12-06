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
	engine "github.com/longxi-go/ioc/internal/aop"
)

// Node is scoped to one Advice entry. Equivalent generated bridges defer Close
// until the Advice has exited and route every continuation through Step.
type Node struct {
	core *engine.Node
}

func (c *Call) Node(ctx context.Context, arguments []aop.Argument) *Node {
	return &Node{
		core: c.core.Node(ctx, arguments),
	}
}

func (n *Node) Close() {
	n.core.Close()
}

// Execute holds the continuation guard through the complete advice exit and
// cleans only resources explicitly transferred by this entry's resolution.
func (n *Node) Execute(work aop.ProceedFunc, cleanup aop.CleanupFunc) error {
	return n.core.Execute(work, cleanup)
}

func (n *Node) Signature() aop.Signature {
	return n.core.Signature()
}

func (n *Node) Args() []aop.Argument {
	return n.core.Args()
}

func (n *Node) Step(ctx context.Context, work aop.ProceedFunc) error {
	return n.core.Step(ctx, work)
}

func (n *Node) Observe(observer aop.Observer, work aop.ProceedFunc) error {
	return n.core.Observe(observer, work)
}
