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

	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
	"golang.org/x/crypto/bcrypt"
)

const (
	bcryptHashBytes          = 60
	bcryptHeaderBytes        = 7
	bcryptCostDelimiterIndex = bcryptHeaderBytes - 1
	bcryptDelimiter          = '$'
	bcryptAlphabet           = "./ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	maximumPasswordBytes     = 72
	bcryptVersionA           = "$2a$"
	bcryptVersionB           = "$2b$"
	bcryptVersionY           = "$2y$"
)

// Verifier authenticates without HTTP dependencies. Implementations are shared
// singleton infrastructure and must support concurrent calls. They return only
// verified Principals and must not include credentials in failures or logs.
type Verifier interface {
	// Authenticate checks name/password under ctx cancellation. A nil error
	// must include a nonzero verified Principal; implementations must not retain
	// password or derive permissions from caller-supplied headers.
	Authenticate(ctx context.Context, name, password string) (Principal, error)
}

type account struct {
	principal Principal
	hash      []byte
}

type localVerifier struct {
	accounts map[string]account
	fallback []byte
}

// NewVerifier builds the fallback Basic credential provider from startup settings.
// It copies hashes and resolves roles before publication; later settings mutation
// cannot change authentication policy. A custom Verifier replaces this Bean and
// owns its own configuration validation instead of requiring unused local users.
// Credential infrastructure stays outside business-method AOP interception.
// +at:ioc:Bean
// +at:ioc:ConditionalOnMissingBean:type=Verifier
// +at:aop:Proxy:enabled=false
func NewVerifier(settings *configuration.Settings) (Verifier, error) {
	if settings == nil || len(settings.Security.Users) == 0 {
		return nil, ErrInvalidConfiguration
	}
	verifier := &localVerifier{
		accounts: make(map[string]account, len(settings.Security.Users)),
	}
	for _, user := range settings.Security.Users {
		if _, exists := verifier.accounts[user.Name]; exists {
			return nil, ErrInvalidConfiguration
		}
		// 1. Validate before retaining any input. Every error is deliberately generic
		// because a container may include constructor failures in startup diagnostics.
		if !validHash(user.PasswordHash) {
			return nil, ErrInvalidConfiguration
		}
		roles := make([]Role, 0, len(user.Roles))
		for _, role := range user.Roles {
			roles = append(roles, Role(role))
		}
		principal, err := NewPrincipal(user.Name, roles...)
		if err != nil {
			return nil, ErrInvalidConfiguration
		}
		// 2. The verifier exclusively owns the snapshot after construction. A map
		// lookup never aliases the mutable Settings slices or account records.
		hash := []byte(user.PasswordHash)
		verifier.accounts[user.Name] = account{
			principal: principal,
			hash:      hash,
		}
		if verifier.fallback == nil {
			verifier.fallback = hash
		}
	}
	return verifier, nil
}

func validHash(hash string) bool {
	if len(hash) != bcryptHashBytes {
		return false
	}
	supportedVersion := strings.HasPrefix(hash, bcryptVersionA) ||
		strings.HasPrefix(hash, bcryptVersionB) ||
		strings.HasPrefix(hash, bcryptVersionY)
	if !supportedVersion || hash[bcryptCostDelimiterIndex] != bcryptDelimiter {
		return false
	}
	if _, err := bcrypt.Cost([]byte(hash)); err != nil {
		return false
	}
	// Cost validates version/cost but does not decode the salt or checksum. Check
	// their wire alphabet too, without paying the configured hashing cost at startup.
	return strings.IndexFunc(hash[bcryptHeaderBytes:], func(character rune) bool {
		return !strings.ContainsRune(bcryptAlphabet, character)
	}) < 0
}

func (v *localVerifier) Authenticate(ctx context.Context, name, password string) (Principal, error) {
	if ctx == nil {
		return Principal{}, ErrUnauthenticated
	}
	if err := ctx.Err(); err != nil {
		return Principal{}, err
	}
	if password == "" || len(password) > maximumPasswordBytes {
		return Principal{}, ErrUnauthenticated
	}
	candidate, exists := v.accounts[name]
	hash := candidate.hash
	if !exists {
		// Unknown accounts still perform work against a configured bcrypt hash
		// instead of advertising account existence by skipping password comparison.
		hash = v.fallback
	}
	compareErr := bcrypt.CompareHashAndPassword(hash, []byte(password))
	// bcrypt itself is synchronous and cannot be interrupted. Recheck before
	// publishing identity if cancellation arrived while the hash was evaluated.
	if err := ctx.Err(); err != nil {
		return Principal{}, err
	}
	if compareErr != nil || !exists {
		return Principal{}, ErrUnauthenticated
	}
	return candidate.principal, nil
}
