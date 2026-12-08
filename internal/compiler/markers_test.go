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
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	core "github.com/longxi-go/gosr/pkg/annotation"
)

func TestMarkersStrictAndFunctionAdapter(t *testing.T) {
	src := fixtureSource(t, "function-markers/fixture.go.tmpl")
	f, err := parser.ParseFile(token.NewFileSet(), "fixture.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readMarkers(nil, f.Decls[0].(*ast.FuncDecl).Doc, declarationTarget)
	if err != nil {
		t.Fatal(err)
	}
	if !got.flag(markerBean) || !got.flag(markerPrimary) || got.one("name") != "service" {
		t.Fatalf("wrong markers: %#v", got)
	}
	for _, marker := range []string{"+ioc:unknown", "+at:ioc:Scope=", "+at:ioc:Inject"} {
		_, err := readMarkers(nil, &ast.CommentGroup{
			List: []*ast.Comment{
				{
					Text: "// " + marker,
				},
			},
		}, declarationTarget)
		if err == nil {
			t.Errorf("accepted %s", marker)
		}
	}
}

func TestParameterMarkerQualifiersUseStructuredRegistryGrammar(t *testing.T) {
	a, err := readMarkers(nil, &ast.CommentGroup{
		List: []*ast.Comment{
			{
				Text: "// +at:ioc:Param:parameter=read,name=readDB,qualifiers={sql,read}",
			},
		},
	}, declarationTarget)
	if err != nil {
		t.Fatal(err)
	}
	binding := a.parameters[0]
	if binding.Parameter != "read" || binding.Name != "readDB" || len(binding.Qualifiers) != 2 {
		t.Fatal(binding)
	}
}

// Metadata values on marker/naming schemas must not become domain attributes.
func TestImplicitValueDoesNotChangeBeanSelectors(t *testing.T) {
	for _, test := range []struct {
		source, marker, value string
	}{
		{
			"+at:ioc:Primary=maybe",
			markerPrimary,
			"maybe",
		},
		{
			"+at:ioc:Bean=surprise",
			markerBean,
			"surprise",
		},
	} {
		group := &ast.CommentGroup{
			List: []*ast.Comment{
				{
					Text: "// " + test.source,
				},
			},
		}
		got, err := readMarkers(nil, group, declarationTarget)
		if err != nil {
			t.Fatal(err)
		}
		if !got.flag(test.marker) || got.one("name") != "" {
			t.Fatalf("metadata changed domain selection: %#v", got)
		}
		if len(got.usages) != 1 || attributeText(got.usages[0], core.ValueAttribute) != test.value || !attributePresent(got.usages[0], core.ValueAttribute) {
			t.Fatalf("implicit value metadata was lost: %#v", got.usages)
		}
	}
}
