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

// Authorization protects use cases independently of HTTP entry authentication.
// +at:ioc:Component
// +at:aop:Aspect
type Authorization struct{}

// Authorize reads generated annotation attributes rather than inspecting values
// with reflection. Missing metadata fails closed; this method never fabricates
// a business success tuple after rejecting downstream execution.
// +at:aop:Around:value="@annotation(policy.RequiresPermission)",order=-100
func (*Authorization) Authorize(ctx context.Context, point aop.ProceedingJoinPoint) error {
	requirement := point.Signature().Lookup[policy.RequiresPermission]()
	if !requirement.IsSome() {
		return reject(ctx, security.ErrForbidden)
	}
	if err := security.Require(ctx, security.Permission(requirement.Unwrap().Value)); err != nil {
		return reject(ctx, err)
	}
	return point.Proceed(ctx)
}

// Transition receives the exact model.Change value. Cancellation and permission
// failures return before any repository write or committed-order event occurs.
// +at:aop:Around:value="execution(orders.Orders.Transition)",order=-100
func (*Authorization) Transition(ctx context.Context, point aop.TypedJoinPoint[model.TransitionFunc], change model.Change) (model.Order, error) {
	permission := transitionPermission(change.To)
	if err := security.Require(ctx, permission); err != nil {
		return model.Order{}, reject(ctx, err)
	}
	return point.Next()(ctx, change)
}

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
