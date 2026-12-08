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
	"testing"
)

func TestPrincipalRolePermissions(t *testing.T) {
	cases := []struct {
		role    Role
		allowed []Permission
		denied  []Permission
	}{
		{
			Cashier,
			[]Permission{ReadOrders, CreateOrders, EditOrders, CancelOrders},
			[]Permission{PrepareOrders, ReadyOrders, CollectOrders, DeleteOrders},
		},
		{
			Barista,
			[]Permission{ReadOrders, PrepareOrders, ReadyOrders, CollectOrders},
			[]Permission{CreateOrders, EditOrders, CancelOrders, DeleteOrders},
		},
		{
			Manager,
			[]Permission{ReadOrders, CreateOrders, EditOrders, CancelOrders, PrepareOrders, ReadyOrders, CollectOrders, DeleteOrders},
			nil,
		},
	}
	for _, tc := range cases {
		t.Run(string(tc.role), func(t *testing.T) {
			principal, err := NewPrincipal("operator", tc.role)
			if err != nil {
				t.Fatal(err)
			}
			if principal.ActorID() != "operator" {
				t.Fatal(principal.ActorID())
			}
			for _, permission := range tc.allowed {
				if !principal.Allows(permission) {
					t.Errorf("denied %s", permission)
				}
			}
			for _, permission := range tc.denied {
				if principal.Allows(permission) {
					t.Errorf("granted %s", permission)
				}
			}
			if principal.Allows(Permission("unknown")) {
				t.Fatal("unknown permission granted")
			}
		})
	}
}

func TestPrincipalRejectsInvalidIdentityAndRoles(t *testing.T) {
	for _, name := range []string{"", " spaced", "name\n", "basic:colon"} {
		if _, err := NewPrincipal(name, Cashier); err == nil {
			t.Fatalf("accepted identity %q", name)
		}
	}
	for _, roles := range [][]Role{
		nil,
		{
			Role(""),
		},
		{
			Role("root"),
		},
		{
			Cashier,
			Role("root"),
		},
	} {
		if _, err := NewPrincipal("operator", roles...); err == nil {
			t.Fatalf("accepted roles %v", roles)
		}
	}
}

func TestPrincipalContextPreservesCancellationAndRejectsAnonymousCalls(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	roles := []Role{Cashier}
	principal, err := NewPrincipal("operator", roles...)
	if err != nil {
		t.Fatal(err)
	}
	roles[0] = Manager
	authenticated := WithPrincipal(ctx, principal)
	restored, ok := PrincipalFrom(authenticated)
	if !ok || restored.ActorID() != "operator" || restored.Allows(DeleteOrders) {
		t.Fatal("principal did not retain independent policy")
	}
	if err := Require(authenticated, CreateOrders); err != nil {
		t.Fatal(err)
	}
	if err := Require(authenticated, DeleteOrders); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if err := Require(context.Background(), ReadOrders); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
	//nolint:staticcheck // Exercise the explicit nil-input guard at this lookup boundary.
	if _, ok := PrincipalFrom(nil); ok {
		t.Fatal("nil context authenticated")
	}
	if _, ok := PrincipalFrom(WithPrincipal(ctx, Principal{})); ok {
		t.Fatal("zero principal authenticated")
	}
	cancel()
	if err := Require(authenticated, ReadOrders); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
