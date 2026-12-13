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
	"errors"
	"net/http"
	"testing"

	"github.com/longxi-go/gosr/pkg/web"
	"github.com/longxi-go/gosr/pkg/web/webtest"
	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
)

func TestAuthenticateRequestRejectsAmbiguousAndMalformedCredentials(t *testing.T) {
	user := testUser(t)
	verifier, err := NewVerifier(&configuration.Settings{
		Security: configuration.Security{
			Users: []configuration.User{user},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	valid := newRequest(t)
	header := basicAuthorization(user.Name, testPassword)
	if err := valid.SetHeader("Authorization", header); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		values []string
	}{
		{
			"missing",
			nil,
		},
		{
			"duplicate",
			[]string{header, header},
		},
		{
			"combined",
			[]string{header + ", " + header},
		},
		{
			"wrong scheme",
			[]string{"Bearer sensitive-token"},
		},
		{
			"bad base64",
			[]string{"Basic ???"},
		},
		{
			"missing delimiter",
			[]string{"Basic b3BlcmF0b3I="},
		},
		{
			"empty",
			[]string{""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := newRequest(t)
			for index, value := range tc.values {
				var err error
				if index == 0 {
					err = request.SetHeader("Authorization", value)
				} else {
					err = request.AddHeader("Authorization", value)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, err := AuthenticateRequest(context.Background(), request, verifier); !errors.Is(err, ErrUnauthenticated) {
				t.Fatal(err)
			}
		})
	}
	if _, err := AuthenticateRequest(context.Background(), nil, verifier); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
	if _, err := AuthenticateRequest(context.Background(), valid, nil); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
	p, err := AuthenticateRequest(context.Background(), valid, verifier)
	if err != nil || p.ActorID() != user.Name {
		t.Fatalf("%v %v", p, err)
	}
	if err := valid.SetHeader("Authorization", "basic "+header[len("Basic "):]); err != nil {
		t.Fatal(err)
	}
	if _, err := AuthenticateRequest(context.Background(), valid, verifier); err != nil {
		t.Fatal(err)
	}
	if err := valid.Header().Delete("Authorization"); !errors.Is(err, web.ErrReadOnlyHeader) {
		t.Fatal("request header unexpectedly allowed deletion", err)
	}
	valid = newRequest(t)
	if err := valid.SetHeader("Authorization", header); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AuthenticateRequest(ctx, valid, verifier); !errors.Is(err, context.Canceled) {
		t.Fatal("authentication lost cancellation", err)
	}
}

func newRequest(t *testing.T) webtest.MockRequest {
	t.Helper()
	request, err := webtest.NewRequest(http.MethodGet, "/", nil)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func basicAuthorization(username, password string) string {
	credentials := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	return "Basic " + credentials
}
