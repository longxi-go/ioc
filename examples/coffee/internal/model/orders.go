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
package model

import "context"

// Orders is the managed use-case boundary, independent of its implementation.
// IoC publishes this interface through its authorization proxy. Callers supply
// ctx carrying a verified Principal; mutations also need the managed Request
// scope and operation ID. Directly constructing Service bypasses that proxy.
type Orders interface {
	// Create validates details and persists one new order before publishing its
	// committed fact. Rejected permissions do not enter persistence or listeners.
	// +at:custom:policy.RequiresPermission="orders:create"
	Create(context.Context, Details) (Order, error)
	// Get reads a positive order ID; an authorized caller still receives the
	// ordinary not-found error when the order is absent.
	// +at:custom:policy.RequiresPermission="orders:read"
	Get(context.Context, int64) (Order, error)
	// List requires an explicitly bounded Query and returns a count and page
	// from one repository snapshot. A zero limit is invalid.
	// +at:custom:policy.RequiresPermission="orders:read"
	List(context.Context, Query) (Page, error)
	// Update uses Edit.Version as an optimistic concurrency token. Only orders
	// still awaiting preparation permit changes to their details.
	// +at:custom:policy.RequiresPermission="orders:edit"
	Update(context.Context, Edit) (Order, error)
	// Transition has a typed authorization binding because the requested state
	// determines permission; it is not decided by a dynamic Pointcut expression.
	Transition(context.Context, Change) (Order, error)
	// Delete requires the current version and a cancelled order. Authorization
	// cannot make another workflow state deletable.
	// +at:custom:policy.RequiresPermission="orders:delete"
	Delete(context.Context, Mutation) (Order, error)
}

// TransitionFunc retains the whole workflow signature for typed Advice.
type TransitionFunc = func(context.Context, Change) (Order, error)
