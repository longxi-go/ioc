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
	"fmt"

	core "github.com/longxi-go/gosr/pkg/annotation"
)

const (
	missingBuildVariantPackageFormat     = "module %s incompatible build variant: a published adapter package is not selected"
	moduleIncompatibleBuildVariantFormat = "module %s incompatible build variant: %w"
	staleBuildVariantFormat              = "module %s incompatible build variant: static recipe or adapter constraints changed in %s; publish an adapter for the selected variant"
)

// adapterSemantics fingerprints the raw adapter before license injection and
// formatting. Schema 7 consumers reproduce these exact bytes, including emitted
// comments and whitespace; changing them requires a publication-format migration.
// Document templates with non-emitting template comments when preserving this
// compatibility contract. The body covers bindings, hooks, listeners and casts.
func adapterSemantics(model *packageModel) (string, error) {
	source, err := emitPackage(model)
	if err != nil {
		return "", err
	}
	return digest(source), nil
}

// publicationBuild binds a publication to the consumer's selected module view.
// Re-analysis checks selected types and adapter constraints; raw GOOS/CGO/tag
// equality alone cannot establish compatibility.
type publicationBuild struct {
	Builtins []core.Builtin
	Dir      string
	Tags     []string
	Module   module
	Manifest publication
}

func publicationModels(ctx context.Context, request publicationBuild) ([]*packageModel, error) {
	mod, manifest := request.Module, request.Manifest
	// Load from the consumer, so replacements and selected dependency versions
	// come from its module graph rather than the library author's go.mod.
	// Equal target flags are insufficient: dependency upgrades can change types.
	// Published adapters are checked as ordinary source: Go forbids overlays
	// beneath GOMODCACHE, and a consumer must not rewrite immutable dependencies.
	// 1. Analyze only published package roots; unrelated commands/examples may
	// legitimately require APIs absent from the consumer dependency graph.
	paths := make([]string, 0, len(manifest.Packages))
	for _, pkg := range manifest.Packages {
		paths = append(paths, pkg.Path)
	}
	packages, err := load(ctx, packageLoad{
		Dir:      request.Dir,
		Tags:     request.Tags,
		Patterns: paths,
	})
	if err != nil {
		return nil, fmt.Errorf(moduleIncompatibleBuildVariantFormat, mod.Path, err)
	}
	annotations, err := newAnnotationCompiler(ctx, packageLoad{
		Builtins: request.Builtins,
		Dir:      request.Dir,
		Tags:     request.Tags,
	}, packages...)
	if err != nil {
		return nil, err
	}
	expected := make(map[string]publishedPackage, len(manifest.Packages))
	for _, pkg := range manifest.Packages {
		expected[pkg.Path] = pkg
	}
	var models []*packageModel
	for _, pkg := range packages {
		_, exists := expected[pkg.PkgPath]
		if !exists {
			continue
		}
		model, err := analyze(pkg, annotations.Scope())
		if err != nil {
			return nil, fmt.Errorf(moduleIncompatibleBuildVariantFormat, mod.Path, err)
		}
		model.Constraint, err = buildConstraint(pkg)
		if err != nil {
			return nil, err
		}
		models = append(models, model)
	}
	// 2. Reapply static AOP before comparing semantic fingerprints so published
	// proxy contracts and owner bridges are checked in their emitted form.
	if err := compileAOPGeneration(ctx, &generation{
		module: mod,
		models: models,
	}); err != nil {
		return nil, err
	}
	for _, model := range models {
		published := expected[model.Path]
		fingerprint, err := adapterSemantics(model)
		if err != nil {
			return nil, err
		}
		if fingerprint != published.Semantics {
			return nil, fmt.Errorf(staleBuildVariantFormat, mod.Path, model.Path)
		}
		delete(expected, model.Path)
	}
	// 3. Verify consulted schema declarations independently of adapter equality;
	// a schema edit may invalidate annotation interpretation without changing Go.
	if err := validateAnnotationSources(ctx, manifest.AnnotationSources, packageLoad{
		Builtins: request.Builtins,
		Dir:      request.Dir,
		Tags:     request.Tags,
	}); err != nil {
		return nil, err
	}
	if len(expected) > 0 {
		return nil, fmt.Errorf(missingBuildVariantPackageFormat, mod.Path)
	}
	return models, nil
}
