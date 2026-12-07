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

// +annotation:import:alias=self,path="github.com/longxi-go/ioc/examples/aop"
package main

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
)

const (
	defaultOrderID = "42"
	defaultLabel   = "orders.read"
	totalAttempts  = 3
)

var errUnavailable = errors.New("order storage unavailable")

// Audited attaches a stable operation label to a method's generated metadata.
// +at:annotation:Definition
// +at:annotation:Target={method}
type Audited struct {
	// +at:annotation:Attribute:name=value,default="orders.read"
	Value string
}

// Orders is the published business method set; callers never need the raw target.
type Orders interface {
	// +at:self.Audited
	Get(context.Context, string) (string, int, error)
}

// Memory simulates two transient failures without external resources.
// +at:ioc:Component
// +at:ioc:Expose=Orders
type Memory struct {
	calls atomic.Int32
}

// Get returns a partial value and a cumulative call count on every attempt.
// id is normalized by Advice; this in-memory target performs no cancellable I/O.
func (m *Memory) Get(_ context.Context, id string) (string, int, error) {
	// Failures are per target instance, not per outer invocation: subsequent
	// calls after the first successful retry do not restart the failure sequence.
	attempt := int(m.calls.Add(1))
	value := "order:" + strings.TrimSpace(id)
	if attempt < totalAttempts {
		return value, attempt, errUnavailable
	}
	return value, attempt, nil
}

// GetFunc preserves the entire business tuple across generated continuation bridges.
type GetFunc = func(context.Context, string) (string, int, error)
