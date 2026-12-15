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

// Node creates one Advice entry under ctx, which must retain this Call's identity.
// arguments are shallow snapshots of this entry's business slots. The generated
// caller must retire the node through Execute or Close before releasing resources.
func (c *Call) Node(ctx context.Context, arguments []aop.Argument) (*Node, error) {
	if c == nil || c.core == nil {
		return nil, &aop.Error{
			Code: aop.ProtocolMisuse,
		}
	}
	core, err := c.core.Node(ctx, arguments)
	if err != nil {
		return nil, err
	}
	return &Node{
		core: core,
	}, nil
}

// Close revokes new continuations and waits for admitted downstream work.
// It does not release resources; Execute owns the entry's cleanup callback.
func (n *Node) Close() {
	n.core.Close()
}

// Execute holds the continuation guard through the complete advice exit and
// cleans only resources explicitly transferred by this entry's resolution.
// work runs with the entry's admitted Context. cleanup may be nil; otherwise it
// runs after continuation retirement, including panic and goroutine termination.
func (n *Node) Execute(work func(context.Context) error, cleanup aop.CleanupFunc) error {
	return n.core.Execute(work, cleanup)
}

// Signature returns the method metadata snapshot for this node.
func (n *Node) Signature() aop.Signature {
	return n.core.Signature()
}

// Args copies argument slots; referenced objects retain their Go sharing semantics.

func (n *Node) Arguments() []aop.Argument {
	return n.core.Arguments()
}

func (n *Node) Args() []aop.Argument {
	return n.core.Args()
}

// Step advances work once. ctx must preserve the current invocation identity;
// derived values are allowed, but existing owner cancellation cannot be removed.
// Repeated, concurrent or expired continuation use returns a protocol error.
func (n *Node) Step(ctx context.Context, work func(context.Context) error) error {
	return n.core.Step(ctx, work)
}

// Observe invokes observer at entry and advances work on the observer's behalf.
// observer must be non-nil; its optional exit callback sees a node-local Outcome.
// It has no continuation or error-mapping rights. A returned error is still a
// Returned Outcome; panic and goroutine termination retain their distinct states.
func (n *Node) Observe(observer aop.Observer, work func(context.Context) error) error {
	return n.core.Observe(observer, work)
}

// ReplayAttempt retains last-result handling for generated rejection callbacks.
type ReplayAttempt struct {
	Work     func(context.Context) error
	Rejected func(error) error
}

// ReplayError is used by runtime tests and infrastructure adapters without a
// generated typed method target. Application AOP uses ReplayFunctionInvocation.
func (n *Node) Replay(ctx context.Context, attempt ReplayAttempt) error {
	return n.core.ReplayError(ctx, engine.ReplayCallbacks{
		Work:     attempt.Work,
		Rejected: attempt.Rejected,
	})
}
