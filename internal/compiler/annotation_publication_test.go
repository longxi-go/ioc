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

	core "github.com/longxi-go/gosr/pkg/annotation"
	iocannotation "github.com/longxi-go/gosr/pkg/annotation/ioc"
)

func TestPublicationRetainsConsultedGeneratedSchemaDeclaration(t *testing.T) {
	library, path := libraryFixture(t)
	write(t, filepath.Join(library, "main.go"), fixtureSource(t, "source-annotations/generated-scalar/library.go.tmpl"))
	write(t, filepath.Join(library, "schema/schema.go"), fixtureSource(t, "source-annotations/generated-scalar/schema.go.tmpl"))
	generatedPath := filepath.Join(library, "schema/zz_scalar.gen.go")
	declaration := fixtureSource(t, "source-annotations/generated-scalar/scalar.go.tmpl")
	write(t, generatedPath, declaration)
	if _, err := Run(context.Background(), Options{
		Dir:     library,
		Library: true,
	}); err != nil {
		t.Fatal(err)
	}
	app := fixture(t, "package main\nfunc main(){}\n")
	write(t, filepath.Join(app, "go.mod"), string(mustRead(t, filepath.Join(app, "go.mod")))+"require "+path+" v1.2.3\nreplace "+path+" => "+library+"\n")
	options := Options{
		Dir: app,
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatalf("unchanged generated schema declaration rejected: %v", err)
	}
	options.Check = true
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatalf("unchanged generated schema declaration is stale: %v", err)
	}
	write(t, generatedPath, declaration+"\n// Changed consulted declaration input.\n")
	if _, err := Run(context.Background(), options); err == nil || !strings.Contains(err.Error(), "annotation source freshness") {
		t.Fatalf("changed generated schema declaration accepted: %v", err)
	}
}

func TestPublicationPreservesBuiltinBindings(t *testing.T) {
	library, path := libraryFixture(t)
	sourcePath := filepath.Join(library, "main.go")
	source := strings.ReplaceAll(string(mustRead(t, sourcePath)), "+at:ioc:Component", "+at:framework:Component")
	write(t, sourcePath, source)
	bindings := []core.Builtin{
		{
			Namespace: "framework",
			Definition: core.Identity{
				PackagePath: iocannotation.PackagePath,
				Name:        iocannotation.ComponentName,
			},
		},
	}
	if _, err := Run(context.Background(), Options{
		Dir:      library,
		Library:  true,
		Builtins: bindings,
	}); err != nil {
		t.Fatal(err)
	}
	app := fixture(t, "package main\nfunc main(){}\n")
	modPath := filepath.Join(app, "go.mod")
	write(t, modPath, string(mustRead(t, modPath))+"require "+path+" v1.2.3\nreplace "+path+" => "+library+"\n")
	options := Options{
		Dir:      app,
		Builtins: bindings,
	}
	report, err := Run(context.Background(), options)
	if err != nil || len(report.Definitions) != 3 {
		t.Fatalf("consume publication with builtin catalog: %#v %v", report, err)
	}
	options.Check = true
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
}
