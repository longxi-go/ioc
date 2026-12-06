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
	"reflect"
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/pkg/aop"
)

type assemblyProcessor struct {
	id     string
	visits *[]string
	fail   error
}

func (p assemblyProcessor) BeforeAssembly(_ context.Context, view contract.Assembly) error {
	*p.visits = append(*p.visits, "before:"+p.id+":"+view.Bindings()[0].ID)
	return p.fail
}

func (p assemblyProcessor) AfterAssembly(_ context.Context, view contract.Assembly) error {
	*p.visits = append(*p.visits, "after:"+p.id+":"+view.Bindings()[0].ID)
	return nil
}

type processorHost struct {
	bindingHost
	processors []aop.Processor
}

func (h *processorHost) AssemblyProcessors(context.Context) ([]aop.Processor, error) {
	return h.processors, nil
}

func TestAssemblyProcessorsUseSameOrderAndFailureBlocksPublication(t *testing.T) {
	var visits []string
	host := &processorHost{
		processors: []aop.Processor{
			{
				ID: "b",
				Value: assemblyProcessor{
					id:     "b",
					visits: &visits,
				},
			},
			{
				ID: "a",
				Value: assemblyProcessor{
					id:     "a",
					visits: &visits,
				},
			},
		},
	}
	bindings := []aop.Binding{
		{
			ID:   "z",
			Bean: "z",
		},
		{
			ID:   "a",
			Bean: "a",
		},
	}
	_, err := aop.Assemble(context.Background(), host, bindings)
	want := []string{"before:a:z", "before:b:z", "after:a:a", "after:b:a"}
	if err != nil || !reflect.DeepEqual(visits, want) {
		t.Fatalf("processor order: %v %v", visits, err)
	}
	visits = nil
	cause := errors.New("policy rejected")
	host.processors[1].Value = assemblyProcessor{
		id:     "a",
		visits: &visits,
		fail:   cause,
	}
	chain, err := aop.Assemble(context.Background(), host, bindings)
	if !errors.Is(err, cause) || !errors.Is(err, &contract.Error{
		Code: contract.AssemblyFailed,
	}) || len(chain.Entries()) != 0 || len(visits) != 1 {
		t.Fatalf("failed plan was published: %v %v %v", chain, err, visits)
	}
}
