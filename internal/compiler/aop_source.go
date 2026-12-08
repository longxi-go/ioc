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
	"go/ast"
	"go/token"
	"go/types"

	core "github.com/longxi-go/gosr/pkg/annotation"
	schemas "github.com/longxi-go/gosr/pkg/annotation/aop"
	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
	"github.com/longxi-go/ioc/internal/pointcut"
)

const (
	aopRequiresAspectMessage      = "AOP advice and pointcuts require an Aspect receiver"
	pointcutDeclarationMessage    = "pointcut requires an empty method with no parameters or results"
	conflictingAdviceRolesMessage = "aop method roles Pointcut, Around and Observe are mutually exclusive"
)

func aopUsage(a annotation, name string) (core.Usage, bool) {
	for _, usage := range a.usages {
		if usage.Definition.PackagePath == schemas.PackagePath && usage.Definition.Name == name {
			return usage, true
		}
	}
	return core.Usage{}, false
}

func namedReceiver(t types.Type) *types.Named {
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = pointer.Elem()
	}
	named, _ := types.Unalias(t).(*types.Named)
	return named
}

func (analysis *packageAnalysis) analyzeAOP() error {
	model := analysis.model
	model.Annotations = analysis.reader.compiler
	model.AOP = &aopPackage{
		pkg:          analysis.pkg,
		methods:      map[*types.Func]annotation{},
		aspects:      map[*types.Named]*aspectModel{},
		declarations: map[token.Pos]annotation{},
	}
	// 1. Collect receiver roles and interface metadata before visiting methods;
	// source file order must not decide whether an Advice has an Aspect owner.
	if err := analysis.collectAspectTypes(); err != nil {
		return err
	}
	for _, file := range analysis.pkg.Syntax {
		for _, declaration := range file.Decls {
			if method, ok := declaration.(*ast.FuncDecl); ok && method.Recv != nil {
				if err := analysis.collectAspectMethod(method); err != nil {
					return err
				}
			}
		}
	}
	// 2. Associate declarations with actual factories only after all methods are
	// known. Validate even unused Aspect declarations before Pointcut matching.
	for _, recipe := range model.Recipes {
		recipe.Aspect = model.AOP.aspects[namedReceiver(recipe.Result)]
	}
	return validateAspectDeclarations(model)
}

func (analysis *packageAnalysis) collectAspectTypes() error {
	for _, file := range analysis.pkg.Syntax {
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok || group.Tok != token.TYPE {
				continue
			}
			for _, item := range group.Specs {
				spec := item.(*ast.TypeSpec)
				a, err := analysis.reader.read(sourceannotation.TypeComments(group, spec), typeAnnotationTarget(spec))
				if err != nil {
					return err
				}
				analysis.model.AOP.declarations[spec.Pos()] = a
				if iface, ok := spec.Type.(*ast.InterfaceType); ok {
					if err := analysis.collectInterfaceMetadata(iface); err != nil {
						return err
					}
				}
				usage, marked := aopUsage(a, schemas.AspectName)
				if !marked {
					continue
				}
				named := namedReceiver(analysis.pkg.TypesInfo.Defs[spec.Name].Type())
				analysis.model.AOP.aspects[named] = &aspectModel{
					Type:      named,
					Package:   analysis.model,
					Group:     attributeText(usage, schemas.GroupAttribute),
					Pointcuts: map[string]pointcut.Declaration{},
				}
			}
		}
	}
	return nil
}

func (analysis *packageAnalysis) collectInterfaceMetadata(iface *ast.InterfaceType) error {
	for _, field := range iface.Methods.List {
		if _, method := field.Type.(*ast.FuncType); !method {
			continue
		}
		annotations, err := analysis.reader.read(field.Doc, core.MethodTarget)
		if err != nil {
			return err
		}
		for _, name := range field.Names {
			function := analysis.pkg.TypesInfo.Defs[name].(*types.Func)
			analysis.model.AOP.methods[function] = annotations
		}
	}
	return nil
}

func (analysis *packageAnalysis) collectAspectMethod(declaration *ast.FuncDecl) error {
	a, err := analysis.reader.read(declaration.Doc, core.MethodTarget)
	if err != nil {
		return err
	}
	function := analysis.pkg.TypesInfo.Defs[declaration.Name].(*types.Func)
	analysis.model.AOP.methods[function] = a
	signature := function.Type().(*types.Signature)
	aspect := analysis.model.AOP.aspects[namedReceiver(signature.Recv().Type())]
	pointcutUsage, isPointcut := aopUsage(a, schemas.PointcutName)
	_, isAround := aopUsage(a, schemas.AroundName)
	_, isObserve := aopUsage(a, schemas.ObserveName)
	conflictingPointcut := isPointcut && (isAround || isObserve)
	conflictingAdvice := isAround && isObserve
	if conflictingPointcut || conflictingAdvice {
		return at(analysis.pkg, declaration.Pos(), errors.New(conflictingAdviceRolesMessage))
	}
	if (isPointcut || isAround || isObserve) && aspect == nil {
		return at(analysis.pkg, declaration.Pos(), errors.New(aopRequiresAspectMessage))
	}
	if isPointcut {
		// Pointcut methods are declaration anchors, never executable callbacks.
		hasSlots := signature.Params().Len() != 0 || signature.Results().Len() != 0
		hasEmptyBody := declaration.Body != nil && len(declaration.Body.List) == 0
		if hasSlots || !hasEmptyBody {
			return at(analysis.pkg, declaration.Pos(), errors.New(pointcutDeclarationMessage))
		}
		aspect.Pointcuts[function.Name()] = pointcut.Declaration{
			Expression: attributeText(pointcutUsage, schemas.ValueAttribute),
			Resolve:    aspectResolver(analysis.pkg, declaration.Pos(), a.source, analysis.reader.compiler),
		}
	}
	if isAround || isObserve {
		aspect.Advices = append(aspect.Advices, &adviceModel{
			Aspect:     aspect,
			Observe:    isObserve,
			Method:     function,
			Annotation: a,
		})
	}
	return nil
}
