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
	"github.com/longxi-go/ioc/examples/coffee/internal/access"
)

// RequestLog supplies static operation attribution while the HTTP owner supplies
// status, elapsed time and request ID after response handling has completed.
// +at:ioc:Component
// +at:aop:Aspect
type RequestLog struct{}

// Invoke surrounds authentication so rejected requests still identify their entry.
// It never logs Args, headers or error strings, which may contain credentials.
// +at:aop:Around:value="@annotation(policy.RequestLogged)",order=-300
func (*RequestLog) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	access.Operation(invocation.Context(), invocation.Signature().Identity().BeanID+"."+invocation.Signature().Name())
	return invocation.Proceed()
}
