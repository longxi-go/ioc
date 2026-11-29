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
	"sort"

	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
)

const annotationSourceFreshnessFormat = "annotation source freshness: %w"

type annotationSource = sourceannotation.SourceSnapshot

func validateAnnotationSources(ctx context.Context, expected []annotationSource, input packageLoad) error {
	if len(expected) == 0 {
		return nil
	}
	compiler, err := newAnnotationCompiler(ctx, input)
	if err != nil {
		return err
	}
	if err := compiler.VerifySources(expected); err != nil {
		return fmt.Errorf(annotationSourceFreshnessFormat, err)
	}
	return nil
}

func modelAnnotationSources(models []*packageModel) []annotationSource {
	inputs := map[string]annotationSource{}
	for _, model := range models {
		for _, source := range model.Annotations.SourceSnapshots() {
			if current, ok := inputs[source.PackagePath]; ok {
				for name, hash := range source.Sources {
					current.Sources[name] = hash
				}
			} else {
				inputs[source.PackagePath] = source
			}
		}
	}
	paths := make([]string, 0, len(inputs))
	for path := range inputs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	sources := make([]annotationSource, 0, len(paths))
	for _, path := range paths {
		sources = append(sources, inputs[path])
	}
	return sources
}
