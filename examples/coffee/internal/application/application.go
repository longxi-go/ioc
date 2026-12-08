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
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	ginrouter "github.com/longxi-go/ioc/adaptors/gin/pkg/router"
	"github.com/longxi-go/ioc/examples/coffee/internal/configuration"
	"github.com/longxi-go/ioc/examples/coffee/internal/controller"
	"github.com/longxi-go/ioc/examples/coffee/internal/view"
	managed "github.com/longxi-go/ioc/pkg/context"
)

// Running owns the application graph. Callers drain HTTP before invoking Close.
type Running struct {
	Context  *managed.Application
	settings *configuration.Settings
	router   http.Handler
}

// Start exposes routes only after all eager Beans and prerequisites are ready.
// ctx controls bootstrap; routes is the generated Gin entry catalog. options
// supplies Environment overrides and other container policies before creation.
func Start(ctx context.Context, routes []ginrouter.Route, options ...managed.Option) (_ *Running, result error) {
	// 1. Own the graph immediately, so every later startup failure closes it.
	owner, err := managed.NewApplicationContext(ctx, options...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if result != nil {
			cleanup, cancel := cleanupContext(ctx)
			defer cancel()
			result = errors.Join(result, owner.Close(cleanup))
		}
	}()
	// 2. Complete activation before resolving Controllers or exposing routes.
	if err = owner.Start(ctx); err != nil {
		return nil, err
	}
	settings, err := owner.GetBean[*configuration.Settings](ctx)
	if err != nil {
		return nil, err
	}
	logger, err := owner.GetBean[*slog.Logger](ctx)
	if err != nil {
		return nil, err
	}
	renderer, err := owner.GetBean[*view.Renderer](ctx)
	if err != nil {
		return nil, err
	}
	// 3. Completion surrounds recovery, request ownership and browser-origin
	// protection. Generated boundaries map propagated errors before completion.

	router := gin.New()
	middleware, err := RequestScope(owner, logger)
	if err != nil {
		return nil, err
	}
	router.Use(AccessLog(logger), Recovery(), middleware, crossOriginProtection())
	optionsBoundary := ginrouter.BoundaryOptions{
		Policy: controller.NewErrorPolicy(renderer),
		Report: func(error) {
			logger.Error("HTTP boundary failed")
		},
	}
	if err := ginrouter.RegisterWithOptions(ctx, router, owner, optionsBoundary, routes...); err != nil {
		return nil, err
	}
	return &Running{
		Context:  owner,
		settings: settings,
		router:   router,
	}, nil
}

// Router returns the initialized handler with cross-origin write protection.
// The caller owns HTTP serving and must drain requests before closing the graph.
func (a *Running) Router() http.Handler {
	return a.router
}

// Close joins graph cleanup; HTTP admission and drain remain the caller's responsibility.
func (a *Running) Close(ctx context.Context) error {
	return a.Context.Close(ctx)
}
