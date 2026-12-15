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

// +annotation:import:alias=policy,path="github.com/longxi-go/ioc/examples/coffee/internal/policy"
// +annotation:import:alias=orders,path="github.com/longxi-go/ioc/examples/coffee/internal/model"
package aspect

import (
	"context"
	"errors"

	"github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/examples/coffee/internal/access"
	"github.com/longxi-go/ioc/examples/coffee/internal/model"
	"github.com/longxi-go/ioc/examples/coffee/internal/policy"
	"github.com/longxi-go/ioc/examples/coffee/internal/security"
)

// PermissionAuthorization protects use cases through generated annotation data.
// +at:ioc:Component
// +at:aop:Aspect
type PermissionAuthorization struct{}

// Invoke reads the generated permission requirement and denies before the target
// executes. Missing metadata fails closed rather than inventing a permission.
// +at:aop:Around:value="@annotation(policy.RequiresPermission)",order=-100
func (*PermissionAuthorization) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	requirement := aop.Lookup[policy.RequiresPermission](invocation.Signature())
	if !requirement.IsSome() {
		return aop.InvocationResult{
			Err: reject(invocation.Context(), security.ErrForbidden),
		}
	}
	if err := security.Require(invocation.Context(), security.Permission(requirement.Unwrap().Value)); err != nil {
		return aop.InvocationResult{
			Err: reject(invocation.Context(), err),
		}
	}

	return invocation.Proceed()
}

// TransitionAuthorization applies a business-state permission to one operation.
// +at:ioc:Component
// +at:aop:Aspect
type TransitionAuthorization struct{}

// Invoke checks the typed Change argument before the repository can mutate state.
// Cancellation or denial leaves both storage and committed-order events untouched.
// +at:aop:Around:value="execution(orders.Orders.Transition)",order=-100
func (*TransitionAuthorization) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	arguments := invocation.Arguments()
	if len(arguments) != transitionArgumentCount {
		return aop.InvocationResult{
			Err: &aop.Error{
				Code: aop.InvalidArgument,
			},
		}
	}
	change, err := aop.ValueAs[model.Change](arguments[0].Value())
	if err != nil {
		return aop.InvocationResult{
			Err: err,
		}
	}
	if err := security.Require(invocation.Context(), transitionPermission(change.To)); err != nil {
		return aop.InvocationResult{
			Err: reject(invocation.Context(), err),
		}
	}

	return invocation.ProceedWith(invocation.Context(), arguments)
}

const transitionArgumentCount = 1

func transitionPermission(target model.Status) security.Permission {
	switch target {
	case model.Preparing:
		return security.PrepareOrders
	case model.Ready:
		return security.ReadyOrders
	case model.Collected:
		return security.CollectOrders
	case model.Cancelled:
		return security.CancelOrders
	default:
		// An unknown transition must not accidentally inherit read/write permission.
		return ""
	}
}

func reject(ctx context.Context, err error) error {
	if errors.Is(err, security.ErrUnauthenticated) {
		access.Fail(ctx, access.Unauthenticated)
	} else {
		access.Fail(ctx, access.Forbidden)
	}
	return err
}
