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
	beforeAssemblyMethod = "BeforeAssembly"
	afterAssemblyMethod  = "AfterAssembly"
)

func assemblyProcessor(t types.Type) bool {
	methods := types.NewMethodSet(t)
	for _, name := range []string{beforeAssemblyMethod, afterAssemblyMethod} {
		selection := methods.Lookup(nil, name)
		if selection != nil && assemblyProcessorSignature(selection.Obj().Type().(*types.Signature)) {
			return true
		}
	}
	return false
}

// Infrastructure classification must match the public processor contract exactly.
// A similarly named business method must remain eligible for ordinary proxying.
func assemblyProcessorSignature(signature *types.Signature) bool {
	if signature.Variadic() || signature.Params().Len() != 2 || signature.Results().Len() != 1 {
		return false
	}
	if !leadingContext(signature) || !trailingError(signature) {
		return false
	}
	return isAOPType(signature.Params().At(1).Type(), assemblyTypeName)
}
