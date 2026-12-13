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
	aopRuntimePackage          = runtimeModule + "/pkg/aop"
	aopRuntimeAlias            = "iocaop"
	aopContractsAlias          = "gosraop"
	aopTemplate                = "aop"
	aopParameterFormat         = "arg%d"
	aopResultFormat            = "result%d"
	aopFieldFormat             = "method%d"
	aopParameterMetadataFormat = "{Index: %d, Name: %q, Type: %s, Variadic: %t}"
	aopArgumentMetadataFormat  = "gosraop.NewArgument(parameters[%d], gosraop.ValueOf(arg%d))"
	aopTargetArgumentFormat    = "targetArg%d"
)

func (e *emitter) aopFunction(method *types.Func, index int, origins []types.Type) aopFunctionView {
	signature := method.Type().(*types.Signature)
	view := aopFunctionView{
		Name:         method.Name(),
		Field:        fmt.Sprintf(aopFieldFormat, index),
		InputContext: aopBackgroundExpression,
	}
	e.aopParameters(signature, &view)
	e.aopArgumentSources(signature, origins, &view)
	e.aopResults(signature, &view)
	view.Parameters = strings.Join(view.ParameterList, goArgumentSeparator)
	view.Arguments = strings.Join(view.ArgumentList, goArgumentSeparator)
	view.Function = goFunctionOpen + view.Parameters + goCallClose
	if view.Results != "" {
		view.Function += goCallOpen + view.Results + goCallClose
	}
	return view
}

func (e *emitter) aopArgumentSources(signature *types.Signature, origins []types.Type, view *aopFunctionView) {
	businessIndex := 0
	for index := 0; index < signature.Params().Len(); index++ {
		parameter := signature.Params().At(index)
		if index == 0 && isContext(parameter.Type()) {
			continue
		}
		argument := &view.BusinessArguments[businessIndex]
		businessIndex++
		appendSource := func(source types.Type) {
			if !types.AssignableTo(source, parameter.Type()) {
				return
			}
			description, err := describeType(source)
			if err != nil || !accessibleFrom(e.local, description) {
				return
			}
			typeName := e.typ(source)
			for _, existing := range argument.Sources {
				if existing.Type == typeName {
					return
				}
			}
			argument.Sources = append(argument.Sources, aopSourceView{
				Type:     typeName,
				Variable: fmt.Sprintf("sourceArg%d_%d", argument.Index, len(argument.Sources)),
			})
		}
		// The original declaration type is always an origin for caller input.
		// Other typed ValueOf origins support statically assignable interceptor
		// replacements while excluding dynamic-type guesses such as Reader→Closer.
		appendSource(parameter.Type())
		for _, origin := range origins {
			appendSource(origin)
		}
	}
}

func (e *emitter) aopParameters(signature *types.Signature, view *aopFunctionView) {
	var target []string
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
			target = append(target, aopExecutionArgument)
		} else {
			targetName := fmt.Sprintf(aopTargetArgumentFormat, len(view.BusinessArguments))
			target = append(target, targetArgumentName(targetName, variadic))
		}
		if i == 0 && isContext(parameter.Type()) {
			continue
		}
		argumentIndex := len(view.ArgumentsMetadata)
		targetName := fmt.Sprintf(aopTargetArgumentFormat, argumentIndex)
		view.ParameterMetadata = append(view.ParameterMetadata, fmt.Sprintf(aopParameterMetadataFormat,
			argumentIndex, parameter.Name(), aopDescriptor(parameter.Type()), variadic))
		view.ArgumentsMetadata = append(view.ArgumentsMetadata, fmt.Sprintf(aopArgumentMetadataFormat, argumentIndex, i))
		view.BusinessArguments = append(view.BusinessArguments, aopArgumentView{
			Index:       argumentIndex,
			SourceIndex: i,
			Name:        name,
			TargetName:  targetName,
			Type:        e.typ(parameter.Type()),
			Call:        targetArgumentName(targetName, variadic),
		})
	}
	view.TargetArguments = strings.Join(target, goArgumentSeparator)
}

func targetArgumentName(name string, variadic bool) string {
	if variadic {
		return name + goVariadic
	}
	return name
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
		if i != signature.Results().Len()-1 || !standardError(result.Type()) {
			view.ResultValues = append(view.ResultValues, aopResultView{
				Name: name,
				Type: typeName,
			})
		}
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
