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

package router_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/longxi-go/gosr/pkg/web"
	"github.com/longxi-go/ioc/adaptors/gin/pkg/router"
)

func TestBoundaryBindsPortableExchangeAndMapsPropagatedFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	cause := errors.New("not authenticated")
	var captured context.Context
	policyCalls, later := 0, 0
	boundary, err := router.Boundary(router.BoundaryOptions{
		Policy: web.ErrorHandlerFunc(func(_ context.Context, exchange web.Exchange, err error) error {
			policyCalls++
			if err != cause {
				t.Errorf("lost failure: %v", err)
			}
			if err := exchange.Response().SetStatusCode(http.StatusUnauthorized); err != nil {
				return err
			}
			if err := exchange.Response().Header().Set("WWW-Authenticate", "Basic"); err != nil {
				return err
			}
			_, err = exchange.Response().Write([]byte("unauthorized"))
			return err
		}),
	}, func(c *gin.Context) error {
		captured = c.Request.Context()
		exchange := web.Lookup(captured).Unwrap()
		if exchange.Request().Method() != http.MethodGet || exchange.Request().URL().Path != "/" {
			t.Fatal("request method or URL was not adapted")
		}
		if exchange.Request().Header().Get("X-Request-ID") != "req-1" {
			t.Fatal("request Header was not adapted")
		}
		if err := exchange.Request().Header().Set("X-Request-ID", "changed"); !errors.Is(err, web.ErrReadOnlyHeader) {
			t.Fatalf("request Header mutation error = %v", err)
		}
		return cause
	})
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/", boundary, func(*gin.Context) {
		later++
	})
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("X-Request-ID", "req-1")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Body.String() != "unauthorized" ||
		response.Header().Get("WWW-Authenticate") != "Basic" || policyCalls != 1 || later != 0 ||
		web.Lookup(captured).IsSome() {
		t.Fatalf("boundary result: status=%d body=%q policy=%d later=%d", response.Code, response.Body.String(), policyCalls, later)
	}
}

func TestBoundaryStopsLaterHandlersAfterAOPResponseCommit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	laterHandlers := 0
	boundary, err := router.Boundary(router.BoundaryOptions{}, func(c *gin.Context) error {
		exchange := web.Lookup(c.Request.Context()).Unwrap()
		if err := exchange.Response().SetStatusCode(http.StatusUnauthorized); err != nil {
			return err
		}
		if err := exchange.Response().Header().Set("WWW-Authenticate", "Basic"); err != nil {
			return err
		}
		_, err := exchange.Response().Write([]byte("denied"))
		if err != nil {
			return err
		}
		// Omitting the target call models an Around Advice short-circuit.
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/", boundary, func(*gin.Context) {
		laterHandlers++
	})
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusUnauthorized || response.Body.String() != "denied" || laterHandlers != 0 {
		t.Fatalf("short-circuit result: status=%d body=%q later=%d", response.Code, response.Body.String(), laterHandlers)
	}
}

