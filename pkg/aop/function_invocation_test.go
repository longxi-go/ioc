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

package aop_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/pkg/aop"
)

const (
	methodIdentityBean = "orders"
	methodIdentityName = "Find"
)

func TestChainInvokeUsesOneInterceptorContractAndProceedWith(t *testing.T) {
	host := &invocationHost{}
	interceptor := interceptorFunc(func(invocation contract.FunctionInvocation) contract.InvocationResult {
		arguments := invocation.Arguments()
		value, err := contract.ValueAs[string](arguments[0].Value())
		if err != nil {
			return contract.InvocationResult{
				Err: err,
			}
		}
		arguments[0] = arguments[0].WithValue(contract.ValueOf(value + "-normalized"))
		return invocation.ProceedWith(invocation.Context(), arguments)
	})
	chain, err := aop.AssembleMethod(context.Background(), host, methodSignature(t, true), []aop.Binding{
		{
			ID:        "orders.Normalize",
			Bean:      "normalize",
			Singleton: true,
			Adapt: func(any) (contract.FunctionInterceptor, error) {
				return interceptor, nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	arguments := []contract.Argument{
		contract.NewArgument(methodParameter(t, 0, "id"), contract.ValueOf("coffee")),
	}
	result := chain.Invoke(context.Background(), arguments, func(_ context.Context, arguments []contract.Argument) contract.InvocationResult {
		value, err := contract.ValueAs[string](arguments[0].Value())
		if err != nil {
			return contract.InvocationResult{
				Err: err,
			}
		}
		return contract.InvocationResult{
			Values: []contract.Value{contract.ValueOf(value)},
		}
	})
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if len(result.Values) != 1 {
		t.Fatalf("result value count = %d, want 1", len(result.Values))
	}
	value, err := contract.ValueAs[string](result.Values[0])
	if err != nil || value != "coffee-normalized" {
		t.Fatalf("result = %q, %v; want normalized value", value, err)
	}
}

func TestChainInvokeAllowsAroundShortCircuit(t *testing.T) {
	host := &invocationHost{}
	denied := errors.New("request denied")
	chain, err := aop.AssembleMethod(context.Background(), host, methodSignature(t, false), []aop.Binding{
		{
			ID:        "orders.Authorize",
			Bean:      "authorize",
			Singleton: true,
			Adapt: func(any) (contract.FunctionInterceptor, error) {
				return interceptorFunc(func(contract.FunctionInvocation) contract.InvocationResult {
					return contract.InvocationResult{
						Err: denied,
					}
				}), nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	targetCalls := 0
	result := chain.Invoke(context.Background(), []contract.Argument{
		contract.NewArgument(methodParameter(t, 0, "id"), contract.ValueOf("coffee")),
	}, func(context.Context, []contract.Argument) contract.InvocationResult {
		targetCalls++
		return contract.InvocationResult{
			Values: []contract.Value{contract.ValueOf("unexpected")},
		}
	})
	if !errors.Is(result.Err, denied) || len(result.Values) != 0 || targetCalls != 0 {
		t.Fatalf("short circuit result = %+v, target calls = %d", result, targetCalls)
	}
}

func TestChainInvokeRejectsSecondProceed(t *testing.T) {
	host := &invocationHost{}
	var secondErr error
	chain, err := aop.AssembleMethod(context.Background(), host, methodSignature(t, false), []aop.Binding{
		{
			ID:        "orders.Twice",
			Bean:      "twice",
			Singleton: true,
			Adapt: func(any) (contract.FunctionInterceptor, error) {
				return interceptorFunc(func(invocation contract.FunctionInvocation) contract.InvocationResult {
					invocation.Proceed()
					result := invocation.Proceed()
					secondErr = result.Err
					return result
				}), nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	targetCalls := 0
	result := chain.Invoke(context.Background(), []contract.Argument{
		contract.NewArgument(methodParameter(t, 0, "id"), contract.ValueOf("coffee")),
	}, func(context.Context, []contract.Argument) contract.InvocationResult {
		targetCalls++
		return contract.InvocationResult{
			Values: []contract.Value{contract.ValueOf("coffee")},
		}
	})
	if !errors.Is(secondErr, &contract.Error{
		Code: contract.ProtocolMisuse,
	}) ||
		!errors.Is(result.Err, &contract.Error{
			Code: contract.ProtocolMisuse,
		}) || targetCalls != 1 {
		t.Fatalf("second Proceed error = %v, result = %+v, target calls = %d",
			secondErr, result, targetCalls)
	}
}

func TestChainInvokeReturnsErrorForLateProceed(t *testing.T) {
	host := &invocationHost{}
	var retained contract.FunctionInvocation
	chain, err := aop.AssembleMethod(context.Background(), host, methodSignature(t, false), []aop.Binding{
		{
			ID:        "orders.Retain",
			Bean:      "retain",
			Singleton: true,
			Adapt: func(any) (contract.FunctionInterceptor, error) {
				return interceptorFunc(func(invocation contract.FunctionInvocation) contract.InvocationResult {
					retained = invocation
					return invocation.Proceed()
				}), nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := chain.Invoke(context.Background(), []contract.Argument{
		contract.NewArgument(methodParameter(t, 0, "id"), contract.ValueOf("coffee")),
	}, func(context.Context, []contract.Argument) contract.InvocationResult {
		return contract.InvocationResult{
			Values: []contract.Value{contract.ValueOf("coffee")},
		}
	})
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	late := retained.Proceed()
	if !errors.Is(late.Err, &contract.Error{
		Code: contract.ProtocolMisuse,
	}) {
		t.Fatalf("late Proceed error = %v, want ProtocolMisuse", late.Err)
	}
}

func TestChainInvokeReturnsErrorForConcurrentProceed(t *testing.T) {
	host := &invocationHost{}
	targetEntered := make(chan struct{})
	releaseTarget := make(chan struct{})
	var concurrentErr error
	chain, err := aop.AssembleMethod(context.Background(), host, methodSignature(t, false), []aop.Binding{
		{
			ID:        "orders.Concurrent",
			Bean:      "concurrent",
			Singleton: true,
			Adapt: func(any) (contract.FunctionInterceptor, error) {
				return interceptorFunc(func(invocation contract.FunctionInvocation) contract.InvocationResult {
					first := make(chan contract.InvocationResult, 1)
					go func() {
						first <- invocation.Proceed()
					}()
					<-targetEntered
					second := invocation.Proceed()
					concurrentErr = second.Err
					close(releaseTarget)
					if result := <-first; result.Err != nil {
						return result
					}
					return second
				}), nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var targetCalls atomic.Int32
	result := chain.Invoke(context.Background(), []contract.Argument{
		contract.NewArgument(methodParameter(t, 0, "id"), contract.ValueOf("coffee")),
	}, func(context.Context, []contract.Argument) contract.InvocationResult {
		if targetCalls.Add(1) == 1 {
			close(targetEntered)
		}
		<-releaseTarget
		return contract.InvocationResult{
			Values: []contract.Value{contract.ValueOf("coffee")},
		}
	})
	if !errors.Is(concurrentErr, &contract.Error{
		Code: contract.ProtocolMisuse,
	}) ||
		!errors.Is(result.Err, &contract.Error{
			Code: contract.ProtocolMisuse,
		}) || targetCalls.Load() != 1 {
		t.Fatalf("concurrent Proceed error = %v, result = %+v, target calls = %d",
			concurrentErr, result, targetCalls.Load())
	}
}

func TestChainInvokePreservesPartialResultsWithError(t *testing.T) {
	host := &invocationHost{}
	businessErr := errors.New("lookup failed")
	chain, err := aop.AssembleMethod(context.Background(), host, methodSignature(t, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	result := chain.Invoke(context.Background(), []contract.Argument{
		contract.NewArgument(methodParameter(t, 0, "id"), contract.ValueOf("coffee")),
	}, func(context.Context, []contract.Argument) contract.InvocationResult {
		return contract.InvocationResult{
			Values: []contract.Value{contract.ValueOf("partial")},
			Err:    businessErr,
		}
	})
	if !errors.Is(result.Err, businessErr) || len(result.Values) != 1 {
		t.Fatalf("partial result = %+v", result)
	}
	value, err := contract.ValueAs[string](result.Values[0])
	if err != nil || value != "partial" {
		t.Fatalf("partial value = %q, %v", value, err)
	}
}

func TestChainInvokeReturnsReleasePanicAsCleanupError(t *testing.T) {
	releasePanic := errors.New("owner release failed")
	host := &invocationHost{
		admissionHost: admissionHost{
			release: func() {
				panic(releasePanic)
			},
		},
	}
	chain, err := aop.AssembleMethod(context.Background(), host, methodSignature(t, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	result := chain.Invoke(context.Background(), []contract.Argument{
		contract.NewArgument(methodParameter(t, 0, "id"), contract.ValueOf("coffee")),
	}, func(context.Context, []contract.Argument) contract.InvocationResult {
		return contract.InvocationResult{
			Values: []contract.Value{contract.ValueOf("coffee")},
		}
	})
	if !errors.Is(result.Err, &contract.Error{
		Code: contract.CleanupFailed,
	}) || !errors.Is(result.Err, releasePanic) {
		t.Fatalf("release panic result = %+v, want CleanupFailed wrapping the cause", result)
	}
}

type interceptorFunc func(contract.FunctionInvocation) contract.InvocationResult

func (f interceptorFunc) Invoke(invocation contract.FunctionInvocation) contract.InvocationResult {
	return f(invocation)
}

type invocationHost struct {
	admissionHost
}

func (*invocationHost) Active(string) bool {
	return true
}

func (*invocationHost) Resolve(context.Context, string) (aop.Resource, error) {
	return aop.Resource{
		Value: struct{}{},
	}, nil
}

func methodSignature(t *testing.T, hasContext bool) contract.Signature {
	t.Helper()
	parameters := []contract.Parameter{methodParameter(t, 0, "id")}
	signature, err := contract.NewFunctionSignature(contract.FunctionSignatureDefinition{
		Identity: contract.MethodIdentity{
			BeanID: methodIdentityBean,
			Name:   methodIdentityName,
		},
		HasContext: hasContext,
		Parameters: parameters,
		Results: []contract.TypeDescriptor{
			methodType(t, contract.StringKind, "", "", "string"),
			methodType(t, contract.InterfaceKind, "error", "", "error"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return signature
}

func methodParameter(t *testing.T, index int, name string) contract.Parameter {
	t.Helper()
	return contract.Parameter{
		Index: index,
		Name:  name,
		Type:  methodType(t, contract.StringKind, "", "", "string"),
	}
}

func methodType(t *testing.T, kind contract.TypeKind, name, packagePath, display string) contract.TypeDescriptor {
	t.Helper()
	typeDescriptor, err := contract.NewType(contract.TypeDefinition{
		Kind:        kind,
		Name:        name,
		PackagePath: packagePath,
		Display:     display,
	})
	if err != nil {
		t.Fatal(err)
	}
	return typeDescriptor
}
