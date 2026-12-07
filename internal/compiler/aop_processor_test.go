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

import (
	"go/token"
	"go/types"
	"testing"
)

func TestAssemblyProcessorRequiresExactContract(t *testing.T) {
	contextPackage := types.NewPackage("context", "context")
	contextName := types.NewTypeName(token.NoPos, contextPackage, "Context", nil)
	contextInterface := types.NewInterfaceType(nil, nil).Complete()
	contextType := types.NewNamed(contextName, contextInterface, nil)
	aopPackage := types.NewPackage(joinPointPackage, "aop")
	assemblyName := types.NewTypeName(token.NoPos, aopPackage, assemblyTypeName, nil)
	assembly := types.NewNamed(assemblyName, types.NewStruct(nil, nil), nil)
	aliasName := types.NewTypeName(token.NoPos, aopPackage, "Plan", nil)
	assemblyAlias := types.NewAlias(aliasName, assembly)
	errorType := types.Universe.Lookup("error").Type()
	text := types.Typ[types.String]
	for _, test := range []struct {
		name       string
		parameters []types.Type
		results    []types.Type
		variadic   bool
		want       bool
	}{
		{
			name:       "context and assembly returning error",
			parameters: []types.Type{contextType, assembly},
			results:    []types.Type{errorType},
			want:       true,
		},
		{
			name:       "aliases preserve the processor contract",
			parameters: []types.Type{contextType, assemblyAlias},
			results:    []types.Type{errorType},
			want:       true,
		},
		{
			name: "no parameters or results",
		},
		{
			name:       "missing assembly",
			parameters: []types.Type{contextType},
			results:    []types.Type{errorType},
		},
		{
			name:       "additional business input",
			parameters: []types.Type{contextType, assembly, text},
			results:    []types.Type{errorType},
		},
		{
			name:       "reversed inputs",
			parameters: []types.Type{assembly, contextType},
			results:    []types.Type{errorType},
		},
		{
			name:       "similarly placed business argument",
			parameters: []types.Type{contextType, text},
			results:    []types.Type{errorType},
		},
		{
			name:       "missing error result",
			parameters: []types.Type{contextType, assembly},
		},
		{
			name:       "business result instead of error",
			parameters: []types.Type{contextType, assembly},
			results:    []types.Type{text},
		},
		{
			name:       "additional business result",
			parameters: []types.Type{contextType, assembly},
			results:    []types.Type{text, errorType},
		},
		{
			name:       "variadic assembly values",
			parameters: []types.Type{contextType, types.NewSlice(assembly)},
			results:    []types.Type{errorType},
			variadic:   true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			signature := processorTestSignature(test.parameters, test.results, test.variadic)
			if got := assemblyProcessorSignature(signature); got != test.want {
				t.Fatalf("processor classification of %s = %v, want %v", signature, got, test.want)
			}
		})
	}
}

func processorTestSignature(parameters, results []types.Type, variadic bool) *types.Signature {
	return types.NewSignatureType(nil, nil, nil,
		processorTestTuple(parameters), processorTestTuple(results), variadic)
}

func processorTestTuple(typesList []types.Type) *types.Tuple {
	values := make([]*types.Var, 0, len(typesList))
	for _, typ := range typesList {
		values = append(values, types.NewVar(token.NoPos, nil, "", typ))
	}
	return types.NewTuple(values...)
}
