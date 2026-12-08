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
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/examples/coffee/internal/application"
	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
	"github.com/longxi-go/ioc/pkg/bean"
	managed "github.com/longxi-go/ioc/pkg/context"
)

func TestRequestCompletionIncludesAOPAttributionAndFinalHTTPStatus(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	app, err := application.Start(t.Context(), IOCGinRoutes(), testSecurity(t), managed.WithProperties(map[string]string{
		configuration.DatabaseKey: filepath.Join(t.TempDir(), "logs.db"),
	}), managed.WithDecorator(bean.Decorator{
		Contract: gs.Contract("*log/slog.Logger"),
		Wrap: func(context.Context, any) (any, error) {
			return logger, nil
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Close(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	for _, test := range []struct {
		role, method, path, body, actor string
		status                          int
	}{
		{
			"",
			"POST",
			"/api/orders",
			"credential-body-secret",
			"",
			401,
		},
		{
			"manager",
			"POST",
			"/api/orders",
			"invalid-body-secret",
			"manager",
			400,
		},
		{
			"barista",
			"POST",
			"/api/orders",
			`{"customer":"private-customer","coffee":"latte","quantity":1}`,
			"barista",
			403,
		},
		{
			"cashier",
			"POST",
			"/api/orders",
			`{"customer":"private-customer","coffee":"latte","quantity":1}`,
			"cashier",
			201,
		},
		{
			"",
			"GET",
			"/unknown-sensitive-path?token=private-query",
			"",
			"",
			404,
		},
	} {
		logs.Reset()
		response := asRole(app.Router(), test.role, test.method, test.path, test.body)
		if response.Code != test.status {
			t.Fatalf("response=%d want=%d", response.Code, test.status)
		}
		text := logs.String()
		decoder := json.NewDecoder(strings.NewReader(text))
		count := 0
		for {
			var record map[string]any
			if err := decoder.Decode(&record); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			if record["msg"] != "http.request" {
				continue
			}
			count++
			if record["status"] != float64(test.status) || record["actor"] != test.actor || record["request_id"] == "" {
				t.Fatal("incomplete request record", record)
			}
			if test.status != 404 && record["operation"] == "" {
				t.Fatal("AOP entry attribution missing", record)
			}
			if test.status == 404 && record["route"] != "unmatched" {
				t.Fatal("raw path logged", record)
			}
		}
		if count != 1 {
			t.Fatalf("request records=%d log=%s", count, text)
		}
		for _, secret := range []string{testPassword, "credential-body-secret", "invalid-body-secret", "private-customer", "private-query", "unknown-sensitive-path", "Authorization"} {
			if strings.Contains(text, secret) {
				t.Fatal("secret in log", secret)
			}
		}
	}
}
