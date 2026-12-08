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

// +annotation:import:alias=self,path="github.com/longxi-go/ioc/examples/aop"
package main

import (
	"context"
	"strings"

	"github.com/longxi-go/gosr/pkg/aop"
)

// OrderAspect owns stable bindings. Per-call policy is carried by Context, and
// shared counters are concurrency-safe, application-owned example diagnostics.
// +at:ioc:Component
// +at:aop:Aspect:group=orders
type OrderAspect struct {
	// +at:ioc:Inject
	counts *InvocationCounts
}

// audited names a reusable metadata match; it never invokes business code.
// +at:aop:Pointcut="@annotation(self.Audited)"
func (*OrderAspect) audited() {}

// Authorize demonstrates a policy short circuit. An error return without Proceed
// rejects before normalization, observation or target execution. This sample's
// scenario policy is deterministic; Coffee demonstrates actual user permissions.
// +at:aop:Around:value="audited()",order=-200
func (*OrderAspect) Authorize(ctx context.Context, point aop.ProceedingJoinPoint) error {
	if selectedScenario(ctx) == deniedScenario {
		return errDenied
	}
	return point.Proceed(ctx)
}

// Normalize replaces only the downstream value parameter. It preserves ctx's
// invocation identity and ownership, while the caller's original id is unchanged.
// +at:aop:Around:value="audited()",order=-100
func (*OrderAspect) Normalize(ctx context.Context, point aop.TypedJoinPoint[GetFunc], id string) (string, int, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		id = defaultOrderID
	}
	return point.Next()(ctx, id)
}
