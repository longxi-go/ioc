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
		path := filepath.Join(model.Dir, annotationDependencyFileName)
		owned, err := annotationImportOwned(path)
		if err != nil {
			return err
		}
		if len(model.Annotations.DependencyImports(model.Path)) == 0 && !owned {
			continue
		}
		source, err := model.Annotations.DependencySourceFor(sourceannotation.DependencyOptions{
			PackageName: model.Name,
			PackagePath: model.Path,
		})
		if err != nil {
			return err
		}
		g.outputs[path] = source
	}
	return nil
}

func annotationImportOwned(path string) (bool, error) {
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
