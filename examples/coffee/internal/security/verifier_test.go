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

package security

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
	"golang.org/x/crypto/bcrypt"
)

const testPassword = "test-only-password"

func testUser(t *testing.T) configuration.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return configuration.User{
		Name:         "operator",
		PasswordHash: string(hash),
		Roles:        []string{string(Cashier)},
	}
}

func TestVerifierAuthenticatesAndOwnsConfiguration(t *testing.T) {
	user := testUser(t)
	settings := &configuration.Settings{
		Security: configuration.Security{
			Users: []configuration.User{user},
		},
	}
	verifier, err := NewVerifier(settings)
	if err != nil {
		t.Fatal(err)
	}
	settings.Security.Users[0].PasswordHash = "changed"
	settings.Security.Users[0].Roles[0] = string(Manager)
	settings.Security.Users[0].Name = "changed"
	principal, err := verifier.Authenticate(context.Background(), "operator", testPassword)
	if err != nil || principal.ActorID() != "operator" || principal.Allows(DeleteOrders) {
		t.Fatalf("%v %v", principal, err)
	}
	for _, credentials := range [][2]string{
		{
			"operator",
			"wrong-secret",
		},
		{
			"unknown-actor",
			testPassword,
		},
		{
			"",
			testPassword,
		},
		{
			"operator",
			strings.Repeat("x", 73),
		},
	} {
		_, err := verifier.Authenticate(context.Background(), credentials[0], credentials[1])
		if !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("invalid credentials: %v", err)
		}
		for _, secret := range []string{credentials[0], credentials[1], user.PasswordHash} {
			if secret != "" && strings.Contains(err.Error(), secret) {
				t.Fatal("credential in authentication error")
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := verifier.Authenticate(ctx, "operator", testPassword); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestVerifierRejectsInvalidConfiguration(t *testing.T) {
	user := testUser(t)
	cases := []struct {
		name     string
		settings *configuration.Settings
	}{
		{
			"nil settings",
			nil,
		},
		{
			"no users",
			&configuration.Settings{},
		},
		{
			"duplicate users",
			&configuration.Settings{
				Security: configuration.Security{
					Users: []configuration.User{user, user},
				},
			},
		},
	}
	for _, mutation := range []struct {
		name string
		user configuration.User
	}{
		{
			"empty name",
			configuration.User{
				PasswordHash: user.PasswordHash,
				Roles:        user.Roles,
			},
		},
		{
			"invalid hash",
			configuration.User{
				Name:         user.Name,
				PasswordHash: "sensitive-invalid-hash",
				Roles:        user.Roles,
			},
		},
		{
			"invalid salt",
			configuration.User{
				Name:         user.Name,
				PasswordHash: strings.Replace(user.PasswordHash, "$04$", "$04$!", 1),
				Roles:        user.Roles,
			},
		},
		{
			"invalid cost delimiter",
			configuration.User{
				Name:         user.Name,
				PasswordHash: user.PasswordHash[:6] + "!" + user.PasswordHash[7:],
				Roles:        user.Roles,
			},
		},
		{
			"invalid salt alphabet",
			configuration.User{
				Name:         user.Name,
				PasswordHash: user.PasswordHash[:7] + "!" + user.PasswordHash[8:],
				Roles:        user.Roles,
			},
		},
		{
			"invalid checksum alphabet",
			configuration.User{
				Name:         user.Name,
				PasswordHash: user.PasswordHash[:59] + "!",
				Roles:        user.Roles,
			},
		},
		{
			"no roles",
			configuration.User{
				Name:         user.Name,
				PasswordHash: user.PasswordHash,
			},
		},
		{
			"unknown role",
			configuration.User{
				Name:         user.Name,
				PasswordHash: user.PasswordHash,
				Roles:        []string{"root"},
			},
		},
	} {
		cases = append(cases, struct {
			name     string
			settings *configuration.Settings
		}{
			mutation.name,
			&configuration.Settings{
				Security: configuration.Security{
					Users: []configuration.User{mutation.user},
				},
			},
		})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewVerifier(tc.settings); err == nil {
				t.Fatal("invalid security settings accepted")
			} else if strings.Contains(err.Error(), user.Name) || strings.Contains(err.Error(), user.PasswordHash) || strings.Contains(err.Error(), "sensitive-invalid-hash") {
				t.Fatal("configuration error leaks credential material")
			}
		})
	}
}

func TestVerifierSupportsConcurrentAuthentication(t *testing.T) {
	user := testUser(t)
	verifier, err := NewVerifier(&configuration.Settings{
		Security: configuration.Security{
			Users: []configuration.User{user},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			p, err := verifier.Authenticate(context.Background(), user.Name, testPassword)
			if err != nil || !p.Allows(CreateOrders) {
				t.Errorf("concurrent auth: %v", err)
			}
		})
	}
	workers.Wait()
}
