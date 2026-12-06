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

import "strconv"

const (
	aopVariantSuffix = "Variant"
	aopErrorsPackage = "errors"
)

func (e *emitter) aopProxy(model *packageModel, recipe *recipe) (aopProxyView, error) {
	view := aopProxyView{
		Name:   recipe.Proxy.Name,
		Target: e.typ(recipe.Result),
		Bean:   recipe.Definition.ID,
	}
	if recipe.Proxy.TargetOverride != nil {
		view.Target = e.typ(recipe.Proxy.TargetOverride)
	}
	var err error
	view.Methods, _, err = e.aopProxyMethods(model, recipe.Proxy.Methods, "")
	if err != nil {
		return aopProxyView{}, err
	}
	for index, variant := range recipe.Proxy.Variants {
		prefix := recipe.Proxy.Name + aopVariantSuffix + strconv.Itoa(index)
		methods, declarations, err := e.aopProxyMethods(model, variant.Methods, prefix)
		if err != nil {
			return aopProxyView{}, err
		}
		view.Declarations = append(view.Declarations, declarations...)
		implementation := ""
		if len(recipe.Proxy.Variants) > 1 || len(recipe.ProxyPolicy.Implementations) > 0 {
			implementation = e.typ(variant.Type)
		}
		view.Variants = append(view.Variants, aopVariantView{
			Bean:    recipe.Definition.ID,
			Type:    implementation,
			Methods: methods,
		})
	}
	view.TypeSwitch = view.Variants[0].Type != ""
	view.UnexpectedImplementation = proxyUnexpectedImplementationMessage
	if view.TypeSwitch {
		e.use(aopErrorsPackage, aopErrorsPackage)
	}
	return view, nil
}
