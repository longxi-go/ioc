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
	"errors"
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/aop"
	"github.com/longxi-go/ioc/pkg/bean"
)

func TestAspectResourcesFollowActualScopeOwnership(t *testing.T) {
	for _, scope := range []gs.ScopeID{gs.Prototype, gs.Request} {
		t.Run(string(scope), func(t *testing.T) {
			created, destroyed := 0, 0
			advice := recipe("advice", scope, func(context.Context, bean.Ports) (any, error) {
				created++
				return new(int), nil
			})
			advice.Destroy = func(context.Context, any) error {
				destroyed++
				return nil
			}
			e := boot(t, proxyRecipe(gs.Singleton), advice)
			ctx, owner, err := e.OpenScope(context.Background(), gs.Request)
			if err != nil {
				t.Fatal(err)
			}
			value, err := e.Lookup(ctx, gs.Selector{
				Name: "target",
			})
			if err != nil {
				t.Fatal(err)
			}
			host := value.(*proxyBoundary).host.(aop.Registry)
			var first any
			for range 2 {
				err := aop.Run(aop.Options{
					Context: ctx,
					Host:    host,
				}, func(ctx context.Context, call *aop.Call) error {
					resource, err := host.Resolve(ctx, "advice")
					if err != nil {
						return err
					}
					if scope == gs.Request && first != nil && first != resource.Value {
						t.Fatal("request advice was not reused")
					}
					first = resource.Value
					node, err := call.Node(ctx, nil)
					if err != nil {
						return err
					}
					return node.Execute(func(context.Context) error {
						return nil
					}, resource.Cleanup)
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if scope == gs.Prototype && (created != 2 || destroyed != 2) {
				t.Fatalf("prototype resources: %d/%d", created, destroyed)
			}
			if scope == gs.Request && (created != 1 || destroyed != 0) {
				t.Fatalf("request resources released at call exit: %d/%d", created, destroyed)
			}
			if err := owner.Close(context.Background()); err != nil {
				t.Fatal(err)
			}
			if created != destroyed {
				t.Fatalf("resources retained after owner close: %d/%d", created, destroyed)
			}
		})
	}
}

type cyclicAssemblyProcessor struct{}

func (*cyclicAssemblyProcessor) BeforeAssembly(context.Context, contract.Assembly) error {
	return nil
}

func TestAssemblyProcessorCannotBypassAllocationCycleDetection(t *testing.T) {
	var e *Engine
	processor := recipe("processor", gs.Singleton, func(ctx context.Context, _ bean.Ports) (any, error) {
		_, err := e.Lookup(ctx, gs.Selector{
			Name: "target",
		})
		return &cyclicAssemblyProcessor{}, err
	})
	processor.AssemblyProcessor = true
	target := proxyRecipe(gs.Singleton)
	target.Proxy = func(ctx context.Context, value any, host aop.Registry) (any, error) {
		_, err := aop.Assemble(ctx, host, nil)
		return &proxyBoundary{
			target: value.(*proxiedTarget),
			host:   host,
		}, err
	}
	var err error
	e, err = New([]bean.Registration{target, processor}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Start(context.Background()); !errors.Is(err, &gs.Error{
		Code: gs.DependencyCycle,
	}) {
		t.Fatalf("processor cycle was not diagnosed: %v", err)
	}
	if err := e.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}
