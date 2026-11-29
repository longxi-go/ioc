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
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"

	core "github.com/longxi-go/gosr/pkg/annotation"
	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
	"golang.org/x/tools/go/packages"
)

type markerTarget = core.Target

const (
	declarationTarget    = core.FunctionTarget
	fieldTarget          = core.FieldTarget
	httpAnnotationImport = "// +annotation:import:alias=web,path=\"github.com/longxi-go/gosr/pkg/annotation/http\"\n"
)

// readMarkers exercises the real file-scoped source compiler for compact parser
// cases. Production binds the reader to the already selected application files.
func readMarkers(_ *token.FileSet, group *ast.CommentGroup, target core.Target) (annotation, error) {
	dir, err := filepath.Abs("../..")
	if err != nil {
		return annotation{}, err
	}
	compiler, err := sourceannotation.NewSourceCompiler(context.Background(), sourceannotation.SourceOptions{
		Dir:              dir,
		RejectedPrefixes: []string{legacyAnnotationPrefix, legacyPropertiesPrefix},
	})
	if err != nil {
		return annotation{}, err
	}
	text := httpAnnotationImport + "package fixture\n"
	if group != nil {
		for _, comment := range group.List {
			text += comment.Text + "\n"
		}
	}
	text += "func factory() {}\n"
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, filepath.Join(dir, "fixture.go"), text, parser.ParseComments)
	if err != nil {
		return annotation{}, err
	}
	reader, err := newMarkerReader(compiler, &packages.Package{
		Fset:   fs,
		Syntax: []*ast.File{file},
	})
	if err != nil {
		return annotation{}, err
	}
	return reader.read(file.Decls[0].(*ast.FuncDecl).Doc, target)
}
