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
	"fmt"
	"os"
	"path/filepath"

	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
)

const (
	annotationOutputNotRegularFormat = "annotation import destination is not a regular file: %s"
	annotationOutputNotOwnedFormat   = "refusing to replace unowned annotation import file: %s"
)

// Each package is scanned in full before its shared import input is rendered.
// The result belongs to source compilation, independently of the invoking CLI.
func renderAnnotationDependencies(g *generation) error {
	for _, model := range g.models {
		// 1. Check ownership before planning output. A shared retention filename
		// is not permission to replace a hand-written file or follow a symlink.
		path := filepath.Join(model.Dir, annotationDependencyFileName)
		owned, err := annotationImportOwned(path)
		if err != nil {
			return err
		}
		if len(model.Annotations.DependencyImports(model.Path)) == 0 && !owned {
			// A package with neither dependencies nor an earlier owned output needs
			// no retention file. An owned output must still be regenerated when
			// its imports disappear, otherwise stale dependency imports survive.
			continue
		}
		// 2. Render the complete selected package once. The shared compiler owns
		// this format so running another domain generator cannot create a second
		// retention file with conflicting imports or generator ownership.
		source, err := model.Annotations.DependencySourceFor(sourceannotation.DependencyOptions{
			PackageName: model.Name,
			PackagePath: model.Path,
		})
		if err != nil {
			return err
		}
		// Publication remains staged with the rest of generation: this function
		// does not write before type checking and output validation succeed.
		g.outputs[path] = source
	}
	return nil
}

func annotationImportOwned(path string) (bool, error) {
	// Lstat deliberately examines the destination itself. ReadFile alone would
	// follow a symlink and could overwrite content outside the selected package.
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf(annotationOutputNotRegularFormat, path)
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if !sourceannotation.DependencyGenerator.Owns(source) {
		return false, fmt.Errorf(annotationOutputNotOwnedFormat, path)
	}
	return true, nil
}
