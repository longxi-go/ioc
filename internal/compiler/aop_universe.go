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
	"sort"
)

// Source models used for signature identity must share one go/types universe.
// Only declared owner packages are roots; transitive dependencies retain export
// data and are not expanded into another whole-module syntax traversal.
func unifyAOPModels(ctx context.Context, g *generation) error {
	// 1. Reload only when foreign owners and Aspect declarations coexist. Local
	// models already share the original loader universe.
	needed := false
	for _, model := range append(append([]*packageModel{}, g.models...), g.foreign...) {
		needed = needed || len(model.AOP.aspects) != 0
	}
	if !needed || len(g.foreign) == 0 {
		return nil
	}
	owners := map[string]*packageModel{}
	for _, model := range g.models {
		owners[model.Path] = model
	}
	for _, model := range g.foreign {
		owners[model.Path] = model
	}
	paths := make([]string, 0, len(owners))
	for path := range owners {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	// 2. Load the complete owner set together so go/types pointer identities
	// agree across local contracts, published targets and Advice signatures.
	request := packageLoad{
		Builtins: g.options.Builtins,
		Dir:      g.dir,
		Tags:     g.options.Tags,
		Patterns: paths,
		Overlay:  g.overlay,
	}
	loaded, err := load(ctx, request)
	if err != nil {
		return err
	}
	compiler, err := newAnnotationCompiler(ctx, request, loaded...)
	if err != nil {
		return err
	}
	replacements := map[string]*packageModel{}
	for _, pkg := range loaded {
		if owners[pkg.PkgPath] == nil {
			continue
		}
		model, err := analyze(pkg, compiler.Scope())
		if err != nil {
			return err
		}
		model.Sources = owners[model.Path].Sources
		model.Constraint = owners[model.Path].Constraint
		replacements[model.Path] = model
	}
	// 3. Replace every view of an owner together, including the selected entry;
	// retaining any old model would mix incompatible type universes.
	replaceModels := func(models []*packageModel) {
		for i, model := range models {
			models[i] = replacements[model.Path]
		}
	}
	replaceModels(g.models)
	replaceModels(g.local)
	replaceModels(g.foreign)
	if g.entry != nil {
		g.entry = replacements[g.entry.Path]
	}
	return nil
}
