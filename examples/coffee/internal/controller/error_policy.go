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

package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/longxi-go/gosr/pkg/web"
	"github.com/longxi-go/ioc/examples/coffee/internal/view"
)

const apiPathPrefix = "/api/"

// NewErrorPolicy maps propagated entry failures after the Around chain unwinds.
// renderer owns immutable HTML templates. The adapter checks response commitment
// before calling this policy; service failures remain ordinary errors until the
// Controller or this entry boundary chooses their HTTP representation.
func NewErrorPolicy(renderer *view.Renderer) web.ErrorHandler {
	return web.ErrorHandlerFunc(func(_ context.Context, exchange web.Exchange, err error) error {
		status, message := classify(err)
		response := exchange.Response()
		if err := exchangeChallenge(response.Header(), status); err != nil {
			return err
		}
		if strings.HasPrefix(exchange.Request().URL().Path, apiPathPrefix) {
			if err := response.Header().Set("Content-Type", JSONContentType); err != nil {
				return err
			}
			body, err := json.Marshal(errorResponse{
				Error: message,
			})
			if err != nil {
				return err
			}
			body = append(body, '\n')
			if err := response.SetStatusCode(status); err != nil {
				return err
			}
			_, err = response.Write(body)
			return err
		}
		// Render before committing so a template failure remains a diagnostic error,
		// rather than a partial HTML error page followed by a second response.
		body, renderErr := renderer.Render(view.Error, view.Page{
			Title: http.StatusText(status),
			Error: message,
		})
		if renderErr != nil {
			return renderErr
		}
		if err := response.Header().Set("Content-Type", HTMLContentType); err != nil {
			return err
		}
		if err := response.SetStatusCode(status); err != nil {
			return err
		}
		_, writeErr := response.Write(body)
		return writeErr
	})
}
