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

func TestBoundaryBindsNativeExchangeAndStopsOnPropagatedFailure(t *testing.T) {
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
			exchange.Response().WriteHeader(http.StatusUnauthorized)
			return nil
		}),
	}, func(c *gin.Context) error {
		captured = c.Request.Context()
		exchange := web.Lookup(captured).Unwrap()
		if exchange.Request() != c.Request || exchange.Response() != c.Writer {
			t.Fatal("native objects replaced")
		}
		return cause
	})
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/", boundary, func(*gin.Context) {
		later++
	})
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusUnauthorized || policyCalls != 1 || later != 0 || web.Lookup(captured).IsSome() {
		t.Fatalf("boundary result: %d policy=%d later=%d", response.Code, policyCalls, later)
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
			if flush {
				c.Writer.Flush()
			} else {
				_, _ = c.Writer.WriteString("partial")
			}
			return errors.New("failed after commitment")
		})
		if err != nil {
			t.Fatal(err)
		}
		engine.GET("/", boundary)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
		if policyCalls != 0 || reported != 1 || response.Code != http.StatusOK {
			t.Fatalf("committed response rewritten: %d %d %d", response.Code, policyCalls, reported)
		}
	}
}
