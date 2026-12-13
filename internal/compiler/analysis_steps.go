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
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	defaultPackagePattern = "./..."
	importPathSeparator   = "/"
	mainPackage           = "main"

	ambiguousApplicationRootsMessage    = "multiple application entries require explicit Roots to define entry closure"
	moduleDirectoryIsUnavailableMessage = "module directory is unavailable"
)

func prepareGeneration(ctx context.Context, g *generation) error {
	// 1. Resolve invocation paths before querying Go so every later overlay and
	// artifact uses the same absolute module root.
	dir := g.options.Dir
	if dir == "" {
		dir = currentDirectory
	}
	var err error
	g.dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	g.module, err = loadModule(ctx, g.dir)
	if err != nil {
		return err
	}
	if g.module.Dir == "" {
		return errors.New(moduleDirectoryIsUnavailableMessage)
	}
	// 2. Capture the target and mask owned generated declarations before loading
	// source; stale adapters must not determine the new semantic model.
	g.target, err = environment(ctx, g.dir)
	if err != nil {
		return err
	}
	g.overlay, err = ownedOverlay(g.module.Dir)
	if err != nil {
		return err
	}
	// 3. An explicit entry joins the roots for type analysis. Library publication
	// has no application entry and therefore leaves the selected roots unchanged.
	g.patterns = append([]string{}, g.options.Roots...)
	if len(g.patterns) == 0 {
		g.patterns = []string{defaultPackagePattern}
	}
	if !g.options.Library && g.options.Entry != "" {
		g.patterns = append(g.patterns, g.options.Entry)
	}
	return nil
}

func analyzeGeneration(ctx context.Context, g *generation) (resultErr error) {
	// 1. Bootstrap only the private inspection view. Cleanup also runs on an
	// analysis failure, and its error must survive alongside the original cause.
	cleanup, err := materializeAnalysisAdditions(g)
	if err != nil {
		return err
	}
	defer func() {
		resultErr = errors.Join(resultErr, cleanup())
	}()
	pkgs, err := loadAOPSourcePackages(ctx, packageLoad{
		Dir:      g.dir,
		Tags:     g.options.Tags,
		Patterns: g.patterns,
		Overlay:  g.overlay,
	})
	if err != nil {
		return err
	}
	aopOrigins, err := aopValueOrigins(pkgs)
	if err != nil {
		return err
	}
	// 2. Default roots cannot choose between multiple main packages. Explicit
	// roots define that closure; an explicit Entry selects its main package below.
	if !g.options.Library && len(g.options.Roots) == 0 {
		entries := 0
		for _, pkg := range pkgs {
			if pkg.Module != nil && pkg.Module.Path == g.module.Path && pkg.Name == mainPackage {
				entries++
			}
		}
		if entries > 1 {
			return errors.New(ambiguousApplicationRootsMessage)
		}
	}
	entryPath, err := selectedEntryPath(ctx, g)
	if err != nil {
		return err
	}
	// 3. Share schema loading across packages but give each model a fresh scope,
	// retaining only the annotation sources and imports it actually consults.
	compiler, err := newAnnotationCompiler(ctx, packageLoad{
		Builtins: g.options.Builtins,
		Dir:      g.dir,
		Tags:     g.options.Tags,
		Overlay:  g.overlay,
	}, pkgs...)
	if err != nil {
		return err
	}
	for _, pkg := range pkgs {
		if pkg.Module == nil ||
			pkg.Module.Path != g.module.Path ||
			strings.HasSuffix(pkg.PkgPath, importPathSeparator+indexPackageName) {
			continue
		}
		if pkg.Name == mainPackage && g.options.Entry != "" && pkg.PkgPath != entryPath {
			continue
		}
		annotations := compiler.Scope()
		model, err := analyze(pkg, annotations)
		if err != nil {
			return err
		}
		model.AOPValueOrigins = slices.Clone(aopOrigins)
		if hasHTTPPackage(model) {
			if g.options.Library {
				return errors.New(httpLibraryMessage)
			}
			if g.options.HTTP == nil {
				return errors.New(httpBackendMessage)
			}
		}
		model.Annotations = annotations
		model.Sources, err = sourceHashes(pkg)
		if err != nil {
			return err
		}
		model.Constraint, err = buildConstraint(pkg)
		if err != nil {
			return err
		}
		g.models = append(g.models, model)
		if len(model.Recipes) > 0 || hasHTTPPackage(model) {
			g.local = append(g.local, model)
		}
	}
	// 4. Package loader and map traversal order must not affect emitted artifacts.
	sort.Slice(g.models, func(i, j int) bool {
		return g.models[i].Path < g.models[j].Path
	})
	sort.Slice(g.local, func(i, j int) bool {
		return g.local[i].Path < g.local[j].Path
	})
	return nil
}
