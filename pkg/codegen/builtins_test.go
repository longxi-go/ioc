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

package codegen

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/longxi-go/gosr/pkg/annotation"
	iocannotation "github.com/longxi-go/gosr/pkg/annotation/ioc"
)

func TestPublicFacadePreservesBuiltinBindings(t *testing.T) {
	dir := publicFixture(t)
	sourcePath := filepath.Join(dir, "main.go")
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	source = []byte(strings.ReplaceAll(string(source), "+at:ioc:Component", "+at:framework:Component"))
	writePublicFixture(t, dir, "main.go", source)
	options := Options{
		Dir: dir,
		Builtins: []annotation.Builtin{
			{
				Namespace: "framework",
				Definition: annotation.Identity{
					PackagePath: iocannotation.PackagePath,
					Name:        iocannotation.ComponentName,
				},
			},
		},
	}
	report, err := Inspect(context.Background(), options)
	if err != nil || len(report.Definitions) != 1 {
		t.Fatalf("inspect with builtin catalog: %#v %v", report, err)
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	options.Check = true
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
}
