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

	schemas "github.com/longxi-go/gosr/pkg/annotation/aop"
	"golang.org/x/tools/go/packages"
)

const (
	proxyImplementationPurpose            = "proxy implementation"
	proxyMetadataModeFormat               = "unsupported proxy metadata mode %q"
	proxyConflictingMetadataMessage       = "interface-only metadata cannot declare implementations"
	proxyDuplicateImplementationFormat    = "duplicate proxy implementation %s"
	proxyConcreteImplementationFormat     = "proxy implementation %s must be concrete"
	proxyIncompatibleImplementationFormat = "proxy implementation %s does not implement %s"
	proxyUnexpectedImplementationMessage  = "AOP factory returned an undeclared implementation"
	proxyInferredImplementationMessage    = "concrete factory results infer their implementation; omit implementations"
)

func compileProxyPolicy(pkg *packages.Package, pos token.Pos, a annotation) (proxyPolicy, error) {
	policy := proxyPolicy{
		Enabled: true,
	}
	usage, exists := aopUsage(a, schemas.ProxyName)
	if !exists {
		return policy, nil
	}
	policy.Declared = true
	policy.Enabled = attributeText(usage, schemas.EnabledAttribute) == annotationTrueLiteral
	mode := schemas.MetadataMode(attributeText(usage, schemas.MetadataAttribute))
	switch mode {
	case schemas.FullMetadata:
	case schemas.InterfaceMetadata:
		policy.InterfaceOnly = true
	default:
		return policy, fmt.Errorf(proxyMetadataModeFormat, mode)
	}
	for _, attribute := range usage.Attributes {
		if attribute.Name != schemas.ImplementationsAttribute {
			continue
		}
		for _, item := range attribute.Value.Items() {
			reference, _ := item.Reference()
			implementation, err := resolveTypeReference(pkg, pos, reference.Expression, proxyImplementationPurpose, a.source)
			if err != nil {
				return policy, err
			}
			if _, abstract := implementation.Underlying().(*types.Interface); abstract {
				return policy, fmt.Errorf(proxyConcreteImplementationFormat, implementation)
			}
			for _, previous := range policy.Implementations {
				if types.Identical(previous, implementation) {
					return policy, fmt.Errorf(proxyDuplicateImplementationFormat, implementation)
				}
			}
			policy.Implementations = append(policy.Implementations, implementation)
		}
	}
	if policy.InterfaceOnly && len(policy.Implementations) != 0 {
		return policy, errors.New(proxyConflictingMetadataMessage)
	}
	return policy, nil
}

// Module identity comes from the selected Go package graph. A nested module
// sharing an import-path prefix is still an external implementation.
func externalProxyTarget(recipe *recipe, owner *packageModel) bool {
	named := namedReceiver(recipe.Result)
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}
	origin := packageModule(owner.AOP.pkg, named.Obj().Pkg().Path())
	return origin == "" || origin != moduleIdentity(owner)
}

func moduleIdentity(model *packageModel) string {
	if model.AOP.pkg.Module == nil {
		return ""
	}
	return model.AOP.pkg.Module.Path
}

func packageModule(root *packages.Package, path string) string {
	var result string
	packages.Visit([]*packages.Package{root}, func(pkg *packages.Package) bool {
		if pkg.PkgPath == path {
			if pkg.Module != nil {
				result = pkg.Module.Path
			}
			return false
		}
		return true
	}, nil)
	return result
}

func proxyImplementations(recipe *recipe) ([]types.Type, error) {
	policy := recipe.ProxyPolicy
	if policy.InterfaceOnly {
		return []types.Type{nil}, nil
	}
	if _, isInterface := recipe.Result.Underlying().(*types.Interface); !isInterface {
		if len(policy.Implementations) != 0 {
			return nil, errors.New(proxyInferredImplementationMessage)
		}
		return []types.Type{recipe.Result}, nil
	}
	if len(policy.Implementations) == 0 {
		return nil, errors.New(aopInterfaceFactoryMessage)
	}
	for _, implementation := range policy.Implementations {
		if !types.AssignableTo(implementation, recipe.Result) {
			return nil, fmt.Errorf(proxyIncompatibleImplementationFormat, implementation, recipe.Result)
		}
	}
	return policy.Implementations, nil
}
