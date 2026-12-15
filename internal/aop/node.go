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

	contract "github.com/longxi-go/gosr/pkg/aop"
)

type Continuation func(context.Context, []contract.Argument) contract.InvocationResult

type Node struct {
	call      *Invocation
	input     context.Context
	arguments []contract.Argument
	next      Continuation
	replay    Continuation
	gate      guard
}

func (i *Invocation) Node(
	ctx context.Context,
	arguments []contract.Argument,
	continuations ...Continuation,
) (*Node, error) {
	if err := i.validate(ctx); err != nil {
		return nil, err
	}
	var next, replay Continuation
	if len(continuations) > 0 {
		next = continuations[0]
	}
	if len(continuations) > 1 {
		replay = continuations[1]
	}
	if next == nil {
		next = func(context.Context, []contract.Argument) contract.InvocationResult {
			return contract.InvocationResult{
				Err: &contract.Error{
					Code: contract.ProtocolMisuse,
				},
			}
		}
	}
	return &Node{
		call:      i,
		input:     ctx,
		arguments: slices.Clone(arguments),
		next:      next,
		replay:    replay,
		gate: guard{
			active: true,
		},
	}, nil
}

func (n *Node) Context() context.Context {
	return n.input
}

func (n *Node) ReportDiagnostic(diagnostic contract.Diagnostic) {
	n.call.report(diagnostic)
}

func (n *Node) Signature() contract.Signature {
	return n.call.signature
}

func (n *Node) Arguments() []contract.Argument {
	return slices.Clone(n.arguments)
}

func (n *Node) Proceed() contract.InvocationResult {
	return n.ProceedWith(n.input, n.arguments)
}

func (n *Node) ProceedWith(ctx context.Context, arguments []contract.Argument) contract.InvocationResult {
	return n.continueWith(ctx, arguments, false)
}

func (n *Node) Check() error {
	if err := n.gate.check(); err != nil {
		return err
	}
	return n.call.validate(n.input)
}

func (n *Node) Close() {
	n.gate.close()
}

func (n *Node) ExecuteResult(
	work func() contract.InvocationResult,
	cleanup contract.CleanupFunc,
) contract.InvocationResult {
	return n.call.unwindResult(func() contract.InvocationResult {
		if err := n.Check(); err != nil {
			return contract.InvocationResult{
				Err: err,
			}
		}
		if work == nil {
			return contract.InvocationResult{
				Err: &contract.Error{
					Code: contract.ProtocolMisuse,
				},
			}
		}
		return work()
	}, []contract.CleanupFunc{cleanup}, n.Close)
}

// Execute adapts internal lifecycle callbacks that expose no result tuple.
func (n *Node) Execute(work func(context.Context) error, cleanup contract.CleanupFunc) error {
	if work == nil {
		result := n.ExecuteResult(nil, cleanup)
		return result.Err
	}
	result := n.ExecuteResult(func() contract.InvocationResult {
		return contract.InvocationResult{
			Err: work(n.input),
		}
	}, cleanup)
	return result.Err
}

// Args is retained for internal container diagnostics; application advice uses
// the public FunctionInvocation.Arguments contract.
func (n *Node) Args() []contract.Argument {
	return n.Arguments()
}

// Step adapts infrastructure callbacks to the same guarded continuation slot.
func (n *Node) Step(ctx context.Context, work func(context.Context) error) error {
	result := n.continueError(ctx, work)
	return result
}

func (n *Node) continueError(ctx context.Context, work func(context.Context) error) error {
	if n == nil || n.call == nil || work == nil {
		return &contract.Error{
			Code: contract.ProtocolMisuse,
		}
	}
	if err := n.call.validate(ctx); err != nil {
		return err
	}
	if err := n.gate.enter(); err != nil {
		return err
	}
	defer n.gate.running.Done()
	effective, release := controlledContext(ctx, n.call.input, n.input)
	defer release()
	if cause := cancellation(effective); cause != nil {
		return &contract.Error{
			Code:  contract.AdmissionRejected,
			Cause: cause,
		}
	}
	return work(effective)
}

type ReplayCallbacks struct {
	Work     func(context.Context) error
	Rejected func(error) error
}

// ReplayError supports container lifecycle tests that exercise replay gates
// without constructing a generated target continuation.
func (n *Node) ReplayError(ctx context.Context, callbacks ReplayCallbacks) error {
	if n == nil || n.call == nil || callbacks.Work == nil {
		return &contract.Error{
			Code: contract.ProtocolMisuse,
		}
	}
	if err := n.call.validate(ctx); err != nil {
		return err
	}
	if err := n.gate.enterReplay(); err != nil {
		return err
	}
	defer n.gate.finishReplay()
	effective, release := controlledContext(ctx, n.call.input, n.input)
	defer release()
	if err := n.call.replayGate(effective); err != nil {
		if callbacks.Rejected != nil {
			return callbacks.Rejected(err)
		}
		return err
	}
	return callbacks.Work(effective)
}

