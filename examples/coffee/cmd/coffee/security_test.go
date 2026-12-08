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
	"testing"

	env "github.com/longxi-go/gosr/pkg/environment"
	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
	managed "github.com/longxi-go/ioc/pkg/context"
	nemoenv "github.com/longxi-go/nemo/pkg/environment"
	"github.com/longxi-go/nemo/pkg/maptypes"
	"github.com/longxi-go/nemo/pkg/source"
)

// Test-only credentials are never part of application configuration. The fixed
// minimum-cost hash avoids expensive per-test setup without weakening production
// hash generation, which uses bcrypt.DefaultCost through cmd/passwordhash.
const testPassword = "coffee-test-password"

const testHash = "$2a$04$4NlKvOGwhOaCWg/1G.FQnOrU8dr.keoe9WQbXm3AwWTRerx.zvxBC"

func testSecurity(t *testing.T) managed.Option {
	t.Helper()
	users := make([]env.Value, 0, 3)
	for _, name := range []string{"manager", "cashier", "barista"} {
		users = append(users, env.Object(maptypes.ValueMap{
			"name":          env.String(name),
			"password-hash": env.String(testHash),
			"roles":         env.List(env.String(name)),
		}))
	}
	configurationSource, err := source.NewMap("test-security", maptypes.ValueMap{
		configuration.SecurityUsersKey: env.List(users...),
	})
	if err != nil {
		t.Fatal(err)
	}
	return managed.WithEnvironmentOptions(nemoenv.WithProviders(source.Static(configurationSource)))
}
