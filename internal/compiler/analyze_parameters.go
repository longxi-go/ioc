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
	"errors"
	"fmt"
	"go/token"
	"go/types"
)

const (
	blankIdentifier                                = "_"
	contextParameterCannotHaveAnIoCSelectorMessage = "context parameter cannot have an IoC selector"
	duplicateParamBindingFormat                    = "duplicate param binding %s"
	paramRequiresAnExistingNamedParameterMessage   = "param requires an existing named parameter"
	paramSelectorNamesAnUnknownParameterMessage    = "param selector names an unknown parameter"
	paramSelectorRequiresANameOrQualifiersMessage  = "param selector requires a name or qualifiers"
)

type parameterAnalysis struct {
	signature *types.Signature
	markers   annotation
	position  token.Pos
}

func (analysis *packageAnalysis) parameters(r *recipe, input parameterAnalysis) error {
	pkg, sig, a, pos := analysis.pkg, input.signature, input.markers, input.position
	// 1. Index selectors by declared parameter name before consuming arguments.
	// Duplicate selectors are errors even if their values happen to agree.
	bindings := map[string]parameterMarker{}
	for _, binding := range a.parameters {
		if binding.Parameter == "" || binding.Parameter == blankIdentifier {
			return at(pkg, pos, errors.New(paramRequiresAnExistingNamedParameterMessage))
		}
		if _, exists := bindings[binding.Parameter]; exists {
			return at(pkg, pos, fmt.Errorf(duplicateParamBindingFormat, binding.Parameter))
		}
		bindings[binding.Parameter] = binding
	}
	// 2. Preserve constructor argument order. Context belongs to the operation,
	// so it bypasses Bean lookup and cannot carry a selector.
	for param := range sig.Params().Variables() {
		selectors := annotation{}
		if binding, exists := bindings[param.Name()]; exists {
			if isContext(param.Type()) {
				return at(pkg, param.Pos(), errors.New(contextParameterCannotHaveAnIoCSelectorMessage))
			}
			if binding.Name != "" {
				selectors.name = binding.Name
			}
			selectors.qualifiers = append(selectors.qualifiers, binding.Qualifiers...)
			if binding.Name == "" && len(binding.Qualifiers) == 0 {
				return at(pkg, param.Pos(), errors.New(paramSelectorRequiresANameOrQualifiersMessage))
			}
			delete(bindings, param.Name())
		}
		if err := r.addArg(param.Type(), "", selectors, source(pkg, param.Pos())); err != nil {
			return at(pkg, param.Pos(), err)
		}
	}
	// 3. Unconsumed bindings name absent parameters; reject them rather than
	// silently dropping a selector after a constructor signature changes.
	if len(bindings) > 0 {
		return at(pkg, pos, errors.New(paramSelectorNamesAnUnknownParameterMessage))
	}
	return nil
}
