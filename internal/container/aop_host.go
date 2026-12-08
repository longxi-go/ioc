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

package container

import (
	"context"

	contract "github.com/longxi-go/gosr/pkg/aop"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/aop"
)

func (h *proxyHost) Report(diagnostic contract.Diagnostic) {
	if h.engine.opts.AOPReporter != nil {
		h.engine.opts.AOPReporter(diagnostic)
		return
	}
	aop.ReportDiagnostic(diagnostic)
}

func (h *proxyHost) AssemblyProcessors(ctx context.Context) ([]aop.Processor, error) {
	var result []aop.Processor
	for _, definition := range h.engine.bound {
		if !definition.recipe.AssemblyProcessor {
			continue
		}
		resource, err := h.Resolve(ctx, definition.recipe.Definition.ID)
		if err != nil {
			return nil, err
		}
		result = append(result, aop.Processor{
			ID:    definition.recipe.Definition.ID,
			Value: resource.Value,
		})
	}
	return result, nil
}

const (
	proxyOwnerMismatchMessage      = "proxy invocation requires its actual allocation owner"
	missingAspectDefinitionMessage = "active Aspect definition is unavailable"
)

// proxyHost is allocation-specific. A compatible scope kind alone cannot lend
// a captured request target to a different request owner's invocation.
type proxyHost struct {
	engine *Engine
	target *bound
	owner  *owner
}

func (h *proxyHost) Admit(ctx context.Context) (aop.Admission, error) {
	// 1. Admit a tracked call and require the allocation's exact owner identity.
	// A same-kind scope from another request cannot authorize a captured target.
	e := h.engine
	call, task, finish, err := e.begin(ctx)
	if err != nil {
		return aop.Admission{}, err
	}
	actual, err := e.admitOwner(call, h.target, resolution{
		task:  task,
		lease: h.owner,
	})
	if err != nil {
		finish()
		return aop.Admission{}, err
	}
	if actual != h.owner {
		// Equal scope kinds are insufficient: a captured request target may
		// only execute under the particular owner that allocated it.
		if actual != nil {
			e.releaseOwner(actual, task)
		}
		finish()
		return aop.Admission{}, failure(gs.ScopeViolation, h.target.recipe.Definition.ID, proxyOwnerMismatchMessage, nil)
	}
	// 2. Pin effective scopes for the whole invocation, beyond dependency lookup.
	// Every failure releases all earlier pins before returning to generated code.
	call, releaseScopes, err := e.pinPublication(call, task)
	if err != nil {
		if actual != nil {
			e.releaseOwner(actual, task)
		}
		finish()
		return aop.Admission{}, err
	}
	call, cancel := context.WithCancel(call)
	var stop afterFuncStopFunc
	if actual != nil {
		stop = context.AfterFunc(actual.ctx, cancel)
		if actual.ctx.Err() != nil {
			cancel()
		}
	}
	// 3. Transfer the balanced release to the generated invocation. It must run
	// after downstream work and cleanup so shutdown cannot reclaim live resources.
	return aop.Admission{
		Context: call,
		Release: func() {
			if stop != nil {
				stop()
			}
			cancel()
			releaseScopes()
			if actual != nil {
				e.releaseOwner(actual, task)
			}
			finish()
		},
	}, nil
}

func (h *proxyHost) definition(id string) *bound {
	for _, bound := range h.engine.bound {
		if bound.recipe.Definition.ID == id {
			return bound
		}
	}
	return nil
}

func (h *proxyHost) Active(id string) bool {
	return h.definition(id) != nil
}

func (h *proxyHost) Resolve(ctx context.Context, id string) (aop.Resource, error) {
	definition := h.definition(id)
	if definition == nil {
		return aop.Resource{}, failure(gs.MissingBean, id, missingAspectDefinitionMessage, nil)
	}
	value, release, err := h.engine.Acquire(ctx, gs.Selector{
		Name: definition.recipe.Definition.Name,
	})
	if err != nil {
		return aop.Resource{}, err
	}
	resource := aop.Resource{
		Value: value,
	}
	if definition.recipe.Definition.Scope == gs.Prototype {
		// Only this resolution's prototype lease transfers to the Advice
		// node. Request/singleton cleanup remains with its existing owner.
		resource.Cleanup = func() error {
			return release(context.WithoutCancel(ctx))
		}
	}
	return resource, nil
}
