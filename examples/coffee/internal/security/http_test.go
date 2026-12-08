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
	"net/http"
	"net/http/httptest"
	"testing"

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
	valid := httptest.NewRequest(http.MethodGet, "/", nil)
	valid.SetBasicAuth(user.Name, testPassword)
	header := valid.Header.Get("Authorization")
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
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header["Authorization"] = tc.values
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
	valid.Header.Set("Authorization", "basic "+header[len("Basic "):])
	if _, err := AuthenticateRequest(context.Background(), valid, verifier); err != nil {
		t.Fatal(err)
	}
	valid.Header = http.Header{
		"authorization": []string{header},
	}
	if _, err := AuthenticateRequest(context.Background(), valid, verifier); err != nil {
		t.Fatal("single noncanonical field was rejected", err)
	}
	valid.Header["Authorization"] = []string{header}
	if _, err := AuthenticateRequest(context.Background(), valid, verifier); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal("differently cased duplicate fields were accepted", err)
	}
	valid.Header.Del("Authorization")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AuthenticateRequest(ctx, valid, verifier); !errors.Is(err, context.Canceled) {
		t.Fatal("authentication lost cancellation", err)
	}
}
