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
	"errors"
	"slices"

	contract "github.com/longxi-go/gosr/pkg/aop"
	engine "github.com/longxi-go/ioc/internal/aop"
)

// TargetFunc is the generated, statically typed boundary to one concrete method.
// It receives business arguments without the leading framework Context and
// returns non-error values separately from the required trailing error.
type TargetFunc func(context.Context, []contract.Argument) contract.InvocationResult

// Invoke enters the immutable advice chain under the target's actual owner.
// Generated target functions perform all source-to-target conversions with
// ordinary Go assignments; this dispatcher uses no runtime reflection.
func (c Chain) Invoke(
	ctx context.Context,
	arguments []contract.Argument,
	target TargetFunc,
) contract.InvocationResult {
	if ctx == nil || target == nil || c.registry == nil {
		return contract.InvocationResult{
			Err: &contract.Error{
				Code: contract.ProtocolMisuse,
			},
		}
	}
	if !c.signature.HasError() {
		return contract.InvocationResult{
			Err: &contract.Error{
				Code:   contract.InvalidSignature,
				Method: c.signature.Identity(),
			},
		}
	}
	if err := validateArguments(c.signature.Parameters(), arguments); err != nil {
		return contract.InvocationResult{
			Err: err,
		}
	}
	admission, err := c.registry.Admit(ctx)
	if err != nil {
		return contract.InvocationResult{
			Err: err,
		}
	}
	if admission.Context == nil || admission.Release == nil {
		return contract.InvocationResult{
			Err: invalidAdmission(admission.Release),
		}
	}
	call, err := engine.New(engine.Options{
		Context:   admission.Context,
		Signature: c.signature,
		Reporter:  c.reporter(),
	})
	if err != nil {
		return contract.InvocationResult{
			Err: errors.Join(err, engine.Cleanup(admissionCleanup(admission.Release))),
		}
	}
	// Owner protection outlives every advice node and its transferred resources.
	return call.ExecuteResult(func(ctx context.Context) contract.InvocationResult {
		return c.invokeAt(call, 0, ctx, slices.Clone(arguments), target)
	}, []contract.CleanupFunc{admissionCleanup(admission.Release)})
}

func (c Chain) invokeAt(
	call *engine.Invocation,
	index int,
	ctx context.Context,
	arguments []contract.Argument,
	target TargetFunc,
) contract.InvocationResult {
	if index == len(c.entries) {
		return validateResult(c.signature, target(ctx, arguments))
	}
	entry := c.entries[index]
	resource, err := entry.Resolve(ctx)
	if err != nil {
		return contract.InvocationResult{
			Err: errors.Join(err, cleanupOwned(call, resource.Cleanup)),
		}
	}
	interceptor, err := entry.Interceptor(resource.Value)
	if err != nil {
		return contract.InvocationResult{
			Err: errors.Join(err, cleanupOwned(call, resource.Cleanup)),
		}
	}
	continueChain := func(nextContext context.Context, nextArguments []contract.Argument) contract.InvocationResult {
		return c.invokeAt(call, index+1, nextContext, nextArguments, target)
	}
	node, err := call.Node(ctx, arguments, continueChain, continueChain)
	if err != nil {
		return contract.InvocationResult{
			Err: errors.Join(err, cleanupOwned(call, resource.Cleanup)),
		}
	}
	var invocation contract.FunctionInvocation = node
	if c.signature.HasContext() {
		invocation = replayInvocation{
			FunctionInvocation: node,
			node:               node,
		}
	}
	result := node.ExecuteResult(func() contract.InvocationResult {
		return interceptor.Invoke(invocation)
	}, resource.Cleanup)
	return validateResult(c.signature, result)
}

func cleanupOwned(call *engine.Invocation, cleanup contract.CleanupFunc) error {
	failure := engine.Cleanup(cleanup)
	if failure != nil {
		call.StopReplay(failure)
	}
	return failure
}

func validateArguments(expected []contract.Parameter, actual []contract.Argument) error {
	if len(expected) != len(actual) {
		return &contract.Error{
			Code: contract.InvalidArgument,
		}
	}
	for index, argument := range actual {
		if !sameParameter(expected[index], argument.Parameter()) {
			return &contract.Error{
				Code: contract.InvalidArgument,
			}
		}
	}
	return nil
}

func sameParameter(left, right contract.Parameter) bool {
	return left.Index == right.Index && left.Name == right.Name &&
		left.Variadic == right.Variadic &&
		left.Type.Kind() == right.Type.Kind() &&
		left.Type.Name() == right.Type.Name() &&
		left.Type.PackagePath() == right.Type.PackagePath() &&
		left.Type.String() == right.Type.String()
}

func validateResult(signature contract.Signature, result contract.InvocationResult) contract.InvocationResult {
	results := signature.Results()
	if !signature.HasError() {
		return invalidResult(signature, result.Err)
	}
	expected := len(results) - 1
	if result.Err != nil && len(result.Values) == 0 {
		return result
	}
	if len(result.Values) == expected {
		return result
	}
	return invalidResult(signature, result.Err)
}

func invalidResult(signature contract.Signature, cause error) contract.InvocationResult {
	return contract.InvocationResult{
		Err: &contract.Error{
			Code:   contract.InvalidResult,
			Cause:  cause,
			Method: signature.Identity(),
		},
	}
}

func (c Chain) reporter() contract.ReportFunc {
	if reporter, ok := c.registry.(DiagnosticReporter); ok {
		return reporter.Report
	}
	return ReportDiagnostic
}

type replayInvocation struct {
	contract.FunctionInvocation
	node *engine.Node
}

func (i replayInvocation) Replay(ctx context.Context, arguments []contract.Argument) contract.InvocationResult {
	return engine.Replay(i.node, ctx, arguments)
}
