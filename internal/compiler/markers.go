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
	"go/token"

	core "github.com/longxi-go/gosr/pkg/annotation"
	httpannotation "github.com/longxi-go/gosr/pkg/annotation/http"
	portable "github.com/longxi-go/gosr/pkg/annotation/ioc"
	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
	"golang.org/x/tools/go/packages"
)

const (
	portableAnnotations = portable.PackagePath
	httpAnnotations     = httpannotation.PackagePath
)

// markerReader binds each comment to its actual file reference scope. The source
// compiler validates foreign definitions too; this adapter selects only IoC data.
type markerReader struct {
	compiler *sourceannotation.SourceCompiler
	files    map[*token.File]*sourceannotation.SourceFile
	fset     *token.FileSet
}

func newMarkerReader(compiler *sourceannotation.SourceCompiler, pkg *packages.Package) (*markerReader, error) {
	reader := &markerReader{
		compiler: compiler,
		files:    map[*token.File]*sourceannotation.SourceFile{},
		fset:     pkg.Fset,
	}
	for _, file := range pkg.Syntax {
		// Annotation aliases are file-local even inside the same Go package.
		// Retaining token-file ownership prevents one file's shorthand binding
		// from resolving comments in a different file with a conflicting alias.
		source, err := compiler.File(pkg.Fset, file)
		if err != nil {
			return nil, err
		}
		reader.files[pkg.Fset.File(file.Pos())] = source
	}
	return reader, nil
}

func newAnnotationCompiler(ctx context.Context, input packageLoad, pkgs ...*packages.Package) (*sourceannotation.SourceCompiler, error) {
	cfg := packageConfig(ctx, input)
	return sourceannotation.NewSourceCompiler(ctx, sourceannotation.SourceOptions{
		Builtins:         input.Builtins,
		RejectedPrefixes: []string{legacyAnnotationPrefix, legacyPropertiesPrefix},
		Dir:              input.Dir,
		Env:              cfg.Env,
		BuildFlags:       cfg.BuildFlags,
		Overlay:          input.Overlay,
		Packages:         pkgs,
	})
}

func (reader *markerReader) read(group *ast.CommentGroup, target core.Target) (annotation, error) {
	if group == nil {
		return annotation{}, nil
	}

	file := reader.files[reader.fset.File(group.Pos())]
	if file == nil {
		return annotation{}, nil
	}
	// Shared parsing validates every schema, including foreign/custom metadata.
	// Domain decoding then selects IoC/HTTP behavior while retaining the original
	// usages so AOP and generated runtime metadata can inspect the same source.
	usages, err := file.Parse(group, target)
	if err != nil {
		return annotation{}, err
	}
	result, err := decodeAnnotations(usages)
	result.source = file
	return result, err
}

func functionAnnotationTarget(function *ast.FuncDecl) core.Target {
	// Receiver presence defines a method target even for unexported methods;
	// annotation applicability is independent of a declaration's visibility.
	if function.Recv != nil {
		return core.MethodTarget
	}
	return core.FunctionTarget
}

func typeAnnotationTarget(spec *ast.TypeSpec) core.Target {
	switch spec.Type.(type) {
	case *ast.StructType:
		return core.StructTarget
	case *ast.InterfaceType:
		return core.InterfaceTarget
	default:
		return ""
	}
}
