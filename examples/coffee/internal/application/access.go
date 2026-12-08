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
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/longxi-go/ioc/examples/coffee/internal/access"
)

const (
	requestLogMessage = "http.request"
	unmatchedRoute    = "unmatched"
)

// AccessLog is the outer request completion owner. It runs after response policy,
// recovery and scope cleanup, so the logged status is the actual native status.
// logger must support concurrent requests; no headers, query or body are logged.
func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		ctx, record := access.Begin(c.Request.Context())
		c.Request = c.Request.WithContext(ctx)
		c.Next()
		snapshot := record.Snapshot()
		route := c.FullPath()
		if route == "" {
			// Unknown paths may themselves contain secrets; log a fixed route category.
			route = unmatchedRoute
		}
		failure := snapshot.Failure
		if failure == "" {
			switch {
			case c.Writer.Status() >= http.StatusInternalServerError:
				failure = access.ServerFailure
			case c.Writer.Status() >= http.StatusBadRequest:
				failure = access.ClientFailure
			}
		}
		logger.Info(requestLogMessage,
			"method", c.Request.Method, "route", route, "status", c.Writer.Status(),
			"duration", time.Since(started), "request_id", c.Writer.Header().Get(requestIDHeader),
			"operation", snapshot.Operation, "actor", snapshot.Actor, "failure", failure,
		)
	}
}

// Recovery handles a panic without dumping request credentials or panic payloads.
// AccessLog must surround recovery to observe its final status. An already
// committed response retains its original status; recovery cannot rewrite it.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		access.Fail(c.Request.Context(), access.Panicked)
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}

func crossOriginProtection() gin.HandlerFunc {
	protection := http.NewCrossOriginProtection()
	return func(c *gin.Context) {
		// Enforce browser write protection inside the completion boundary. Wrapping
		// the engine externally would hide rejected requests from access logging.
		if protection.Check(c.Request) != nil {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
}
