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
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/longxi-go/gosr/pkg/web"
)

type responseAdapter struct {
	writer gin.ResponseWriter
}

func (r responseAdapter) Header() web.Header {
	return responseHeader(r)
}

func (r responseAdapter) StatusCode() int {
	return r.writer.Status()
}

func (r responseAdapter) SetStatusCode(code int) error {
	if r.writer.Written() {
		return web.ErrResponseCommitted
	}
	if err := web.ValidateFinalStatusCode(code); err != nil {
		return err
	}
	r.writer.WriteHeader(code)
	return nil
}

func (r responseAdapter) Write(body []byte) (int, error) {
	return r.writer.Write(body)
}

func (r responseAdapter) Commit() error {
	r.writer.WriteHeaderNow()
	return nil
}

func (r responseAdapter) Committed() bool {
	return r.writer.Written()
}

func (r responseAdapter) Flush() error {
	return http.NewResponseController(r.writer).Flush()
}

type responseHeader struct {
	writer gin.ResponseWriter
}

var _ web.Header = responseHeader{}

func (h responseHeader) Get(name string) string {
	values := headerValues(h.writer.Header(), name)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (h responseHeader) Values(name string) []string {
	return headerValues(h.writer.Header(), name)
}

func (h responseHeader) Names() []string {
	return headerNames(h.writer.Header())
}

func (h responseHeader) Set(name, value string) error {
	if err := h.validateWrite(name, value); err != nil {
		return err
	}
	setHeaderValues(h.writer.Header(), name, []string{value})
	return nil
}

func (h responseHeader) Add(name, value string) error {
	if err := h.validateWrite(name, value); err != nil {
		return err
	}
	values := headerValues(h.writer.Header(), name)
	values = append(values, value)
	setHeaderValues(h.writer.Header(), name, values)
	return nil
}

func (h responseHeader) Delete(name string) error {
	if h.writer.Written() {
		return web.ErrResponseCommitted
	}
	if err := web.ValidateHeaderName(name); err != nil {
		return err
	}
	deleteHeaderValues(h.writer.Header(), name)
	return nil
}

func (h responseHeader) validateWrite(name, value string) error {
	if h.writer.Written() {
		return web.ErrResponseCommitted
	}
	if err := web.ValidateHeaderName(name); err != nil {
		return err
	}
	return web.ValidateHeaderValue(value)
}
