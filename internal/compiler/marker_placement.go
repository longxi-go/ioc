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
	"go/ast"
	"go/token"
	"strings"

	core "github.com/longxi-go/gosr/pkg/annotation"

	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
	"github.com/longxi-go/ioc/internal/httpcompiler"
	"golang.org/x/tools/go/packages"
)

const (
	misplacedMarkerMessage = "misplaced IoC marker; injection requires an annotated component field and declarations require an adjacent doc comment"
)

// sweepMarkers rejects comments the declaration adapter would otherwise never
// visit, such as package docs and injection on unmanaged structs.
func sweepMarkers(pkg *packages.Package, file *ast.File, reader *markerReader) error {
	placed := map[*ast.CommentGroup]bool{}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			placed[d.Doc] = true
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				placed[ts.Doc] = true
				placed[d.Doc] = true
				group := sourceannotation.TypeComments(d, ts)
				a, err := reader.read(group, typeAnnotationTarget(ts))
				if err != nil {
					return at(pkg, ts.Pos(), err)
				}
				if it, ok := ts.Type.(*ast.InterfaceType); ok {
					for _, method := range it.Methods.List {
						if _, ok := method.Type.(*ast.FuncType); !ok {
							continue
						}
						placed[method.Doc] = true
						annotations, err := reader.read(method.Doc, core.MethodTarget)
						if err != nil {
							return at(pkg, method.Pos(), err)
						}
						if !annotations.empty() {
							return at(pkg, method.Pos(), errors.New(listenRequiresAReceiverMethodMessage))
						}
					}
				}
				if st, ok := ts.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						placed[field.Doc] = true
						annotations, err := reader.read(field.Doc, core.FieldTarget)
						if err != nil {
							return at(pkg, field.Pos(), err)
						}
						if !annotations.empty() && !a.flag(markerComponent) && !a.flag(httpcompiler.Controller) {
							return at(pkg, field.Pos(), errors.New(misplacedMarkerMessage))
						}
					}
				}
			}
		}
	}
	for _, group := range file.Comments {
		if placed[group] {
			continue
		}
		for _, comment := range group.List {
			if strings.Contains(comment.Text, core.UsagePrefix) || strings.Contains(comment.Text, legacyAnnotationPrefix) || strings.Contains(comment.Text, legacyPropertiesPrefix) {
				if _, err := reader.read(group, ""); err != nil {
					return at(pkg, group.Pos(), fmt.Errorf("%s: %w", misplacedMarkerMessage, err))
				}
				return at(pkg, group.Pos(), errors.New(misplacedMarkerMessage))
			}
		}
	}
	return nil
}
