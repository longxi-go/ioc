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
	"strings"
	"unicode"
)

const basicCredentialSeparator = ':'

// Principal retains a verified account and immutable role bits. It contains no
// credentials or borrowed configuration slices and is safe to copy across calls.
type Principal struct {
	actor string
	roles roleSet
}

// NewPrincipal validates server-owned identity and roles. Call it only after a
// credential verifier or another trusted authentication provider has succeeded;
// request parameters or asserted role headers are not authentication evidence.
func NewPrincipal(name string, roles ...Role) (Principal, error) {
	if !validActor(name) || len(roles) == 0 {
		return Principal{}, errInvalidPrincipal
	}
	var assignedRoles roleSet
	for _, role := range roles {
		switch role {
		case Cashier:
			assignedRoles |= cashierRole
		case Barista:
			assignedRoles |= baristaRole
		case Manager:
			assignedRoles |= managerRole
		default:
			return Principal{}, errInvalidPrincipal
		}
	}
	return Principal{
		actor: name,
		roles: assignedRoles,
	}, nil
}

func validActor(name string) bool {
	if name == "" || strings.TrimSpace(name) != name {
		return false
	}
	for _, character := range name {
		// Basic credentials separate user and password with a colon; controls must
		// never become actor identifiers in access logs or downstream audit records.
		if character == basicCredentialSeparator || unicode.IsControl(character) {
			return false
		}
	}
	return true
}

// ActorID is the verified account identifier, never its password or hash.
func (p Principal) ActorID() string {
	return p.actor
}

// Allows rejects zero Principals and unknown permissions by default.
func (p Principal) Allows(permission Permission) bool {
	return p.actor != "" && p.roles.allows(permission)
}

type principalKey struct{}

// WithPrincipal derives ctx without replacing its cancellation or AOP ownership.
// The caller must obtain principal from trusted authentication; ctx is non-nil.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

// PrincipalFrom distinguishes verified identity from a missing or zero value.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	if ctx == nil {
		return Principal{}, false
	}
	principal, ok := ctx.Value(principalKey{}).(Principal)
	return principal, ok && principal.actor != "" && principal.roles != 0
}

// Require checks cancellation before permission. Missing identity and denied
// permission remain separate causes for the HTTP boundary's 401/403 policy.
func Require(ctx context.Context, permission Permission) error {
	if ctx == nil {
		return ErrUnauthenticated
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	principal, found := PrincipalFrom(ctx)
	if !found {
		return ErrUnauthenticated
	}
	if !principal.Allows(permission) {
		return ErrForbidden
	}
	return nil
}
