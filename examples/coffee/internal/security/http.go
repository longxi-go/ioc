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
	"net/http"
	"strings"
)

const (
	authorizationHeader    = "Authorization"
	combinedFieldSeparator = ","
)

// AuthenticateRequest accepts exactly one Basic Authorization field. request is
// borrowed synchronously and never retained; verifier owns credential checking.
// Duplicate fields and comma-joined credentials are rejected rather than letting
// intermediary-specific header selection choose a different authenticated user.
func AuthenticateRequest(ctx context.Context, request *http.Request, verifier Verifier) (Principal, error) {
	if request == nil || verifier == nil {
		return Principal{}, ErrUnauthenticated
	}
	var headers []string
	for name, values := range request.Header {
		// Incoming net/http fields are canonicalized; EqualFold also keeps explicit
		// noncanonical fields in constructed requests from bypassing ambiguity checks.
		if strings.EqualFold(name, authorizationHeader) {
			headers = append(headers, values...)
		}
	}
	if len(headers) != 1 || strings.Contains(headers[0], combinedFieldSeparator) {
		return Principal{}, ErrUnauthenticated
	}
	// BasicAuth handles case-insensitive schemes and base64 validation. Read from
	// a minimal header view so no alternate key spelling changes field selection.
	credentials := &http.Request{
		Header: http.Header{
			authorizationHeader: headers,
		},
	}
	name, password, ok := credentials.BasicAuth()
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	return verifier.Authenticate(ctx, name, password)
}
