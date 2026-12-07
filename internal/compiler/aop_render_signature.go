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
	"fmt"
	"go/types"
	"strings"
)

const (
	aopBackgroundExpression    = "context.Background()"
	aopEffectiveArgument       = "effective"
	aopRuntimePackage          = runtimeModule + "/pkg/aop"
	aopRuntimeAlias            = "iocaop"
	aopContractsAlias          = "gosraop"
	aopTemplate                = "aop"
	aopParameterFormat         = "arg%d"
	aopResultFormat            = "result%d"
	aopFieldFormat             = "method%d"
	aopParameterMetadataFormat = "{Index: %d, Name: %q, Type: %s, Variadic: %t}"
	aopArgumentMetadataFormat  = "{Parameter: parameters[%d], Value: arg%d}"
)

func (e *emitter) aopFunction(method *types.Func, index int) aopFunctionView {
	signature := method.Type().(*types.Signature)
	view := aopFunctionView{
		Name:         method.Name(),
		Field:        fmt.Sprintf(aopFieldFormat, index),
		InputContext: aopBackgroundExpression,
	}
	e.aopParameters(signature, &view)
	e.aopResults(signature, &view)
	view.Parameters = strings.Join(view.ParameterList, goArgumentSeparator)
	view.Arguments = strings.Join(view.ArgumentList, goArgumentSeparator)
	view.Function = goFunctionOpen + view.Parameters + goCallClose
	if view.Results != "" {
		view.Function += goCallOpen + view.Results + goCallClose
	}
	return view
}

func (e *emitter) aopParameters(signature *types.Signature, view *aopFunctionView) {
	var effective, entry []string
	for i := 0; i < signature.Params().Len(); i++ {
		parameter := signature.Params().At(i)
		name := fmt.Sprintf(aopParameterFormat, i)
		typeName := e.typ(parameter.Type())
		variadic := signature.Variadic() && i == signature.Params().Len()-1
		argument := name
		if variadic {
			// Go represents a variadic parameter as a slice in go/types, but
			// declaration and forwarding sites require ...T and arg... respectively.
			// Keep that distinction instead of losing variadicness in type strings.
			typeName = goVariadic + e.typ(parameter.Type().Underlying().(*types.Slice).Elem())
			argument += goVariadic
		}
		view.ParameterList = append(view.ParameterList, name+goTypeSpace+typeName)
		view.ArgumentList = append(view.ArgumentList, argument)
		if i == 0 && isContext(parameter.Type()) {
			// Replace only the leading framework Context with the admitted one.
			// Additional Context-typed arguments are ordinary business parameters
			// and must retain the values explicitly supplied by the caller/Advice.
			view.HasContext = true
			view.InputContext = name
			effective = append(effective, aopEffectiveArgument)
			entry = append(entry, aopExecutionArgument)
		} else {
			effective = append(effective, argument)
			entry = append(entry, argument)
		}
		view.ParameterMetadata = append(view.ParameterMetadata, fmt.Sprintf(aopParameterMetadataFormat,
			i, parameter.Name(), aopDescriptor(parameter.Type()), variadic))
		view.ArgumentsMetadata = append(view.ArgumentsMetadata, fmt.Sprintf(aopArgumentMetadataFormat, i, i))
	}
	view.EffectiveArguments = strings.Join(effective, goArgumentSeparator)
	view.EntryArguments = strings.Join(entry, goArgumentSeparator)
}

func (e *emitter) aopResults(signature *types.Signature, view *aopFunctionView) {
	var results, names []string
	for i := 0; i < signature.Results().Len(); i++ {
		result := signature.Results().At(i)
		name := fmt.Sprintf(aopResultFormat, i)
		typeName := e.typ(result.Type())
		results = append(results, name+goTypeSpace+typeName)
		names = append(names, name)
		view.ResultSlots = append(view.ResultSlots, aopResultView{
			Name: name,
			Type: typeName,
		})
		view.ResultMetadata = append(view.ResultMetadata, aopDescriptor(result.Type()))
		if i == signature.Results().Len()-1 && standardError(result.Type()) {
			// Only the final standard error is the framework failure channel.
			// Other error-typed slots remain business results and are never silently
			// consumed by admission, Retry or cleanup error propagation.
			view.HasError = true
			view.ErrorResult = name
		}
	}
	view.Results = strings.Join(results, goArgumentSeparator)
	view.ResultNames = strings.Join(names, goArgumentSeparator)
}