func TestExchangeHeaderViewsFoldCaseAndMergeDuplicateTransportKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Writer.Header()["x-response-id"] = []string{"response-1"}
		c.Writer.Header()["X-Response-Id"] = []string{"response-2"}
		c.Next()
	})
	boundary, err := router.Boundary(router.BoundaryOptions{}, func(c *gin.Context) error {
		exchange := web.Lookup(c.Request.Context()).Unwrap()
		requestValues := exchange.Request().Header().Values("x-request-id")
		if len(requestValues) != 2 || requestValues[0] != "request-2" || requestValues[1] != "request-1" {
			t.Fatalf("request Header.Values() = %v", requestValues)
		}
		responseHeader := exchange.Response().Header()
		responseValues := responseHeader.Values("x-response-id")
		if len(responseValues) != 2 || responseValues[0] != "response-2" || responseValues[1] != "response-1" {
			t.Fatalf("response Header.Values() = %v", responseValues)
		}
		if names := responseHeader.Names(); len(names) != 1 || names[0] != "X-Response-Id" {
			t.Fatalf("response Header.Names() = %v", names)
		}
		if err := responseHeader.Add("x-response-id", "response-3"); err != nil {
			return err
		}
		if err := responseHeader.Delete("X-Response-ID"); err != nil {
			return err
		}
		if names := responseHeader.Names(); len(names) != 0 {
			t.Fatalf("response Header.Delete() left keys: %v", names)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/", boundary)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header["x-request-id"] = []string{"request-1"}
	request.Header["X-Request-Id"] = []string{"request-2"}
	engine.ServeHTTP(httptest.NewRecorder(), request)
}

func TestExchangeRemoteAddressDoesNotAssumeEveryPeerUsesTCP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name    string
		remote  string
		network string
		wantNil bool
	}{
		{
			name:    "IPv4 TCP peer",
			remote:  "192.0.2.1:1234",
			network: "tcp",
		},
		{
			name:    "IPv6 TCP peer",
			remote:  "[2001:db8::1]:443",
			network: "tcp",
		},
		{
			name:    "non TCP address",
			remote:  "/var/run/service.sock",
			network: "unknown",
		},
		{
			name:    "missing address",
			wantNil: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine := gin.New()
			boundary, err := router.Boundary(router.BoundaryOptions{}, func(c *gin.Context) error {
				address := web.Lookup(c.Request.Context()).Unwrap().Request().RemoteAddr()
				if test.wantNil {
					if address != nil {
						t.Fatalf("RemoteAddr() = %v, want nil", address)
					}
					return nil
				}
				if address == nil || address.Network() != test.network || address.String() != test.remote {
					t.Fatalf("RemoteAddr() = %v, want %s %q", address, test.network, test.remote)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			engine.GET("/", boundary)
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.RemoteAddr = test.remote
			engine.ServeHTTP(httptest.NewRecorder(), request)
		})
	}
}

func TestBoundaryDoesNotReplaceCommittedResponse(t *testing.T) {
	for _, flush := range []bool{false, true} {
		engine := gin.New()
		reported, policyCalls := 0, 0
		boundary, err := router.Boundary(router.BoundaryOptions{
			Policy: web.ErrorHandlerFunc(func(context.Context, web.Exchange, error) error {
				policyCalls++
				return nil
			}),
			Report: func(error) {
				reported++
			},
		}, func(c *gin.Context) error {
			exchange := web.Lookup(c.Request.Context()).Unwrap()
			if flush {
				flusher, ok := exchange.Response().(web.Flusher)
				if !ok {
					t.Fatal("Gin response did not expose flushing")
				}
				return errors.Join(flusher.Flush(), errors.New("failed after commitment"))
			}
			_, writeErr := exchange.Response().Write([]byte("partial"))
			return errors.Join(writeErr, errors.New("failed after commitment"))
		})
		if err != nil {
			t.Fatal(err)
		}
		engine.GET("/", boundary)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
		if policyCalls != 0 || reported != 1 || response.Code != http.StatusOK {
			t.Fatalf("committed response rewritten: status=%d policy=%d reported=%d", response.Code, policyCalls, reported)
		}
	}
}

func TestBoundaryUsesGenericFailureWhenErrorPolicyFailsBeforeCommit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	entryErr := errors.New("entry failed")
	policyErr := errors.New("renderer failed")
	var reported error
	boundary, err := router.Boundary(router.BoundaryOptions{
		Policy: web.ErrorHandlerFunc(func(context.Context, web.Exchange, error) error {
			return policyErr
		}),
		Report: func(err error) {
			reported = err
		},
	}, func(*gin.Context) error {
		return entryErr
	})
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/", boundary)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusInternalServerError || response.Body.String() != "Internal Server Error\n" {
		t.Fatalf("fallback response: status=%d body=%q", response.Code, response.Body.String())
	}
	if !errors.Is(reported, entryErr) || !errors.Is(reported, policyErr) {
		t.Fatalf("reported error lost a cause: %v", reported)
	}
}
