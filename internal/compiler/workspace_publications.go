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
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

// requiredModules preserves module-graph discovery while separating unrelated
// workspace applications. A workspace selection is source availability, whereas
// an import or requirement establishes the current application's dependency.
func requiredModules(g *generation, selected []module) (map[string]bool, error) {
	// 1. Follow explicit module requirements, including cold dependencies that
	// do not appear in the selected Go import graph. The visited set bounds cycles.
	available := map[string]module{}
	for _, mod := range selected {
		available[mod.Path] = mod
	}
	required := map[string]bool{}
	var include func(string) error
	include = func(path string) error {
		if required[path] {
			return nil
		}
		required[path] = true
		mod, ok := available[path]
		if !ok {
			return nil
		}
		filename := mod.GoMod
		if filename == "" && mod.Dir != "" {
			filename = filepath.Join(mod.Dir, moduleFileName)
		}
		if filename == "" {
			return nil
		}
		source, err := os.ReadFile(filename)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		file, err := modfile.Parse(filename, source, nil)
		if err != nil {
			return err
		}
		for _, entry := range file.Require {
			if err := include(entry.Mod.Path); err != nil {
				return err
			}
		}
		return nil
	}
	if err := include(g.module.Path); err != nil {
		return nil, err
	}
	// 2. Add actual package imports so workspace replacements without a direct
	// require still count as application dependencies; ignore unrelated mains.
	seen := map[*types.Package]bool{}
	var imports func(*types.Package) error
	imports = func(pkg *types.Package) error {
		if pkg == nil || seen[pkg] {
			return nil
		}
		seen[pkg] = true
		for _, mod := range selected {
			if pkg.Path() == mod.Path || strings.HasPrefix(pkg.Path(), mod.Path+importPathSeparator) {
				if err := include(mod.Path); err != nil {
					return err
				}
			}
		}
		for _, pkg := range pkg.Imports() {
			if err := imports(pkg); err != nil {
				return err
			}
		}
		return nil
	}
	for _, model := range g.models {
		if err := imports(model.Pkg); err != nil {
			return nil, err
		}
	}
	return required, nil
}

func optionalWorkspaceModule(mod module, required map[string]bool) (bool, error) {
	if !mod.Main || required[mod.Path] {
		return false, nil
	}
	_, err := os.Stat(filepath.Join(mod.Dir, publicationPath))
	if err == nil {
		return false, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	return false, err
}
