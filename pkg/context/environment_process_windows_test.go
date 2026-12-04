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

//go:build windows

package context_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/longxi-go/ioc/pkg/catalog"
	managed "github.com/longxi-go/ioc/pkg/context"
)

func TestWindowsEnvironmentBootstrap(t *testing.T) {
	t.Setenv("=D:", `D:\work`)
	t.Setenv("IOC_WINDOWS_VALUE", "${literal}=text")
	if !slices.Contains(os.Environ(), `=D:=D:\work`) {
		t.Fatal("Windows drive entry was not present in the process environment")
	}
	app, err := managed.NewApplicationContext(context.Background(), managed.WithCatalog(catalog.New()))
	if err != nil {
		t.Fatal("Windows drive entry rejected application bootstrap", err)
	}
	t.Cleanup(func() {
		if err := app.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	property, found, err := app.Environment().Lookup("ioc.windows.value")
	if err != nil || !found {
		t.Fatal("ordinary Windows environment value was lost", found, err)
	}
	if value, _ := property.Value.Scalar(); value != "${literal}=text" {
		t.Fatal("process text was interpreted as a placeholder or split incorrectly")
	}
}
