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
	"strings"
	"testing"
)

func TestHTTPBuiltinReferenceForms(t *testing.T) {
	for _, form := range []string{"short", "canonical", "custom alias", "full path"} {
		t.Run(form, func(t *testing.T) {
			source := fixtureTemplate(t, "http-controller/main.go.tmpl", httpControllerFixture{
				Route: "+at:http:web.GetMapping=/healthz/",
			})
			switch form {
			case "short":
				source = strings.Replace(source, httpAnnotationImport, "", 1)
				source = strings.ReplaceAll(source, "+at:http:web.", "+at:http:")
				for _, name := range []string{"Request", "Get", "Post"} {
					source = strings.ReplaceAll(source, "+at:http:"+name+"Mapping", "+at:http:"+name)
				}
			case "canonical":
				source = strings.Replace(source, httpAnnotationImport, "", 1)
				source = strings.ReplaceAll(source, "+at:http:web.", "+at:http:")
			case "custom alias":
				source = strings.Replace(source, "alias=web,", "alias=endpoints,", 1)
				source = strings.ReplaceAll(source, "+at:http:web.", "+at:http:endpoints.")
			case "full path":
				source = strings.Replace(source, httpAnnotationImport, "", 1)
				source = strings.ReplaceAll(source, "+at:http:web.", "+at:http:github.com/longxi-go/gosr/pkg/annotation/http.")
			}
			dir := fixture(t, source)
			backend := &httpTestBackend{}
			options := Options{
				Dir:  dir,
				HTTP: backend,
			}
			if _, err := Run(context.Background(), options); err != nil {
				t.Fatal(err)
			}
			if len(backend.packages) != 1 || len(backend.packages[0].Controllers) != 1 {
				t.Fatalf("HTTP models = %#v", backend.packages)
			}
			controller := backend.packages[0].Controllers[0]
			if controller.Definition.Name != "health" || len(controller.Routes) != 1 ||
				controller.Routes[0].Method != "GET" || controller.Routes[0].Path != "/api/v1/healthz/" {
				t.Fatalf("controller = %#v", controller)
			}
			options.Check = true
			if _, err := Run(context.Background(), options); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestHTTPBuiltinAliasDuplicateRejected(t *testing.T) {
	source := fixtureTemplate(t, "http-controller/main.go.tmpl", httpControllerFixture{
		Route: "+at:http:web.GetMapping=/healthz/",
	})
	source = strings.Replace(source, "// +at:http:web.Controller:name=health,aliases={probe}",
		"// +at:http:Controller:name=health\n// +at:http:github.com/longxi-go/gosr/pkg/annotation/http.Controller:name=other", 1)
	dir := fixture(t, source)
	if _, err := Run(context.Background(), Options{
		Dir:  dir,
		HTTP: &httpTestBackend{},
	}); err == nil || !strings.Contains(err.Error(), "duplicate annotation") {
		t.Fatalf("duplicate Controller accepted or misdiagnosed: %v", err)
	}
}
