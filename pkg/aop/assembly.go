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

package aop

import (
	"context"
	"errors"
	"slices"
	"strings"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/gosr/pkg/ordered"
	engine "github.com/longxi-go/ioc/internal/aop"
)

const (
	invalidBindingMessage     = "AOP binding requires unique identity, Aspect definition and registry"
	invalidInterceptorMessage = "resolved AOP Bean does not provide a compatible FunctionInterceptor"
)

// Entry retains a frozen ordering key and either a compatible direct instance
// or a resolver. It does not cache request/prototype advice in the proxy.
type Entry struct {
	binding  Binding
	registry Registry
	direct   any
	priority bool
	order    int
}

// Chain is immutable after assembly. Each invocation owns separate continuation
// state; copying its entries cannot alter the published order.
type Chain struct {
	entries   []Entry
	registry  Registry
	signature contract.Signature
}

// Assemble samples ordering once. Explicit numeric order selects the ordinary
// group; deferred advice is not instantiated merely to inspect Ordered.
// ctx covers allocation of stable Advice instances. registry owns Bean lookup
// and admission; bindings are statically selected identities, not live instances.
// Use AssembleMethod when processors need the selected method's Signature.
func Assemble(ctx context.Context, registry Registry, bindings []Binding) (Chain, error) {
	return AssembleMethod(ctx, registry, contract.FunctionSignature{}, bindings)
}

// AssembleMethod runs optional processors around validation, sorting and freezing.
// signature describes the selected method. ctx, registry and bindings have the
// same ownership as Assemble; processors receive detached metadata and cannot
// replace invokers. The returned Chain is safe to share between invocations.
func AssembleMethod(ctx context.Context, registry Registry, signature contract.Signature, bindings []Binding) (Chain, error) {
	// 1. Resolve stable infrastructure through the allocation graph before
	// preparing bindings, preserving processor/target cycle detection.
	assembly, err := prepareAssembly(ctx, registry, signature)
	if err != nil {
		return Chain{}, err
	}
	// 2. Validate identities and freeze eligible entries. Scoped Advice retains
	// a resolver; assembly must not allocate a request or prototype instance.
	entries := make([]Entry, 0, len(bindings))
	seen := make(map[string]bool, len(bindings))
	for _, binding := range bindings {
		missingIdentity := strings.TrimSpace(binding.ID) == "" || strings.TrimSpace(binding.Bean) == ""
		if registry == nil || missingIdentity || seen[binding.ID] {
			return Chain{}, errors.New(invalidBindingMessage)
		}
		seen[binding.ID] = true
		// A conditionally excluded definition contributes no Advice. Resolution
		// errors for an active definition must still fail assembly.
		if !registry.Active(binding.Bean) {
			continue
		}
		entry, err := assembleEntry(ctx, registry, binding)
		if err != nil {
			return Chain{}, err
		}
		entries = append(entries, entry)
	}
	// 3. Give processors detached views before and after deterministic sorting.
	// A callback failure aborts publication of the complete chain.
	if err := assembly.process(ctx, entries, beforeAssemblyPhase); err != nil {
		return Chain{}, err
	}
	slices.SortFunc(entries, compareEntries)
	if err := assembly.process(ctx, entries, afterAssemblyPhase); err != nil {
		return Chain{}, err
	}
	return Chain{
		entries:   entries,
		registry:  registry,
		signature: signature,
	}, nil
}

// Direct instances must have a lifecycle compatible with the frozen chain.
// A resolver violating that contract still transfers any returned cleanup.
func assembleEntry(ctx context.Context, registry Registry, binding Binding) (Entry, error) {
	entry := Entry{
		binding:  binding,
		registry: registry,
		order:    ordered.LowestPrecedence,
	}
	if binding.Order != nil {
		// Copy the explicit value so later caller mutations cannot change the
		// metadata reported for the already-frozen ordering key.
		entry.order = *binding.Order
		entry.binding.Order = new(entry.order)
	}
	if !binding.Singleton {
		// Sorting must not allocate request/prototype instances whose owner
		// and lifetime are only known when this chain position is entered.
		return entry, nil
	}
	resource, err := registry.Resolve(ctx, binding.Bean)
	if err != nil {
		return Entry{}, err
	}
	if resource.Value == nil || resource.Cleanup != nil {
		return Entry{}, errors.Join(errors.New(invalidBindingMessage), engine.Cleanup(resource.Cleanup))
	}
	entry.direct = resource.Value
	if binding.Order == nil {
		if value, ok := resource.Value.(ordered.Ordered); ok {
			entry.order = value.Order()
		}
		_, entry.priority = resource.Value.(ordered.PriorityOrdered)
	}
	return entry, nil
}

func compareEntries(a, b Entry) int {
	return compareOrderingKeys(
		orderingKey{
			priority: a.priority,
			order:    a.order,
			id:       a.binding.ID,
		},
		orderingKey{
			priority: b.priority,
			order:    b.order,
			id:       b.binding.ID,
		},
	)
}

// Entries returns a detached ordering view for generated typed dispatch.
func (c Chain) Entries() []Entry {
	return slices.Clone(c.entries)
}

// ID identifies one binding independently of its receiver instance.
func (e Entry) ID() string {
	return e.binding.ID
}

// Resolve runs only after this chain position is actually entered.
// ctx is the admitted invocation Context used to select scoped Advice. The
// caller owns any returned Resource.Cleanup until this entry finishes unwinding.
func (e Entry) Resolve(ctx context.Context) (Resource, error) {
	if e.direct != nil {
		return Resource{
			Value: e.direct,
		}, nil
	}
	if e.registry == nil {
		return Resource{}, &contract.Error{
			Code: contract.ProtocolMisuse,
		}
	}
	return e.registry.Resolve(ctx, e.binding.Bean)
}

// Interceptor adapts the resource selected for this invocation. A missing
// adapter requires the Bean itself to implement the public FunctionInterceptor.
func (e Entry) Interceptor(value any) (contract.FunctionInterceptor, error) {
	if e.binding.Adapt != nil {
		return e.binding.Adapt(value)
	}
	interceptor, ok := value.(contract.FunctionInterceptor)
	if !ok {
		return nil, &contract.Error{
			Code:    contract.AssemblyFailed,
			Binding: e.binding.ID,
			Message: invalidInterceptorMessage,
		}
	}
	return interceptor, nil
}
