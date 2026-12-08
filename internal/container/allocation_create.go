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
	"fmt"
	"slices"

	gs "github.com/longxi-go/gosr/pkg/ioc"
)

const (
	callbackPanicCauseFormat                        = "callback panic: %w"
	callbackPanicValueFormat                        = "callback panic: %v"
	constructedValueViolatesExposedContractsMessage = "constructed value violates exposed contracts"
	decoratorFailedMessage                          = "decorator failed"
	decoratorReturnedNoObjectMessage                = "decorator returned no object"
	factoryFailedMessage                            = "factory failed"
	factoryReturnedNoObjectMessage                  = "factory returned no object"
	initializationFailedMessage                     = "initialization failed"
	proxyPublicationFailedMessage                   = "proxy publication failed"
)

func invoke(fn operationFunc) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if cause, ok := p.(error); ok {
				err = fmt.Errorf(callbackPanicCauseFormat, cause)
			} else {
				err = fmt.Errorf(callbackPanicValueFormat, p)
			}
		}
	}()
	return fn()
}

func (e *Engine) create(ctx context.Context, t *task, b *bound, o *owner) (any, *allocation, error) {
	// 1. Finish ordering prerequisites before the dependent's factory runs.
	// Same-kind prerequisites retain its exact scope; none is an injection argument.
	if err := e.initializePrerequisites(ctx, b, o); err != nil {
		return nil, nil, err
	}
	r := b.recipe
	var value any
	err := invoke(func() error {
		var err error
		value, err = r.Create(ctx, ports{
			e,
			b,
		})
		return err
	})
	// 2. Track the factory's original object even when it returns an error.
	// Compensation needs that object if replacement or initialization later fails.
	var record *allocation
	if value != nil {
		record = &allocation{
			recipe: r,
			value:  value,
		}
		if o != nil &&
			(r.Stop != nil || r.Destroy != nil || r.Start != nil) {
			e.mu.Lock()
			o.records = append(o.records, record)
			e.mu.Unlock()
		}
	}
	if err != nil {
		return value, record, recipeFailure(r, gs.CreationFailed, factoryFailedMessage, err)
	}
	if value == nil {
		return nil, nil, recipeFailure(r, gs.CreationFailed, factoryReturnedNoObjectMessage, nil)
	}
	// 3. Apply matching decorators in registration order, then validate the final
	// exposed contracts before transferring cleanup ownership to the replacement.
	for _, d := range e.opts.Decorators {
		if slices.Contains(r.Definition.Contracts, d.Contract) {
			var wrapped any
			err = invoke(func() error {
				var err error
				wrapped, err = d.Wrap(ctx, value)
				return err
			})
			if err != nil {
				return value, record, recipeFailure(r, gs.CreationFailed, decoratorFailedMessage, err)
			}
			if wrapped == nil {
				return value, record, recipeFailure(r, gs.ContractMismatch, decoratorReturnedNoObjectMessage, nil)
			}
			value = wrapped
		}
	}
	if r.Accept != nil {
		accepted := false
		err = invoke(func() error {
			accepted = r.Accept(value)
			return nil
		})
		if err != nil || !accepted {
			return value, record, recipeFailure(r, gs.ContractMismatch, constructedValueViolatesExposedContractsMessage, err)
		}
	}
	// Invalid replacement/contract callbacks must compensate the constructor's
	// original allocation. Ownership transfers only after replacement validation.
	record.value = value
	// 4. Initialize the validated target before publishing any proxy. Lifecycle
	// hooks retain this target; the proxy is only the externally visible value.
	if r.Init != nil {
		err = invoke(func() error {
			return r.Init(ctx, value)
		})
		if err != nil {
			return value, record, recipeFailure(r, gs.CreationFailed, initializationFailedMessage, err)
		}
	}
	if err = ctx.Err(); err != nil {
		return value, record, err
	}
	// 5. Assemble and validate the publication facade under the same owner.
	// A failed proxy leaves the initialized target available for compensation.
	if r.Proxy != nil {
		var proxy any
		err = invoke(func() error {
			var err error
			proxy, err = r.Proxy(ctx, value, &proxyHost{
				engine: e,
				target: b,
				owner:  o,
			})
			if err == nil && (proxy == nil || !r.AcceptProxy(proxy)) {
				return recipeFailure(r, gs.ContractMismatch, constructedValueViolatesExposedContractsMessage, nil)
			}
			return err
		})
		if err != nil {
			return value, record, recipeFailure(r, gs.CreationFailed, proxyPublicationFailedMessage, err)
		}
		value = proxy
	}
	return value, record, nil
}
