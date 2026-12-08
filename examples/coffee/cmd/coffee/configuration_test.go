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

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/longxi-go/ioc/examples/coffee/internal/application"
	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
	"github.com/longxi-go/ioc/examples/coffee/internal/security"
	managed "github.com/longxi-go/ioc/pkg/context"
)

func TestExplicitYAMLProvidesNestedSecurityRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "security.yml")
	document := "cafe:\n  security:\n    users:\n      - name: operator\n        password-hash: '" + testHash + "'\n        roles: [manager]\n"
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	option, err := configurationOption(path)
	if err != nil {
		t.Fatal(err)
	}
	app, err := application.Start(t.Context(), IOCGinRoutes(), option, managed.WithProperties(map[string]string{
		configuration.DatabaseKey: filepath.Join(t.TempDir(), "configured.db"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	verifier, err := app.Context.GetBean[security.Verifier](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	principal, err := verifier.Authenticate(t.Context(), "operator", testPassword)
	if err != nil || principal.ActorID() != "operator" {
		t.Fatal(principal, err)
	}
}

func TestMissingExplicitConfigurationFailsStartup(t *testing.T) {
	option, err := configurationOption(filepath.Join(t.TempDir(), "missing.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = application.Start(t.Context(), IOCGinRoutes(), option)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("required configuration was not enforced", err)
	}
}