// Observe is an internal adapter for infrastructure callbacks. Generated
// application chains adapt Observer to FunctionInterceptor through ObserverInterceptor.
func (n *Node) Observe(observer contract.Observer, work func(context.Context) error) error {
	if observer == nil || work == nil {
		return &contract.Error{
			Code: contract.ProtocolMisuse,
		}
	}
	var resultErr error
	returned := false
	onExit := observer.Observe(contract.NewObservation(n.call.signature, n.arguments))
	defer func() {
		primary := recover()
		outcome := contract.AbortedOutcome()
		if primary != nil {
			outcome = contract.PanickedOutcome(primary)
		} else if returned {
			outcome = contract.ReturnedOutcome(resultErr)
		}
		secondary := observationExit(onExit, outcome)
		if primary != nil || !returned {
			if secondary != nil {
				n.call.report(contract.Diagnostic{
					Phase:   contract.ObservationExit,
					Failure: secondary,
				})
			}
			if primary != nil {
				panic(primary)
			}
			return
		}
		if secondary != nil {
			panic(secondary)
		}
	}()
	resultErr = n.Step(n.input, work)
	returned = true
	return resultErr
}

func observationExit(onExit contract.ObservationExitFunc, outcome contract.Outcome) (failure any) {
	defer func() {
		failure = recover()
	}()
	if onExit != nil {
		onExit(outcome)
	}
	return nil
}

func Replay(node *Node, ctx context.Context, arguments []contract.Argument) contract.InvocationResult {
	n := node
	if n == nil || n.call == nil || n.replay == nil {
		failure := &contract.Error{
			Code: contract.ProtocolMisuse,
		}
		if n != nil && n.call != nil {
			failure.Method = n.call.signature.Identity()
		}
		return contract.InvocationResult{
			Err: failure,
		}
	}
	return n.continueWith(ctx, arguments, true)
}

func (n *Node) continueWith(
	ctx context.Context,
	arguments []contract.Argument,
	replay bool,
) contract.InvocationResult {
	// 1. Reject a foreign or expired Context before consuming continuation rights.
	if n == nil || n.call == nil {
		return contract.InvocationResult{
			Err: &contract.Error{
				Code: contract.ProtocolMisuse,
			},
		}
	}
	if err := n.call.validate(ctx); err != nil {
		return contract.InvocationResult{
			Err: err,
		}
	}
	if err := validateArgumentSlots(n.arguments, arguments); err != nil {
		return contract.InvocationResult{
			Err: err,
		}
	}
	if replay {
		if err := n.enterReplay(); err != nil {
			return contract.InvocationResult{
				Err: err,
			}
		}
		return n.replayResult(ctx, arguments)
	}
	// 2. The ordinary continuation is single use. The guard and close operation
	// serialize admission so cleanup cannot race work already accepted here.
	if err := n.gate.enter(); err != nil {
		return contract.InvocationResult{
			Err: err,
		}
	}
	defer n.gate.running.Done()
	return n.executeDownstream(ctx, arguments, false)
}

func (n *Node) enterReplay() error {
	return n.gate.enterReplay()
}

func (n *Node) replayResult(ctx context.Context, arguments []contract.Argument) contract.InvocationResult {
	defer n.gate.finishReplay()
	return n.executeDownstream(ctx, arguments, true)
}

func (n *Node) executeDownstream(
	ctx context.Context,
	arguments []contract.Argument,
	replay bool,
) contract.InvocationResult {
	// 3. Retain caller, target and current-owner cancellation even when Advice
	// supplies a derived Context. Replay also checks terminal cleanup failures.
	effective, release := controlledContext(ctx, n.call.input, n.input)
	defer release()
	if cause := cancellation(effective); cause != nil {
		return rejectedContinuation(n.call.signature, cause)
	}
	if replay {
		if err := n.call.replayGate(effective); err != nil {
			return contract.InvocationResult{
				Err: err,
			}
		}
	}
	continuation := n.next
	if replay {
		continuation = n.replay
	}
	// 4. Each downstream traversal gets detached argument slots. Referenced
	// business values intentionally keep their ordinary Go sharing semantics.
	return continuation(effective, slices.Clone(arguments))
}

func rejectedContinuation(signature contract.Signature, cause error) contract.InvocationResult {
	return contract.InvocationResult{
		Err: &contract.Error{
			Code:   contract.AdmissionRejected,
			Cause:  cause,
			Method: signature.Identity(),
		},
	}
}

func validateArgumentSlots(expected, actual []contract.Argument) error {
	if len(expected) != len(actual) {
		return &contract.Error{
			Code: contract.InvalidArgument,
		}
	}
	for index, argument := range actual {
		if !sameParameter(expected[index].Parameter(), argument.Parameter()) {
			return &contract.Error{
				Code: contract.InvalidArgument,
			}
		}
	}
	return nil
}

func sameParameter(left, right contract.Parameter) bool {
	return left.Index == right.Index &&
		left.Name == right.Name &&
		left.Variadic == right.Variadic &&
		sameType(left.Type, right.Type)
}

func sameType(left, right contract.TypeDescriptor) bool {
	return left.Kind() == right.Kind() &&
		left.Name() == right.Name() &&
		left.PackagePath() == right.PackagePath() &&
		left.String() == right.String()
}
