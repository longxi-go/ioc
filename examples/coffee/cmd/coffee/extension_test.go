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
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/examples/coffee/internal/application"
	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
	"github.com/longxi-go/ioc/examples/coffee/internal/security"
	"github.com/longxi-go/ioc/pkg/bean"
	"github.com/longxi-go/ioc/pkg/catalog"
	managed "github.com/longxi-go/ioc/pkg/context"
)

const verifierContract = gs.Contract("github.com/longxi-go/ioc/examples/coffee/internal/security.Verifier")

type testVerifier struct{}

func (testVerifier) Authenticate(ctx context.Context, name, password string) (security.Principal, error) {
	if err := ctx.Err(); err != nil {
		return security.Principal{}, err
	}
	if name != "external" || password != testPassword {
		return security.Principal{}, security.ErrUnauthenticated
	}
	return security.NewPrincipal("external-account", security.Manager)
}

func TestCustomVerifierSuppressesLocalAccountFallback(t *testing.T) {
	// Clone the generated definition-only catalog, then contribute an independent
	// user implementation. No mutation of the process catalog leaks to other tests.
	plan, registrations, err := catalog.Default().Snapshot("")
	if err != nil {
		t.Fatal(err)
	}
	id := "test.external-verifier"
	registrations = append(registrations, bean.Registration{
		Definition: gs.BeanDefinition{
			ID:        id,
			Name:      "externalVerifier",
			Contracts: []gs.Contract{verifierContract},
			Scope:     gs.Singleton,
		},
		Create: func(context.Context, bean.Ports) (any, error) {
			return testVerifier{}, nil
		},
	})
	local := catalog.New()
	local.Contribute(bean.Batch{
		ID:            "custom-verifier-test",
		Schema:        bean.SchemaVersion,
		Registrations: registrations,
	})
	plan.DefinitionIDs = append(plan.DefinitionIDs, id)
	local.Install(plan)
	app, err := application.Start(t.Context(), IOCGinRoutes(), managed.WithCatalog(local), managed.WithProperties(map[string]string{
		configuration.DatabaseKey: filepath.Join(t.TempDir(), "custom.db"),
	}))
	if err != nil {
		t.Fatal("custom verifier must not require local users", err)
	}
	defer func() {
		if err := app.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	report, err := app.Context.ConditionReport()
	if err != nil {
		t.Fatal(err)
	}
	excluded := false
	for _, candidate := range report.Candidates {
		if candidate.Bean == "github.com/longxi-go/ioc/examples/coffee/internal/security.NewVerifier" && candidate.Outcome != bean.Accepted {
			excluded = true
		}
	}
	if !excluded {
		t.Fatal("default verifier was not excluded")
	}
	response := asRole(app.Router(), "external", http.MethodGet, "/api/orders", "")
	if response.Code != http.StatusOK {
		t.Fatal(response.Code, response.Body.String())
	}
}

func TestMissingLocalAccountsRejectsStartup(t *testing.T) {
	_, err := application.Start(t.Context(), IOCGinRoutes(), managed.WithProperties(map[string]string{
		configuration.DatabaseKey: filepath.Join(t.TempDir(), "missing-users.db"),
	}))
	if !errors.Is(err, security.ErrInvalidConfiguration) {
		t.Fatal("unconfigured authentication admitted", err)
	}
}
