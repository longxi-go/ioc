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
	"fmt"
	"slices"
	"strings"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/gosr/pkg/ordered"
)

type assemblyPhase string

const (
	beforeAssemblyPhase    assemblyPhase = "before_assembly"
	afterAssemblyPhase     assemblyPhase = "after_assembly"
	assemblyPhaseFormat                  = "phase=%s groups=%s"
	assemblyGroupSeparator               = ","
)

// Processor is a stable, lifecycle-compatible assembly extension. Value may
// implement either optional processor contract; it is never a business Advice.
type Processor struct {
	ID    string
	Value any
}

// ProcessorProvider resolves infrastructure through the same allocation graph
// as ordinary dependencies, so processor/plan cycles cannot bypass detection.
type ProcessorProvider interface {
	AssemblyProcessors(context.Context) ([]Processor, error)
}

type orderedProcessor struct {
	Processor
	priority bool
	order    int
}

type assemblyContext struct {
	signature  contract.Signature
	processors []orderedProcessor
}

func prepareAssembly(ctx context.Context, registry Registry, signature contract.Signature) (assemblyContext, error) {
	assembly := assemblyContext{
		signature: signature,
	}
	provider, ok := registry.(ProcessorProvider)
	if !ok {
		return assembly, nil
	}
	processors, err := provider.AssemblyProcessors(ctx)
	if err != nil {
		return assembly, err
	}
	for _, processor := range processors {
		entry := orderedProcessor{
			Processor: processor,
			order:     ordered.LowestPrecedence,
		}
		if value, ok := processor.Value.(ordered.Ordered); ok {
			entry.order = value.Order()
		}
		_, entry.priority = processor.Value.(ordered.PriorityOrdered)
		assembly.processors = append(assembly.processors, entry)
	}
	slices.SortFunc(assembly.processors, func(a, b orderedProcessor) int {
		return compareOrderingKeys(orderingKey{
			a.priority,
			a.order,
			a.ID,
		}, orderingKey{
			b.priority,
			b.order,
			b.ID,
		})
	})
	return assembly, nil
}

func (a assemblyContext) process(ctx context.Context, entries []Entry, phase assemblyPhase) error {
	bindings := make([]contract.BindingDescriptor, 0, len(entries))
	var groups []string
	for _, entry := range entries {
		bindings = append(bindings, contract.BindingDescriptor{
			ID:       entry.binding.ID,
			BeanID:   entry.binding.Bean,
			Group:    entry.binding.Group,
			Order:    entry.order,
			Priority: entry.priority,
		})
		if !slices.Contains(groups, entry.binding.Group) {
			groups = append(groups, entry.binding.Group)
		}
	}
	view := contract.NewAssembly(a.signature, bindings)
	for _, processor := range a.processors {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		if phase == beforeAssemblyPhase {
			if capability, ok := processor.Value.(contract.BeforeAssemblyProcessor); ok {
				err = capability.BeforeAssembly(ctx, view)
			}
		} else if capability, ok := processor.Value.(contract.AfterAssemblyProcessor); ok {
			err = capability.AfterAssembly(ctx, view)
		}
		if err != nil {
			return &contract.Error{
				Code:    contract.AssemblyFailed,
				Cause:   err,
				Method:  a.signature.Identity(),
				Binding: processor.ID,
				Message: fmt.Sprintf(assemblyPhaseFormat, phase, strings.Join(groups, assemblyGroupSeparator)),
			}
		}
	}
	return nil
}

type orderingKey struct {
	priority bool
	order    int
	id       string
}

func compareOrderingKeys(a, b orderingKey) int {
	if a.priority != b.priority {
		if a.priority {
			return -1
		}
		return 1
	}
	if a.order < b.order {
		return -1
	}
	if a.order > b.order {
		return 1
	}
	return strings.Compare(a.id, b.id)
}
