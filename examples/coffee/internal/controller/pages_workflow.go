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
	"github.com/gin-gonic/gin"
	"github.com/longxi-go/ioc/examples/coffee/internal/model"
)

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Post=/orders/:id/prepare
func (p *Pages) prepare(ctx *gin.Context) {
	p.transition(ctx, model.Preparing)
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Post=/orders/:id/ready
func (p *Pages) ready(ctx *gin.Context) {
	p.transition(ctx, model.Ready)
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Post=/orders/:id/collect
func (p *Pages) collect(ctx *gin.Context) {
	p.transition(ctx, model.Collected)
}

// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Post=/orders/:id/cancel
func (p *Pages) cancel(ctx *gin.Context) {
	p.transition(ctx, model.Cancelled)
}
