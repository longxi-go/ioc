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

package application

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCompletionRecordsFinalStatusWithoutSecrets(t *testing.T) {
	for _, test := range []struct {
		path string
		want int
	}{
		{
			"/ok",
			200,
		},
		{
			"/bad",
			400,
		},
		{
			"/denied",
			403,
		},
		{
			"/panic",
			500,
		},
		{
			"/committed-panic",
			202,
		},
		{
			"/absent",
			404,
		},
	} {
		t.Run(test.path, func(t *testing.T) {
			var logs bytes.Buffer
			engine := gin.New()
			engine.Use(AccessLog(slog.New(slog.NewJSONHandler(&logs, nil))), Recovery())
			engine.GET("/ok", func(c *gin.Context) {
				c.Status(200)
			})
			engine.GET("/bad", func(c *gin.Context) {
				c.Status(400)
			})
			engine.GET("/denied", func(c *gin.Context) {
				c.AbortWithStatus(403)
			})
			engine.GET("/panic", func(*gin.Context) {
				panic("panic-secret")
			})
			engine.GET("/committed-panic", func(c *gin.Context) {
				c.String(http.StatusAccepted, "accepted")
				panic("panic-secret")
			})
			request := httptest.NewRequest(http.MethodGet, test.path+"?token=query-secret", strings.NewReader("body-secret"))
			request.Header.Set("Authorization", "Basic auth-secret")
			request.Header.Set("Cookie", "session=cookie-secret")
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status=%d want=%d", response.Code, test.want)
			}
			text := logs.String()
			decoder := json.NewDecoder(strings.NewReader(text))
			var record map[string]any
			if err := decoder.Decode(&record); err != nil {
				t.Fatal(err)
			}
			if record["msg"] != "http.request" || record["status"] != float64(test.want) {
				t.Fatalf("record=%v", record)
			}
			if err := decoder.Decode(&record); !errors.Is(err, io.EOF) {
				t.Fatal("expected exactly one log", err)
			}
			for _, secret := range []string{"auth-secret", "cookie-secret", "body-secret", "query-secret", "panic-secret"} {
				if strings.Contains(text, secret) {
					t.Fatal("secret leaked in logs", secret)
				}
			}
		})
	}
}
