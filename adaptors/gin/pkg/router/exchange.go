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

package router

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/longxi-go/gosr/pkg/web"
)

const (
	missingEntryMessage  = "HTTP boundary requires an entry function"
	httpFailureMessage   = "HTTP entry failed"
	httpFailureAttribute = "error"
	errorContentType     = "text/plain; charset=utf-8"
	errorHeaderName      = "X-Content-Type-Options"
	errorHeaderValue     = "nosniff"
)

// HandleFailure is the generated native entry's explicit failure exit. Register
// supplies a boundary with the selected policy; direct binders use the default.
func HandleFailure(c *gin.Context, err error) {
	options := BoundaryOptions{
		Policy: web.ErrorHandlerFunc(defaultErrorPolicy),
		Report: defaultHTTPReport,
	}
	if selected, ok := c.Request.Context().Value(boundaryKey{}).(BoundaryOptions); ok {
		options = selected
	}
	finishEntry(c, options, err)
}

type boundaryKey struct{}

// EntryFunc is an explicit native execution/failure boundary. A discarded service
// error cannot be rediscovered by this entry through a mutable Context slot.
type EntryFunc = func(*gin.Context) error

// ReportFunc records failures after commitment or policy failure without writing
// a second response. Reporter panics are isolated; reporters must not terminate
// the goroutine or process.
type ReportFunc = func(error)

// BoundaryOptions fixes the response policy once when routes are assembled.
type BoundaryOptions struct {
	Policy web.ErrorHandler
	Report ReportFunc
}

// Boundary binds the effective Gin request/writer for the synchronous entry.
// A propagated error stops subsequent native handlers after AOP has unwound.
// Committed responses are reported unchanged; panic continues to Gin recovery.
// entry must be non-nil and run synchronously. Nil options.Policy or Report
// selects the default. The binding expires when entry returns; neither the
// Exchange nor Gin context may be retained for asynchronous response writes.
func Boundary(options BoundaryOptions, entry EntryFunc) (gin.HandlerFunc, error) {
	if entry == nil {
		return nil, errors.New(missingEntryMessage)
	}
	if options.Policy == nil {
		options.Policy = web.ErrorHandlerFunc(defaultErrorPolicy)
	}
	if options.Report == nil {
		options.Report = defaultHTTPReport
	}
	return func(c *gin.Context) {
		// 1. Publish the route-selected policy to generated failure exits. An
		// existing exchange keeps its original release owner when boundaries nest.
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), boundaryKey{}, options))
		// An outer generated/native boundary owns the existing binding.
		if web.Lookup(c.Request.Context()).IsSome() {
			finishEntry(c, options, entry(c))
			return
		}
		// 2. Bind the effective native request/writer for this synchronous entry.
		// Release invalidates retained context capabilities even during panic.
		exchange, err := newExchange(c)
		if err != nil {
			finishEntry(c, options, err)
			return
		}
		ctx, release, err := web.Bind(c.Request.Context(), exchange)
		if err != nil {
			finishEntry(c, options, err)
			return
		}
		defer release()
		c.Request = c.Request.WithContext(ctx)
		// 3. Process only the explicit propagated failure after Advice unwinds.
		// A discarded service error is unavailable at this boundary.
		finishEntry(c, options, entry(c))
	}, nil
}

func finishEntry(c *gin.Context, options BoundaryOptions, err error) {
	if err == nil {
		if exchange, exchangeErr := exchangeFor(c); exchangeErr == nil && exchange.Response().Committed() {
			// A direct response is the HTTP equivalent of an Around short-circuit.
			// Stop later Gin handlers after the committed response has been written.
			c.Abort()
		}
		return
	}
	// 1. Stop later native handlers even if this response is already committed.
	// c.Status alone is provisional; only a write/flush prevents policy output.
	c.Abort()
	if c.Writer.Written() {
		reportHTTP(options.Report, err)
		return
	}
	// 2. Give policy the current native request/writer without reopening an
	// expired managed exchange. A policy failure is secondary to the entry error.
	exchange, bindErr := exchangeFor(c)
	if bindErr != nil {
		reportHTTP(options.Report, errors.Join(err, bindErr))
		return
	}
	if policyErr := options.Policy.HandleError(c.Request.Context(), exchange, err); policyErr != nil {
		failure := errors.Join(err, policyErr)
		reportHTTP(options.Report, failure)
		if exchange.Response().Committed() {
			return
		}
		// A failed policy that produced no response must not fall through to
		// net/http's implicit 200. Use the generic policy as a final safe response.
		if fallbackErr := defaultErrorPolicy(c.Request.Context(), exchange, err); fallbackErr != nil {
			reportHTTP(options.Report, errors.Join(failure, fallbackErr))
		}
		return
	}
	if commitErr := exchange.Response().Commit(); commitErr != nil {
		reportHTTP(options.Report, errors.Join(err, commitErr))
	}
	c.Abort()
}

func defaultErrorPolicy(_ context.Context, exchange web.Exchange, _ error) error {
	response := exchange.Response()
	if err := response.Header().Set("Content-Type", errorContentType); err != nil {
		return err
	}
	if err := response.Header().Set(errorHeaderName, errorHeaderValue); err != nil {
		return err
	}
	if err := response.SetStatusCode(http.StatusInternalServerError); err != nil {
		return err
	}
	_, err := response.Write([]byte(http.StatusText(http.StatusInternalServerError) + "\n"))
	return err
}

func defaultHTTPReport(err error) {
	slog.Error(httpFailureMessage, httpFailureAttribute, err)
}

func reportHTTP(report ReportFunc, err error) {
	defer func() {
		_ = recover()
	}()
	report(err)
}

func exchangeFor(c *gin.Context) (web.Exchange, error) {
	if exchange := web.Lookup(c.Request.Context()); exchange.IsSome() {
		return exchange.Unwrap(), nil
	}
	return newExchange(c)
}
