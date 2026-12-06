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
	"go/types"

	core "github.com/longxi-go/gosr/pkg/annotation"
	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
)

const (
	aopNativeContext          = "entryContext"
	aopNativeFailure          = "entryFailure"
	aopAnnotationAlias        = "gosrannotation"
	aopMetadataConstructor    = "NewMetadata"
	aopAnnotationReaderSuffix = "Annotation"
)

func (e *emitter) aopProxyMethods(model *packageModel, methods []*proxyMethod, prefix string) ([]aopMethodView, []string, error) {
	var functions []aopMethodView
	var declarations []string
	for i, method := range methods {
		function := aopMethodView{
			aopFunctionView: e.aopFunction(method.Method, i),
			Native:          method.Native,
			NativeEntry:     nativeEntryPrefix + method.Method.Name(),
			NeedsTuple:      method.Method.Type().(*types.Signature).Results().Len() > 1,
		}
		if method.Native {
			function.nativeEntry()
		}
		if prefix != "" && len(method.Annotations) > 0 {
			function.MetadataConstructor = e.use(core.PackagePath, aopAnnotationAlias) + aopMetadataConstructor
			materialized, err := model.Annotations.Materialize(sourceannotation.MaterializeOptions{
				Usages:       method.Annotations,
				PackagePath:  model.Path,
				ReaderPrefix: prefix + function.Field + aopAnnotationReaderSuffix,
				Imports:      e.imports,
			})
			if err != nil {
				return nil, nil, err
			}
			function.Records = materialized.Records
			declarations = append(declarations, materialized.Declarations...)
		}
		for _, iface := range method.Interfaces {
			function.InterfaceMetadata = append(function.InterfaceMetadata, aopDescriptor(iface))
		}
		for _, advice := range method.Advices {
			binding := e.aopBinding(function, advice)
			switch binding.Kind {
			case aopTypedBinding:
				function.HasTyped = true
			case aopReplayBinding:
				function.HasReplay = true
			}
			function.Bindings = append(function.Bindings, binding)
		}
		functions = append(functions, function)
	}
	return functions, declarations, nil
}

// Native handlers keep their declared signature. Only the generated boundary
// receives the additional Context and error channel used by common Around.
func (v *aopMethodView) nativeEntry() {
	v.InputContext = aopNativeContext
	v.Results = aopNativeFailure + goTypeSpace + errorTypeName
	v.ResultNames = aopNativeFailure
	v.ErrorResult = aopNativeFailure
	v.HasError = true
	v.ResultSlots = []aopResultView{
		{
			Name: aopNativeFailure,
			Type: errorTypeName,
		},
	}
}
