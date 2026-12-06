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

package aop_test

import (
	"context"
	"errors"
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/pkg/aop"
)

type orderedAdvice struct {
	value int
}

func (a orderedAdvice) Order() int {
	return a.value
}

type bindingHost struct {
	admissionHost
	resolutions int
}

func (h *bindingHost) Active(id string) bool {
	return id != "inactive"
}

func (h *bindingHost) Resolve(context.Context, string) (aop.Resource, error) {
	h.resolutions++
	return aop.Resource{
		Value: orderedAdvice{
			value: -100,
		},
	}, nil
}

func TestAssemblySortsStableBindingsWithoutResolvingShortScopes(t *testing.T) {
	host := &bindingHost{}
	zero := 0
	chain, err := aop.Assemble(context.Background(), host, []aop.Binding{
		{
			ID:   "request.B",
			Bean: "request",
		},
		{
			ID:        "direct.A",
			Bean:      "direct",
			Singleton: true,
		},
		{
			ID:    "request.A",
			Bean:  "request",
			Order: &zero,
		},
		{
			ID:   "inactive.A",
			Bean: "inactive",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	entries := chain.Entries()
	if len(entries) != 3 || entries[0].ID() != "direct.A" || entries[1].ID() != "request.A" || host.resolutions != 1 {
		t.Fatalf("wrong binding order or early resolution: %#v / %d", entries, host.resolutions)
	}
	if _, err := entries[2].Resolve(context.Background()); err != nil || host.resolutions != 2 {
		t.Fatal("short-lived advice not resolved at entry", err)
	}
	entries[0] = aop.Entry{}
	if chain.Entries()[0].ID() != "direct.A" {
		t.Fatal("caller mutated frozen chain")
	}
}

type invalidDirectHost struct {
	bindingHost
	resource aop.Resource
}

func (h *invalidDirectHost) Resolve(context.Context, string) (aop.Resource, error) {
	return h.resource, nil
}

func TestRejectedDirectAdviceReleasesTransferredResource(t *testing.T) {
	released := false
	cleanupFailure := errors.New("cleanup failed")
	host := &invalidDirectHost{
		resource: aop.Resource{
			Value: orderedAdvice{},
			Cleanup: func() error {
				released = true
				return cleanupFailure
			},
		},
	}
	chain, err := aop.Assemble(context.Background(), host, []aop.Binding{
		{
			ID:        "audit.Observe",
			Bean:      "audit",
			Singleton: true,
		},
	})
	if !released || !errors.Is(err, cleanupFailure) || len(chain.Entries()) != 0 {
		t.Fatalf("rejected resolution retained its resource: released=%t err=%v", released, err)
	}
}

func TestRejectedDirectAdviceIsolatesCleanupPanic(t *testing.T) {
	cause := errors.New("cleanup panicked")
	host := &invalidDirectHost{
		resource: aop.Resource{
			Value: orderedAdvice{},
			Cleanup: func() error {
				panic(cause)
			},
		},
	}
	_, err := aop.Assemble(context.Background(), host, []aop.Binding{
		{
			ID:        "audit.Observe",
			Bean:      "audit",
			Singleton: true,
		},
	})
	if !errors.Is(err, cause) || !errors.Is(err, &contract.Error{
		Code: contract.CleanupFailed,
	}) {
		t.Fatalf("cleanup panic escaped the assembly error channel: %v", err)
	}
}
