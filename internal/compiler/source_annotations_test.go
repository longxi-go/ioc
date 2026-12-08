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

func TestSourceAnnotationsCoexistWithoutExecutingSchemaInit(t *testing.T) {
	dir := fixture(t, fixtureSource(t, "source-annotations/main.go.tmpl"))
	write(t, filepath.Join(dir, "schemas", "schema.go"), fixtureSource(t, "source-annotations/schema.go.tmpl"))
	report, err := Run(context.Background(), Options{
		Dir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Definitions) != 2 {
		t.Fatalf("definitions = %#v", report.Definitions)
	}
	var exposed bool
	for _, definition := range report.Definitions {
		for _, contract := range definition.Contracts {
			if string(contract) == "example.org/app/schemas.Service" {
				exposed = true
			}
		}
	}
	if !exposed {
		t.Fatal("annotation-only alias did not expose the original imported interface")
	}
}

func TestRemovedSourceSpellingsFailWithLocation(t *testing.T) {
	for _, old := range []string{"+nemo:config:prefix=app", "+ioc:bean", "+ioc:component", "+at:ioc:bean", "+at:ioc:controller", "+at:ioc:http:get=/healthz"} {
		t.Run(old, func(t *testing.T) {
			dir := fixture(t, "package main\n// "+old+"\nfunc New()int{return 1}\nfunc main(){}\n")
			_, err := Run(context.Background(), Options{
				Dir: dir,
			})
			if err == nil || !strings.Contains(err.Error(), "main.go:") {
				t.Fatalf("removed syntax accepted or missing position: %v", err)
			}
		})
	}
}

func TestHTTPBuiltinRegistersControllerWithoutImport(t *testing.T) {
	dir := fixture(t, `package main
// +at:http:Controller
type Controller struct{}
func main() {}
`)
	report, err := Run(context.Background(), Options{
		Dir: dir,
	})
	if err != nil || len(report.Definitions) != 1 || report.Definitions[0].Name != "Controller" {
		t.Fatalf("builtin Controller registration: %#v %v", report, err)
	}
}

func TestPublishedAnnotationSchemaFreshness(t *testing.T) {
	library, path := libraryFixture(t)
	write(t, filepath.Join(library, "main.go"), "// +annotation:import:alias=audit,path=\"example.org/library/schema\"\npackage library\n// +at:custom:audit.Audited\n// +at:ioc:Component\ntype Public struct{}\n")
	source := "package schema\n// +at:annotation:Definition\n// +at:annotation:Target={struct}\ntype Audited struct{}\n"
	schemaPath := filepath.Join(library, "schema", "schema.go")
	write(t, schemaPath, source)
	if _, err := Run(context.Background(), Options{
		Dir:     library,
		Library: true,
	}); err != nil {
		t.Fatal(err)
	}
	app := fixture(t, "package main\nfunc main(){}\n")
	write(t, filepath.Join(app, "go.mod"), string(mustRead(t, filepath.Join(app, "go.mod")))+"require "+path+" v1.2.3\nreplace "+path+" => "+library+"\n")
	if _, err := Run(context.Background(), Options{
		Dir: app,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), Options{
		Dir:   app,
		Check: true,
	}); err != nil {
		t.Fatalf("unchanged consumer schema publication check: %v", err)
	}
	write(t, schemaPath, source+"\n// changed schema source\n")
	if _, err := Run(context.Background(), Options{
		Dir: app,
	}); err == nil || !strings.Contains(err.Error(), "annotation source freshness") {
		t.Fatalf("changed external schema accepted: %v", err)
	}
}

func TestWorkspaceIgnoresUnreferencedUnpublishedApplication(t *testing.T) {
	app := fixture(t, "package main\nfunc main(){}\n")
	unrelated := fixture(t, "package main\nfunc main(){}\n")
	mod := string(mustRead(t, filepath.Join(unrelated, "go.mod")))
	write(t, filepath.Join(unrelated, "go.mod"), strings.ReplaceAll(mod, "example.org/app", "example.org/unrelated"))
	write(t, filepath.Join(unrelated, "internal/service/service.go"), "package service\n// +at:ioc:Component\ntype Service struct{}\n")
	work := filepath.Join(t.TempDir(), "go.work")
	write(t, work, "go 1.27.0\nuse (\n"+app+"\n"+unrelated+"\n)\n")
	t.Setenv("GOWORK", work)
	report, err := Run(context.Background(), Options{
		Dir: app,
	})
	if err != nil || len(report.Definitions) != 0 {
		t.Fatalf("unreferenced application affected composition: %#v, %v", report, err)
	}
}

func TestWorkspaceImportedUnpublishedLibraryStillFails(t *testing.T) {
	library, path := libraryFixture(t)
	app := fixture(t, "package main\nimport _ \"example.org/library\"\nfunc main(){}\n")
	work := filepath.Join(t.TempDir(), "go.work")
	write(t, work, "go 1.27.0\nuse (\n"+app+"\n"+library+"\n)\n")
	t.Setenv("GOWORK", work)
	if _, err := Run(context.Background(), Options{
		Dir: app,
	}); err == nil || !strings.Contains(err.Error(), "no ioc/module.json") || !strings.Contains(err.Error(), path) {
		t.Fatalf("imported unpublished library accepted: %v", err)
	}
}

func TestOrderAcceptsGoIntegerLiterals(t *testing.T) {
	for _, tc := range []struct {
		literal string
		want    int
	}{
		{
			"0x10",
			16,
		},
		{
			"1_024",
			1024,
		},
		{
			"-0b10",
			-2,
		},
		{
			"0o17",
			15,
		},
	} {
		t.Run(tc.literal, func(t *testing.T) {
			dir := fixture(t, "package main\n// +at:ioc:Bean\n// +at:ioc:Order="+tc.literal+"\nfunc New()int{return 1}\nfunc main(){}\n")
			report, err := Run(context.Background(), Options{
				Dir: dir,
			})
			if err != nil || len(report.Definitions) != 1 || report.Definitions[0].Order != tc.want {
				t.Fatalf("order %s = %#v, %v", tc.literal, report, err)
			}
		})
	}
}

func TestListenRequiresConcreteMethodDeclaration(t *testing.T) {
	dir := fixture(t, "package main\ntype Listener interface {\n// +at:ioc:Listen\nOnEvent()\n}\nfunc main(){}\n")
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err == nil || !strings.Contains(err.Error(), "receiver method") {
		t.Fatalf("interface listener annotation silently ignored: %v", err)
	}
}

func TestAnnotationDependencyOutputRequiresReferencesOrPriorOwnership(t *testing.T) {
	dir := fixture(t, "package main\nfunc main(){}\n")
	report, err := Run(context.Background(), Options{
		Dir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, annotationDependencyFileName)
	for _, file := range report.Files {
		if file == path {
			t.Fatal("annotation-free first generation emitted dependency file")
		}
	}
	write(t, filepath.Join(dir, "main.go"), "package main\n// +at:ioc:Component\ntype Service struct{}\nfunc main(){}\n")
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mustRead(t, path)), portableAnnotations) {
		t.Fatal("referenced schema dependency not retained")
	}
	write(t, filepath.Join(dir, "main.go"), "package main\nfunc main(){}\n")
	if _, err := Run(context.Background(), Options{
		Dir: dir,
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mustRead(t, path)), portableAnnotations) {
		t.Fatal("removed annotation left stale schema import")
	}
}

func TestOwnSchemaPackagePublicationStaysFreshAcrossGeneration(t *testing.T) {
	library, _ := libraryFixture(t)
	write(t, filepath.Join(library, "main.go"), fixtureSource(t, "source-annotations/own-schema.go.tmpl"))
	options := Options{
		Dir:     library,
		Library: true,
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	options.Check = true
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatalf("unchanged own schema publication stale: %v", err)
	}
}
