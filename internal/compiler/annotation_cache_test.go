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
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedAnnotationCacheKeepsPackageDependenciesLocal(t *testing.T) {
	dir := fixture(t, "package main\nfunc main() {}\n")
	for _, name := range []string{"schema", "first", "second", "third"} {
		write(t, filepath.Join(dir, name, name+".go"), fixtureSource(t, "source-annotations/cache/"+name+".go.tmpl"))
	}
	options := Options{
		Dir:   dir,
		Entry: ".",
		Roots: []string{"./first", "./second", "./third"},
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second", "third"} {
		input := string(mustRead(t, filepath.Join(dir, name, annotationDependencyFileName)))
		hasCustom := strings.Contains(input, `"example.org/app/schema"`)
		if hasCustom != (name != "second") {
			t.Fatalf("%s retained unrelated imports or lost a cached schema:\n%s", name, input)
		}
	}
	options.Check = true
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatalf("cache scopes made generated output stale: %v", err)
	}
	schema := fixtureSource(t, "source-annotations/cache/schema.go.tmpl")
	write(t, filepath.Join(dir, "schema", "schema.go"), strings.Replace(schema, "default=ready", "default=changed", 1))
	if _, err := Run(context.Background(), options); err == nil {
		t.Fatal("a new invocation reused stale schema metadata")
	}
}
