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
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
	nemogen "github.com/longxi-go/nemo/pkg/codegen"
)

type annotationGenerationFunc = func(context.Context, string, bool) error

func TestAnnotationImportSharedAcrossGeneratorOrder(t *testing.T) {
	for _, test := range []struct {
		name       string
		generators []annotationGenerationFunc
	}{
		{
			name:       "nemo then ioc",
			generators: []annotationGenerationFunc{generateNemoAnnotations, generateIOCAnnotations},
		},
		{
			name:       "ioc then nemo",
			generators: []annotationGenerationFunc{generateIOCAnnotations, generateNemoAnnotations},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := fixture(t, fixtureSource(t, "source-annotations/shared-import/main.go.tmpl"))
			for _, generate := range test.generators {
				if err := generate(context.Background(), dir, false); err != nil {
					t.Fatal(err)
				}
			}
			first := requireSharedAnnotationImport(t, dir)
			for _, generate := range test.generators {
				if err := generate(context.Background(), dir, true); err != nil {
					t.Fatalf("other generator made shared import stale: %v", err)
				}
				if err := generate(context.Background(), dir, false); err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(first, requireSharedAnnotationImport(t, dir)) {
				t.Fatal("repeated generation changed the shared annotation imports")
			}
			source := fixtureSource(t, "source-annotations/shared-import/main.go.tmpl")
			write(t, filepath.Join(dir, "main.go"), strings.Replace(source, "// +at:ioc:Component\n", "", 1))
			for _, generate := range test.generators {
				if err := generate(context.Background(), dir, false); err != nil {
					t.Fatal(err)
				}
			}
			remaining := requireSharedAnnotationImport(t, dir)
			if !bytes.Contains(remaining, []byte(`"github.com/longxi-go/gosr/pkg/annotation/props"`)) || bytes.Contains(remaining, []byte(`"github.com/longxi-go/gosr/pkg/annotation/ioc"`)) {
				t.Fatal("removing IoC metadata lost configuration imports or retained removed imports")
			}
		})
	}
}

func TestIOCDoesNotSweepUnselectedSharedAnnotationImports(t *testing.T) {
	dir := fixture(t, "package main\nfunc main() {}\n")
	write(t, filepath.Join(dir, "other/config.go"), fixtureSource(t, "source-annotations/shared-import/other.go.tmpl"))
	if _, err := nemogen.Run(context.Background(), nemogen.Options{
		Dir:   dir,
		Roots: []string{"./other"},
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "other", annotationDependencyFileName)
	before := mustRead(t, path)
	if _, err := Run(context.Background(), Options{
		Dir:   dir,
		Roots: []string{"."},
	}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, mustRead(t, path)) {
		t.Fatal("IoC replaced an unselected package's annotation import input")
	}
}

func TestAnnotationImportRefusesForeignDestinations(t *testing.T) {
	for _, name := range []string{"source", "directory", "symlink"} {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, fixtureSource(t, "source-annotations/shared-import/main.go.tmpl"))
			path := filepath.Join(dir, annotationDependencyFileName)
			const foreign = "package main\n"
			switch name {
			case "source":
				write(t, path, foreign)
			case "directory":
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				target := filepath.Join(t.TempDir(), "target.go")
				write(t, target, foreign)
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("symlink creation unavailable: %v", err)
				}
			}
			if _, err := Run(context.Background(), Options{
				Dir:     dir,
				Inspect: true,
			}); err == nil || !strings.Contains(err.Error(), "annotation import") {
				t.Fatalf("foreign annotation import destination accepted: %v", err)
			}
			if name == "source" && string(mustRead(t, path)) != foreign {
				t.Fatal("read-only inspection modified a foreign file")
			}
		})
	}
}

func requireSharedAnnotationImport(t *testing.T, dir string) []byte {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "zz*annotations*.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "zz_annotations.import.gen.go")
	if len(files) != 1 || files[0] != want {
		t.Fatalf("annotation import artifacts = %v, want only %s", files, want)
	}
	content, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if !sourceannotation.DependencyGenerator.Owns(content) {
		t.Fatal("shared artifact does not use the source compiler's canonical leading notice")
	}
	return content
}

func generateNemoAnnotations(ctx context.Context, dir string, check bool) error {
	_, err := nemogen.Run(ctx, nemogen.Options{
		Dir:   dir,
		Check: check,
	})
	return err
}

func generateIOCAnnotations(ctx context.Context, dir string, check bool) error {
	_, err := Run(ctx, Options{
		HTTP:  &httpTestBackend{},
		Dir:   dir,
		Check: check,
	})
	return err
}

func TestHTTPBuiltinCatalogSharedAcrossGenerators(t *testing.T) {
	for _, test := range []struct {
		name       string
		generators []annotationGenerationFunc
	}{
		{
			name:       "nemo first",
			generators: []annotationGenerationFunc{generateNemoAnnotations, generateIOCAnnotations},
		},
		{
			name:       "ioc first",
			generators: []annotationGenerationFunc{generateIOCAnnotations, generateNemoAnnotations},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := fixture(t, fixtureSource(t, "source-annotations/shared-import/main.go.tmpl"))
			write(t, filepath.Join(dir, "http.go"), fixtureSource(t, "source-annotations/shared-import/http.go.tmpl"))
			for _, generate := range test.generators {
				if err := generate(context.Background(), dir, false); err != nil {
					t.Fatal(err)
				}
			}
			original := requireSharedAnnotationImport(t, dir)
			for _, generate := range test.generators {
				if err := generate(context.Background(), dir, true); err != nil {
					t.Fatalf("shared builtin output differs by generator: %v", err)
				}
			}
			if !bytes.Equal(original, requireSharedAnnotationImport(t, dir)) {
				t.Fatal("read-only checks changed the shared import file")
			}
		})
	}
}
