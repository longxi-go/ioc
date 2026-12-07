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
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
)

const (
	adapterDiagnosticFilename = "adapter.go"
	declarationSeparator      = "\n\n"
	planDiagnosticFilename    = "plan.go"
	sourceLineSeparator       = "\n"
)

func combineSources(adapter, plan []byte) ([]byte, error) {
	return combineNamedSources(adapter, plan, nil)
}

func combineNamedSources(adapter, plan []byte, names map[string]string) ([]byte, error) {
	// 1. Parse both fragments with comments in one FileSet. Position information
	// is needed both for lexical import binding and for associating body/trailing
	// comments with their declarations; parsing bare syntax loses that information.
	fs := token.NewFileSet()
	a, err := parser.ParseFile(fs, adapterDiagnosticFilename, adapter, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	p, err := parser.ParseFile(fs, planDiagnosticFilename, plan, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	// 2. Merge imports before printing declarations so rewritten package selectors
	// and the final import list use the same aliases. Compiler-owned imports win
	// collisions to preserve established output aliases; declaration order below
	// remains adapter first so this precedence does not reorder generated APIs.
	combinedImports, err := fragmentImports(fs, []*ast.File{p, a}, names)
	if err != nil {
		return nil, err
	}
	// 3. Retain each non-import declaration with its own attached comment groups.
	// File headers are deliberately excluded: the combined file gets one owner
	// notice and one build constraint rather than copies of both fragment headers.
	decls := []*printer.CommentedNode{}
	for _, file := range []*ast.File{a, p} {
		comments := ast.NewCommentMap(fs, file, file.Comments)
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
				continue
			}
			// Printing declarations alone loses unattached body/trailing comments.
			// Filter by declaration so package notices and import comments are not
			// duplicated when the shared file header and imports are rebuilt.
			decls = append(decls, &printer.CommentedNode{
				Node:     decl,
				Comments: comments.Filter(decl).Comments(),
			})
		}
	}
	e := newEmitter("")

	for _, decl := range decls {
		var b bytes.Buffer
		if err := format.Node(&b, fs, decl); err != nil {
			return nil, err
		}
		e.body += b.String() + declarationSeparator
	}
	// 4. Rebuild the file envelope from the compiler plan's build constraint,
	// resolved imports and printed declarations. Structural formatting and final
	// overlay validation remain the normal output pipeline's responsibility.
	constraint := ""
	for line := range bytes.SplitSeq(plan, []byte(sourceLineSeparator)) {
		if expression, found := bytes.CutPrefix(line, []byte(buildConstraintPrefix)); found {
			constraint = string(expression)
			break
		}
	}
	view := fileView{
		Header:     generatedHeader,
		Package:    a.Name.Name,
		Constraint: constraint,
		Body:       e.body,
		Imports:    combinedImports,
	}
	source, err := executeTemplate(fileTemplate, view)
	return []byte(source), err
}
