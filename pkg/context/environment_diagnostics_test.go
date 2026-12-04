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

package context_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	env "github.com/longxi-go/gosr/pkg/environment"
	"github.com/longxi-go/ioc/pkg/catalog"
	managed "github.com/longxi-go/ioc/pkg/context"
)

func TestProcessEnvironmentFailureDiagnostics(t *testing.T) {
	const name = "IOC_DIAGNOSTIC_ BAD\t"
	t.Setenv(name, "private-environment-value")
	app, err := managed.NewApplicationContext(context.Background(), managed.WithCatalog(catalog.New()))
	var detail *env.Error
	if app != nil || !errors.As(err, &detail) ||
		!errors.Is(err, &env.Error{
			Code: env.InvalidState,
		}) ||
		!errors.Is(err, &env.Error{
			Code: env.InvalidKey,
		}) {
		t.Fatal("environment bootstrap failure identity was lost", err)
	}
	if detail.Origin.Source != "ioc.process" || detail.Origin.Resource != "os.Environ" ||
		!strings.Contains(err.Error(), strconv.Quote(name)) ||
		strings.Contains(err.Error(), "private-environment-value") || strings.ContainsAny(err.Error(), "\t\n") {
		t.Fatalf("missing or unsafe application bootstrap diagnostic: %v", err)
	}
}
