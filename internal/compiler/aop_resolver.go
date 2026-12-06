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
	"strings"

	core "github.com/longxi-go/gosr/pkg/annotation"
	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
	"github.com/longxi-go/ioc/internal/pointcut"
	"golang.org/x/tools/go/packages"
)

const (
	pointcutTypePurpose         = "pointcut type"
	pointcutNamedSchemaMessage  = "annotation selector requires a named annotation definition"
	pointcutInterfaceMessage    = "execution selector requires an interface method reference"
	pointcutUnknownMethodFormat = "interface %s has no method %s"
	pointcutWildcard            = "*"
)

func aspectResolver(pkg *packages.Package, pos token.Pos, file *sourceannotation.SourceFile, compiler *sourceannotation.SourceCompiler) pointcut.ResolverFunc {
	return func(kind pointcut.Kind, expression string) (pointcut.Atom, error) {
		typeName, method := expression, ""
		if kind == pointcut.Execution {
			index := strings.LastIndex(expression, definitionMemberSeparator)
			if index < 0 {
				return pointcut.Atom{}, errors.New(pointcutInterfaceMessage)
			}
			typeName, method = expression[:index], expression[index+1:]
		}
		typ, err := resolveTypeReference(pkg, pos, typeName, pointcutTypePurpose, file)
		if err != nil {
			return pointcut.Atom{}, err
		}
		if kind == pointcut.Annotation {
			named, ok := typ.(*types.Named)
			if !ok || named.Obj().Pkg() == nil {
				return pointcut.Atom{}, errors.New(pointcutNamedSchemaMessage)
			}
			identity := core.Identity{
				PackagePath: named.Obj().Pkg().Path(),
				Name:        named.Obj().Name(),
			}
			if _, err := compiler.Definition(identity); err != nil {
				return pointcut.Atom{}, err
			}
			return pointcut.Atom{
				Kind: kind,
				Type: identity.PackagePath + definitionMemberSeparator + identity.Name,
			}, nil
		}
		iface, ok := typ.Underlying().(*types.Interface)
		if !ok {
			return pointcut.Atom{}, errors.New(pointcutInterfaceMessage)
		}
		iface.Complete()
		if method != pointcutWildcard && types.NewMethodSet(typ).Lookup(nil, method) == nil {
			return pointcut.Atom{}, fmt.Errorf(pointcutUnknownMethodFormat, canonical(typ), method)
		}
		return pointcut.Atom{
			Kind:   kind,
			Type:   canonical(typ),
			Method: method,
		}, nil
	}
}
