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

package compiler

import "go/types"

const (
	functionInterceptorParameterCount = 1
	functionInterceptorResultCount    = 1
)

// compatibleAdvice requires the common non-generic SPI signature. A target's
// business parameters and return tuple are carried by FunctionInvocation Values.
func compatibleAdvice(advice, _ *types.Func) bool {
	return advice.Name() == interceptorMethodName && functionInterceptorSignature(advice.Type().(*types.Signature))
}

const interceptorMethodName = "Invoke"

func functionInterceptorSignature(signature *types.Signature) bool {
	if signature.Variadic() || signature.TypeParams().Len() != 0 ||
		signature.Params().Len() != functionInterceptorParameterCount ||
		signature.Results().Len() != functionInterceptorResultCount {
		return false
	}
	return isAOPType(signature.Params().At(0).Type(), functionInvocationType) &&
		isAOPType(signature.Results().At(0).Type(), invocationResultType)
}
