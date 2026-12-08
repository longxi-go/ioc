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

// +annotation:import:alias=policy,path="github.com/longxi-go/ioc/examples/coffee/internal/policy"
package controller

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/longxi-go/ioc/examples/coffee/internal/model"
)

// API adapts JSON requests to the same use cases used by HTML forms.
// +at:http:Controller
// +at:http:Request:path=/api
type API struct {
	// +at:ioc:Inject:name=orders
	orders model.Orders
}

// +at:custom:policy.RequestLogged
// +at:http:Get=/menu
func (*API) menu(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, model.Menu())
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Post=/orders
func (a *API) create(ctx *gin.Context) {
	var input detailsInput
	if err := decodeJSON(ctx, &input); err != nil {
		apiError(ctx, err)
		return
	}
	if input.Version != 0 {
		apiError(ctx, model.ErrInvalid)
		return
	}
	order, err := a.orders.Create(ctx.Request.Context(), input.Details)
	if err != nil {
		apiError(ctx, err)
		return
	}
	ctx.Header("Location", fmt.Sprintf(apiLocationFormat, order.ID))
	ctx.JSON(http.StatusCreated, order)
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Get=/orders
func (a *API) list(ctx *gin.Context) {
	query, err := listQuery(ctx)
	if err != nil {
		apiError(ctx, err)
		return
	}
	page, err := a.orders.List(ctx.Request.Context(), query)
	if err != nil {
		apiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, page)
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Get=/orders/:id
func (a *API) get(ctx *gin.Context) {
	id, err := positive(ctx.Param(idParameter))
	if err != nil {
		apiError(ctx, err)
		return
	}
	order, err := a.orders.Get(ctx.Request.Context(), id)
	if err != nil {
		apiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, order)
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Put=/orders/:id
func (a *API) update(ctx *gin.Context) {
	var input detailsInput
	if err := decodeJSON(ctx, &input); err != nil {
		apiError(ctx, err)
		return
	}
	token, err := mutation(ctx, input.Version)
	if err != nil {
		apiError(ctx, err)
		return
	}
	order, err := a.orders.Update(ctx.Request.Context(), model.Edit{
		Mutation: token,
		Details:  input.Details,
	})
	if err != nil {
		apiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, order)
}

func (a *API) transition(ctx *gin.Context, target model.Status) {
	var input versionInput
	if err := decodeJSON(ctx, &input); err != nil {
		apiError(ctx, err)
		return
	}
	token, err := mutation(ctx, input.Version)
	if err != nil {
		apiError(ctx, err)
		return
	}
	order, err := a.orders.Transition(ctx.Request.Context(), model.Change{
		Mutation: token,
		To:       target,
	})
	if err != nil {
		apiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, order)
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Delete=/orders/:id
func (a *API) delete(ctx *gin.Context) {
	version, err := positive(ctx.Query(versionField))
	if err != nil {
		apiError(ctx, err)
		return
	}
	token, err := mutation(ctx, version)
	if err != nil {
		apiError(ctx, err)
		return
	}
	if _, err = a.orders.Delete(ctx.Request.Context(), token); err != nil {
		apiError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}
