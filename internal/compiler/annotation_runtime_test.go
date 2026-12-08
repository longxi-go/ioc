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
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/longxi-go/gosr/tools/pkg/annotation/generate"
)

func TestIOCConsumesIndependentlyGeneratedSchemaOwners(t *testing.T) {
	source := fixtureSource(t, "annotation-generation/main.go.tmpl")
	source = strings.Replace(source, "// +at:ioc:Component", "// +at:custom:policy.Marked:enabled=false\n// +at:custom:policy.Marked\n// +at:ioc:Component", 1)
	source = strings.Replace(source, "package main", "package main\n\n// +annotation:import:path=\"example.org/app/schema\"", 1)
	dir := fixture(t, source)
	write(t, filepath.Join(dir, "schema/defs.go"), fixtureSource(t, "annotation-runtime/schema.go.tmpl"))
	if _, err := generate.Run(context.Background(), generate.Options{
		Dir:   dir,
		Roots: []string{"./schema"},
	}); err != nil {
		t.Fatal(err)
	}
	owner := filepath.Join(dir, "schema", generate.FileName)
	before := string(mustRead(t, owner))
	options := Options{
		Dir: dir,
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	options.Check = true
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	if string(mustRead(t, owner)) != before {
		t.Fatal("IoC generator changed schema owner output")
	}
	command := exec.Command("go", "run", ".")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "memory true" {
		t.Fatalf("generated annotations changed conditions or injection: %v\n%s", err, output)
	}
}
