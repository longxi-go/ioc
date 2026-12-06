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
	"runtime"
	"testing"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/aop"
	"github.com/longxi-go/ioc/pkg/bean"
)

func proxyRecipe(scope gs.ScopeID) bean.Registration {
	r := recipe("target", scope, func(context.Context, bean.Ports) (any, error) {
		return &proxiedTarget{}, nil
	})
	r.Proxy = func(_ context.Context, value any, host aop.Registry) (any, error) {
		return &proxyBoundary{
			target: value.(*proxiedTarget),
			host:   host,
		}, nil
	}
	r.AcceptProxy = func(value any) bool {
		_, ok := value.(*proxyBoundary)
		return ok
	}
	return r
}

func TestProxyStartupInvocationRequiresActiveStartupContext(t *testing.T) {
	ctx := context.Background()
	r := proxyRecipe(gs.Singleton)
	starter := recipe("starter", gs.Singleton, func(context.Context, bean.Ports) (any, error) {
		return new(int), nil
	})
	starter.Definition.DependsOn = []string{"target"}
	var engine *Engine
	starter.Start = func(startup context.Context, _ any) error {
		value, err := engine.Lookup(startup, gs.Selector{
			Name: "target",
		})
		if err != nil {
			return err
		}
		proxy := value.(*proxyBoundary)
		if err := aop.Run(aop.Options{
			Host:    proxy.host,
			Context: ctx,
		}, func(context.Context, *aop.Call) error {
			t.Fatal("external startup call admitted")
			return nil
		}); err == nil {
			t.Fatal("external startup call was not rejected")
		}
		return aop.Run(aop.Options{
			Host:    proxy.host,
			Context: startup,
		}, func(context.Context, *aop.Call) error {
			return nil
		})
	}
	var err error
	engine, err = New([]bean.Registration{r, starter}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := engine.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestProxyRejectsDifferentRequestOwnerAndExpiredOwner(t *testing.T) {
	e := boot(t, proxyRecipe(gs.Request))
	first, firstOwner, err := e.OpenScope(context.Background(), gs.Request)
	if err != nil {
		t.Fatal(err)
	}
	second, secondOwner, err := e.OpenScope(context.Background(), gs.Request)
	if err != nil {
		t.Fatal(err)
	}
	value, err := e.Lookup(first, gs.Selector{
		Name: "target",
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := value.(*proxyBoundary)
	entered := 0
	work := func(context.Context, *aop.Call) error {
		entered++
		return nil
	}
	if err := aop.Run(aop.Options{
		Host:    proxy.host,
		Context: first,
	}, work); err != nil {
		t.Fatal(err)
	}
	if err := aop.Run(aop.Options{
		Host:    proxy.host,
		Context: second,
	}, work); !errors.Is(err, &gs.Error{
		Code: gs.ScopeViolation,
	}) {
		t.Fatalf("foreign owner admitted: %v", err)
	}
	if err := firstOwner.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := aop.Run(aop.Options{
		Host:    proxy.host,
		Context: first,
	}, work); err == nil {
		t.Fatal("closed owner admitted")
	}
	if entered != 1 {
		t.Fatalf("entered %d times", entered)
	}
	if err := secondOwner.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestProxyGoexitReleasesActualContainerAdmission(t *testing.T) {
	e := boot(t, proxyRecipe(gs.Singleton))
	value, err := e.Lookup(context.Background(), gs.Selector{
		Name: "target",
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := value.(*proxyBoundary)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = aop.Run(aop.Options{
			Host:    proxy.host,
			Context: context.Background(),
		}, func(context.Context, *aop.Call) error {
			runtime.Goexit()
			return nil
		})
	}()
	<-done
	if err := e.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestProxyKeepsActualOwnerUntilBusinessAndCleanupExit(t *testing.T) {
	destroyed := make(chan struct{})
	r := proxyRecipe(gs.Singleton)
	r.Destroy = func(context.Context, any) error {
		close(destroyed)
		return nil
	}
	e := boot(t, r)
	value, err := e.Lookup(context.Background(), gs.Selector{
		Name: "target",
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := value.(*proxyBoundary)
	entered, cleanupEntered, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		finished <- aop.Run(aop.Options{
			Host:    proxy.host,
			Context: context.Background(),
			Cleanups: []func() error{
				func() error {
					close(cleanupEntered)
					<-release
					return nil
				},
			},
		}, func(ctx context.Context, _ *aop.Call) error {
			close(entered)
			<-ctx.Done()
			return nil
		})
	}()
	<-entered
	closed := make(chan error, 1)
	go func() {
		closed <- e.Close(context.Background())
	}()
	<-cleanupEntered
	select {
	case <-destroyed:
		t.Fatal("raw target destroyed before invocation cleanup")
	default:
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	<-destroyed
}
