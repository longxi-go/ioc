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

	gs "github.com/longxi-go/gosr/pkg/ioc"
)

const (
	activationFailedMessage                  = "activation failed"
	missingInitializedLifecycleObjectMessage = "missing initialized lifecycle object"
)

func (e *Engine) initializeEager(ctx context.Context) error {
	// 1. Select active definitions and validate infrastructure before publishing
	// the bound graph. Candidate selection and listener metadata do not allocate
	// Beans, so a graph error cannot leave partially initialized application state.
	bs, order, err := bind(e.recipes, e.opts)
	if err == nil {
		err = validateEnvironmentPrimary(bs)
	}
	if err == nil {
		e.events, err = newEvents(bs)
	}
	if err == nil {
		e.mu.Lock()
		e.bound = bs
		e.order = order
		e.mu.Unlock()
		// 2. Initialize every eager singleton in dependency/prerequisite order.
		// Finish each child task even on construction failure; startup rollback
		// relies on those task counts when draining asynchronous owned work.
		for _, b := range order {
			d := b.recipe.Definition
			if d.Scope != gs.Singleton || d.Lazy {
				continue
			}
			childCall, child, finish, beginErr := e.begin(ctx)
			if beginErr != nil {
				err = beginErr
				break
			}
			_, err = e.get(childCall, b, resolution{
				task: child,
			})
			finish()
			if err != nil {
				break
			}
		}
	}

	if err != nil {
		return err
	}
	// 3. Activate only after all eager initialization succeeds. A Start hook can
	// therefore use initialized dependencies without triggering partial startup.
	return e.activate(ctx, order)
}

func (e *Engine) activate(ctx context.Context, order []*bound) error {
	var err error
	for _, b := range order {
		if b.recipe.Start == nil {
			continue
		}
		e.mu.Lock()
		records := append([]*allocation(nil), e.application.records...)
		e.mu.Unlock()
		var record *allocation
		for _, a := range records {
			if a.recipe.Definition.ID == b.recipe.Definition.ID {
				record = a
				break
			}
		}
		if record == nil {
			err = recipeFailure(b.recipe, gs.CreationFailed, missingInitializedLifecycleObjectMessage, nil)
			break
		}
		// Record ownership before entering user code. Even a failing Start may
		// acquire resources, and rollback must give its matching Stop a chance
		// to release them instead of treating the activation as never attempted.
		record.startAttempted = true
		err = invoke(func() error {
			return b.recipe.Start(ctx, record.value)
		})
		if err != nil {
			err = recipeFailure(b.recipe, gs.CreationFailed, activationFailedMessage, err)
			break
		}
		if err = ctx.Err(); err != nil {
			break
		}
	}
	return err
}

func (e *Engine) rollbackStartup(ctx context.Context, t *task) error {
	// 1. Failure owns all callbacks launched during activation. Drain them before
	// compensating so no allocation can arrive after the rollback snapshot.
	// Startup itself occupies one active slot; waiting for zero here would make
	// rollback wait for the Start function that cannot return until rollback ends.
	e.mu.Lock()
	for e.active > 1 {
		changed := e.activity
		e.mu.Unlock()
		<-changed
		e.mu.Lock()
	}
	records := append([]*allocation(nil), e.application.records...)
	e.mu.Unlock()
	// 2. Compensate with a non-cancelable view of the same task identity. The
	// startup failure cancels useful work, but must not suppress Stop/Destroy.
	cleanupErr := e.cleanupRecords(context.WithoutCancel(ctx), t, records)
	e.mu.Lock()
	// 3. Drop slot references after compensation, including underlying targets
	// retained by proxies. Failed startup must not retain an otherwise dead graph.
	for _, b := range e.bound {
		b.singleton.value = nil
		b.singleton.target = nil
	}
	e.mu.Unlock()
	return cleanupErr
}
