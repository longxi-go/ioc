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

import "errors"

const (
	unauthenticatedMessage      = "authentication required"
	forbiddenMessage            = "permission denied"
	invalidConfigurationMessage = "invalid authentication configuration"
	invalidPrincipalMessage     = "invalid authenticated principal"
)

var (
	// ErrUnauthenticated classifies absent or invalid credentials without revealing
	// account existence, submitted credentials or the configured password hash.
	ErrUnauthenticated = errors.New(unauthenticatedMessage)
	// ErrForbidden means an authenticated caller lacks the requested permission.
	ErrForbidden = errors.New(forbiddenMessage)
	// ErrInvalidConfiguration rejects an unusable default verifier at startup.
	ErrInvalidConfiguration = errors.New(invalidConfigurationMessage)
	errInvalidPrincipal     = errors.New(invalidPrincipalMessage)
)
