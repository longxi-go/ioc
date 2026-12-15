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

	contract "github.com/longxi-go/gosr/pkg/aop"
)

// Resource transfers only cleanup explicitly owned by this advice resolution.
// Shared singleton and request instances have no per-entry cleanup callback.
type Resource struct {
	Value   any
	Cleanup contract.CleanupFunc
}

// InterceptorAdapter turns the resolved Bean value into the Gosr invocation
// contract. Generated adapters capture a statically checked advice method;
// direct FunctionInterceptor Beans can use the identity adapter.
type InterceptorAdapter func(any) (contract.FunctionInterceptor, error)

// Registry resolves statically identified Aspect definitions. Active distinguishes
// an excluded conditional definition from a failed active advice construction.
type Registry interface {
	Host
	// Active tests the canonical BeanDefinition ID after conditional selection.
	Active(string) bool
	// Resolve uses the admitted Context to acquire that definition. Any returned
	// Cleanup transfers per-entry ownership; shared Scope resources stay owned
	// by the container rather than the current Advice invocation.
	Resolve(context.Context, string) (Resource, error)
}

// Binding fixes identity and ordering independently of short-lived instances.
// ID is the Aspect BeanDefinition identity followed by its advice method name.
type Binding struct {
	ID, Bean, Group string
	Order           *int
	Singleton       bool
	Adapt           InterceptorAdapter
}

// ProxyFactory creates an interface boundary after the original target's Init.
// The container keeps the original target for its remaining lifecycle callbacks.
// Its arguments are the construction Context, initialized raw target and that
// allocation's Registry. The returned proxy must preserve its published contracts.
type ProxyFactory = func(context.Context, any, Registry) (any, error)
