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

package main

import (
	"testing"

	"github.com/longxi-go/gosr/pkg/annotation"
	"github.com/longxi-go/gosr/pkg/aop"
)

func TestObserveAllowsMissingOrEmptyMetadata(t *testing.T) {
	aspect := &OrderObserver{
		counts: &InvocationCounts{},
	}
	if exit := aspect.Observe(aop.Observation{}); exit != nil {
		t.Fatal("missing metadata installed an exit callback")
	}
	if exit := aspect.Observe(auditedObservation(t, "")); exit != nil {
		t.Fatal("empty operation label installed an exit callback")
	}
	if aspect.counts.observations.Load() != 0 {
		t.Fatal("entry-only observation recorded an exit")
	}
}

func TestObserveCountsReturnedErrorsButNotAbortedOrPanickedCalls(t *testing.T) {
	observation := auditedObservation(t, "orders.read")
	cases := []struct {
		name    string
		outcome aop.Outcome
		want    int32
	}{
		{
			"success",
			aop.ReturnedOutcome(nil),
			1,
		},
		{
			"returned error",
			aop.ReturnedOutcome(errUnavailable),
			1,
		},
		{
			"panic",
			aop.PanickedOutcome("failed target"),
			0,
		},
		{
			"aborted",
			aop.AbortedOutcome(),
			0,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			aspect := &OrderObserver{
				counts: &InvocationCounts{},
			}
			exit := aspect.Observe(observation)
			if exit == nil {
				t.Fatal("operation label did not install its exit callback")
			}
			exit(test.outcome)
			if got := aspect.counts.observations.Load(); got != test.want {
				t.Fatalf("observed exits = %d; want %d", got, test.want)
			}
		})
	}
}

func auditedObservation(t *testing.T, label string) aop.Observation {
	t.Helper()
	read := func() Audited {
		return Audited{
			Value: label,
		}
	}
	metadata, err := annotation.NewMetadata(annotation.NewRecord(annotation.Usage{
		Definition: Audited{}.Identity(),
	}, read))
	if err != nil {
		t.Fatal(err)
	}
	signature, err := aop.NewFunctionSignature(aop.FunctionSignatureDefinition{
		Identity: aop.MethodIdentity{
			BeanID: "orders",
			Name:   "Get",
		},
		Metadata: metadata,
	})
	if err != nil {
		t.Fatal(err)
	}
	return aop.NewObservation(signature, nil)
}
