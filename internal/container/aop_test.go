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

	"github.com/longxi-go/gosr/pkg/event"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/aop"
	"github.com/longxi-go/ioc/pkg/bean"
)

type proxiedTarget struct {
	initialized, destroyed bool
}

func TestListenerCallbacksUseOwnedTargetBehindProxy(t *testing.T) {
	target := &proxiedTarget{}
	r := listening("target", "OnEvent", func(context.Context, businessEvent) error {
		return nil
	})
	r.Create = func(context.Context, bean.Ports) (any, error) {
		return target, nil
	}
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
	called := false
	r.Listeners[0].Invoke = func(_ context.Context, value any, _ event.Event) error {
		if value != target {
			t.Fatal("listener received the business proxy instead of its owner target")
		}
		called = true
		return nil
	}
	e := boot(t, r)
	if err := e.PublishEvent(context.Background(), businessEvent{}); err != nil || !called {
		t.Fatal("listener dispatch through proxy failed", err)
	}
}

type proxyBoundary struct {
	target *proxiedTarget
	host   aop.Host
}

func TestProxyPublishesAfterInitAndRetainsOriginalLifecycle(t *testing.T) {
	target := &proxiedTarget{}
	r := recipe("target", gs.Singleton, func(context.Context, bean.Ports) (any, error) {
		return target, nil
	})
	r.Init = func(_ context.Context, value any) error {
		value.(*proxiedTarget).initialized = true
		return nil
	}
	r.Destroy = func(_ context.Context, value any) error {
		value.(*proxiedTarget).destroyed = true
		return nil
	}
	r.Proxy = func(_ context.Context, value any, host aop.Registry) (any, error) {
		if value != target || !target.initialized {
			t.Fatal("proxy constructed before raw Init")
		}
		return &proxyBoundary{
			target: target,
			host:   host,
		}, nil
	}
	r.AcceptProxy = func(value any) bool {
		_, ok := value.(*proxyBoundary)
		return ok
	}
	e := boot(t, r)
	value, err := e.Lookup(context.Background(), gs.Selector{
		Name: "target",
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy := value.(*proxyBoundary)
	if err := aop.Run(aop.Options{
		Host:    proxy.host,
		Context: context.Background(),
	}, func(context.Context, *aop.Call) error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(context.Background()); err != nil || !target.destroyed {
		t.Fatal("raw target was not destroyed", err)
	}
	err = aop.Run(aop.Options{
		Host:    proxy.host,
		Context: context.Background(),
	}, func(context.Context, *aop.Call) error {
		t.Fatal("closed proxy entered business chain")
		return nil
	})
	if !errors.Is(err, &gs.Error{
		Code: gs.InvalidState,
	}) {
		t.Fatal("closed proxy admission", err)
	}
}
