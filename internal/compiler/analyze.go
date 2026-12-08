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
	"go/ast"
	"path/filepath"
	"sort"

	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"

	"golang.org/x/tools/go/packages"
)

const (
	definitionMemberSeparator = "."
	errorTypeName             = "error"
	stageAnalyze              = "analyze"

	listenRequiresAReceiverMethodMessage = "listen requires a receiver method"
)

// packageAnalysis keeps typed source and its collected recipes in one invocation.
// Declaration-specific analyzers share this context without owning loading or output.
type packageAnalysis struct {
	reader          *markerReader
	pkg             *packages.Package
	model           *packageModel
	controllerBases map[string]string
}

func analyze(pkg *packages.Package, compiler *sourceannotation.SourceCompiler) (*packageModel, error) {
	model := &packageModel{
		Path:    pkg.PkgPath,
		Name:    pkg.Name,
		Pkg:     pkg.Types,
		Sources: map[string]string{},
	}
	if len(pkg.GoFiles) > 0 {
		model.Dir = filepath.Dir(pkg.GoFiles[0])
	}
	reader, err := newMarkerReader(compiler, pkg)
	if err != nil {
		return nil, err
	}
	analysis := packageAnalysis{
		reader: reader,
		pkg:    pkg,
		model:  model,
	}
	// 1. Validate marker placement before interpreting declarations, including
	// annotations on syntax that cannot become a Bean or HTTP endpoint.
	for _, f := range pkg.Syntax {
		if err := sweepMarkers(pkg, f, reader); err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if err := analysis.function(d); err != nil {
					return nil, err
				}
			case *ast.GenDecl:
				if err := analysis.types(d); err != nil {
					return nil, err
				}
			}
		}
	}
	// 2. Attach cross-declaration metadata after all local recipes exist. HTTP,
	// listeners and AOP need receiver/result identities rather than source order.
	if err := analysis.attachHTTP(); err != nil {
		return nil, err
	}
	if err := attachListeners(pkg, model, reader); err != nil {
		return nil, err
	}
	if err := analysis.analyzeAOP(); err != nil {
		return nil, err
	}
	// 3. Stable definition order keeps downstream graph traversal and generated
	// registration independent of the order in which Go files were loaded.
	sort.Slice(model.Recipes, func(i, j int) bool {
		return model.Recipes[i].Definition.ID < model.Recipes[j].Definition.ID
	})
	return model, nil
}
