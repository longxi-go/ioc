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
	"encoding/base64"
	"strings"

	"github.com/longxi-go/gosr/pkg/web"
)

const (
	authorizationHeader    = "Authorization"
	basicScheme            = "Basic"
	combinedFieldSeparator = ","
	credentialSeparator    = ":"
)

// AuthenticateRequest accepts exactly one Basic Authorization field. request is
// borrowed synchronously and never retained; verifier owns credential checking.
// Duplicate fields and comma-joined credentials are rejected rather than letting
// intermediary-specific header selection choose a different authenticated user.
func AuthenticateRequest(ctx context.Context, request web.Request, verifier Verifier) (Principal, error) {
	if request == nil || verifier == nil {
		return Principal{}, ErrUnauthenticated
	}
	headers := request.Header().Values(authorizationHeader)
	if len(headers) != 1 || strings.Contains(headers[0], combinedFieldSeparator) {
		return Principal{}, ErrUnauthenticated
	}
	// Decode the Basic credential form without adapting the portable request
	// contract back to net/http solely for its convenience method.
	scheme, encoded, found := strings.Cut(headers[0], " ")
	if !found || !strings.EqualFold(scheme, basicScheme) {
		return Principal{}, ErrUnauthenticated
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return Principal{}, ErrUnauthenticated
	}
	name, password, found := strings.Cut(string(decoded), credentialSeparator)
	if !found {
		return Principal{}, ErrUnauthenticated
	}
	return verifier.Authenticate(ctx, name, password)
}
