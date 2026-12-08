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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/examples/coffee/internal/model"
	"github.com/longxi-go/ioc/examples/coffee/internal/observation"
	"github.com/longxi-go/ioc/examples/coffee/internal/security"
	"github.com/longxi-go/ioc/examples/coffee/internal/service"
	"github.com/longxi-go/ioc/pkg/bean"
	managed "github.com/longxi-go/ioc/pkg/context"
)

func TestAuthenticationRejectsBeforePayloadParsing(t *testing.T) {
	app := start(t, filepath.Join(t.TempDir(), "authentication.db"), false, false)
	request := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader("not-json"))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	app.Router().ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("authentication must precede Controller decoding: status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("WWW-Authenticate") == "" {
		t.Fatal("missing Basic authentication challenge")
	}
}

// asRole is deliberately confined to test requests. Application code only
// derives Principals from its selected Verifier and never trusts role headers.
func asRole(handler http.Handler, role, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if role != "" {
		request.SetBasicAuth(role, testPassword)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestAuthenticationFailuresAndPublicEntries(t *testing.T) {
	app := start(t, filepath.Join(t.TempDir(), "denied.db"), false, false)
	for _, authorization := range []string{"", "Bearer caller-secret", "Basic invalid"} {
		request := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader("invalid-json"))
		request.Header.Set("Authorization", authorization)
		request.Header.Set("X-Role", "manager")
		response := httptest.NewRecorder()
		app.Router().ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized || response.Header().Get("WWW-Authenticate") == "" {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	}
	for _, path := range []string{"/api/menu", "/assets/style.css"} {
		response := asRole(app.Router(), "", http.MethodGet, path, "")
		if response.Code != http.StatusOK {
			t.Fatal(path, response.Code)
		}
	}
	response := asRole(app.Router(), "", http.MethodGet, "/", "")
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Header().Get("Content-Type"), "text/html") {
		t.Fatal("HTML authentication policy", response.Code, response.Body.String())
	}
	response = asRole(app.Router(), "manager", http.MethodGet, "/", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Header().Get("Content-Type"), "text/html") {
		t.Fatal("authenticated HTML entry", response.Code, response.Body.String())
	}
	response = asRole(app.Router(), "manager", http.MethodGet, "/api/orders", "")
	var page model.Page
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || page.Total != 0 {
		t.Fatal("denied call mutated orders", page, err)
	}
}

func TestRolesGuardWorkflowAndRetainVersion(t *testing.T) {
	var delivered []string
	wrap := func(_ context.Context, value any) (any, error) {
		return &traceSink{
			next:  value.(observation.AuditSink),
			trace: &delivered,
		}, nil
	}
	app := start(t, filepath.Join(t.TempDir(), "roles.db"), false, false,
		managed.WithDecorator(bean.Decorator{
			Contract: gs.Contract("github.com/longxi-go/ioc/examples/coffee/internal/observation.AuditSink"),
			Wrap:     wrap,
		}))
	create := `{"customer":"Ada","coffee":"latte","quantity":1}`
	for index, step := range []struct {
		role, method, path, body string
		want                     int
	}{
		{
			"barista",
			"POST",
			"/api/orders",
			create,
			403,
		},
		{
			"cashier",
			"POST",
			"/api/orders",
			create,
			201,
		},
		{
			"cashier",
			"POST",
			"/api/orders/1/prepare",
			`{"version":1}`,
			403,
		},
		{
			"barista",
			"POST",
			"/api/orders/1/prepare",
			`{"version":1}`,
			200,
		},
		{
			"cashier",
			"POST",
			"/api/orders/1/ready",
			`{"version":2}`,
			403,
		},
		{
			"barista",
			"POST",
			"/api/orders/1/ready",
			`{"version":2}`,
			200,
		},
		{
			"barista",
			"POST",
			"/api/orders/1/collect",
			`{"version":3}`,
			200,
		},
		{
			"cashier",
			"POST",
			"/api/orders",
			create,
			201,
		},
		{
			"barista",
			"POST",
			"/api/orders/2/cancel",
			`{"version":1}`,
			403,
		},
		{
			"cashier",
			"POST",
			"/api/orders/2/cancel",
			`{"version":1}`,
			200,
		},
		{
			"cashier",
			"DELETE",
			"/api/orders/2?version=2",
			"",
			403,
		},
		{
			"manager",
			"DELETE",
			"/api/orders/2?version=2",
			"",
			204,
		},
	} {
		response := asRole(app.Router(), step.role, step.method, step.path, step.body)
		if response.Code != step.want {
			t.Fatalf("%s %s %s =%d want=%d %s", step.role, step.method, step.path, response.Code, step.want, response.Body.String())
		}
		expectedEvents := []int{0, 1, 1, 2, 2, 3, 4, 5, 5, 6, 6, 7}
		if len(delivered) != expectedEvents[index] {
			t.Fatalf("%s %s emitted %d committed events, want %d", step.role, step.path, len(delivered), expectedEvents[index])
		}

	}
	response := asRole(app.Router(), "cashier", "GET", "/api/orders/1", "")
	var order model.Order
	if err := json.Unmarshal(response.Body.Bytes(), &order); err != nil || order.Version != 4 || order.Status != model.Collected {
		t.Fatal("rejected calls changed workflow", order, err)
	}
}

func TestManagedServiceAuthorizationWithoutHTTP(t *testing.T) {
	app := start(t, filepath.Join(t.TempDir(), "service-auth.db"), false, false)
	orders, err := app.Context.GetBean[model.Orders](t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = orders.Create(t.Context(), model.Details{
		Customer: "Ada",
		Coffee:   "latte",
		Quantity: 1,
	}); !errors.Is(err, security.ErrUnauthenticated) {
		t.Fatal("service bypass", err)
	}
	cashier, err := security.NewPrincipal("cashier", security.Cashier)
	if err != nil {
		t.Fatal(err)
	}
	authenticated := security.WithPrincipal(t.Context(), cashier)
	if _, err = orders.Delete(authenticated, model.Mutation{
		ID:      1,
		Version: 1,
	}); !errors.Is(err, security.ErrForbidden) {
		t.Fatal("service authorization", err)
	}
	if _, err = app.Context.GetBean[*service.Service](t.Context()); err == nil {
		t.Fatal("raw service exposed alongside proxy")
	}
	page, err := orders.List(authenticated, model.Query{
		Limit: model.DefaultLimit,
	})
	if err != nil || page.Total != 0 {
		t.Fatal(page, err)
	}
	cancelled, cancel := context.WithCancel(authenticated)
	cancel()
	if _, err = orders.List(cancelled, model.Query{
		Limit: model.DefaultLimit,
	}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
}
