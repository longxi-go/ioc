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
package aspect

import (
	"github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/gosr/pkg/web"
	"github.com/longxi-go/ioc/examples/coffee/internal/access"
	"github.com/longxi-go/ioc/examples/coffee/internal/security"
)

// Authentication verifies credentials before a native Controller decodes input.
// +at:aop:Aspect
type Authentication struct {
	verifier security.Verifier
}

// NewAuthentication binds the selected verifier once; authentication remains
// replaceable through an ordinary interface Bean, not a Gin middleware registry.
// +at:ioc:Bean
func NewAuthentication(verifier security.Verifier) *Authentication {
	return &Authentication{
		verifier: verifier,
	}
}

// Invoke may short-circuit a protected HTTP entry without writing a response.
// The adapter applies its ErrorHandler only after the generated chain unwinds.
// +at:aop:Around:value="@annotation(policy.Authenticated)",order=-200
func (a *Authentication) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	ctx := invocation.Context()
	exchange := web.Lookup(ctx)
	if !exchange.IsSome() {
		access.Fail(ctx, access.Unauthenticated)
		return aop.InvocationResult{
			Err: security.ErrUnauthenticated,
		}
	}
	principal, err := security.AuthenticateRequest(ctx, exchange.Unwrap().Request(), a.verifier)
	if err != nil {
		access.Fail(ctx, access.Unauthenticated)
		return aop.InvocationResult{
			Err: err,
		}
	}
	access.Actor(ctx, principal.ActorID())
	// Derivation preserves the framework invocation identity and request owner;
	// generated native entry bridges forward this effective Context to Service.
	return invocation.ProceedWith(security.WithPrincipal(ctx, principal), invocation.Arguments())
}
