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
	"strconv"
)

const (
	defaultOrderID = "42"
	totalAttempts  = 3
	orderPrefix    = "order:"
	orderIDBase    = 10
	orderIDBits    = 64
)

var (
	errUnavailable  = errors.New("order storage unavailable")
	errInvalidOrder = errors.New("order id must be a positive integer")
)

// Orders is the exposed business contract; diagnostic counters stay outside it.
type Orders interface {
	// +at:self.Audited
	Get(context.Context, string) (string, int, error)
}

// Memory is a deterministic target with no external I/O. Only the explicit retry
// scenario injects transient failures; an ordinary call executes successfully once.
// +at:ioc:Component
// +at:ioc:Expose=Orders
type Memory struct {
	// +at:ioc:Inject
	counts *InvocationCounts
}

// Get returns a partial value and the target's application-local call count.
// ctx selects the example scenario and controls cancellation; id has already
// passed through typed normalization. Invalid IDs are permanent domain failures.
func (m *Memory) Get(ctx context.Context, id string) (string, int, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	attempt := int(m.counts.targets.Add(1))
	value := orderPrefix + id
	number, parseErr := strconv.ParseInt(id, orderIDBase, orderIDBits)
	if parseErr != nil || number <= 0 {
		return value, attempt, errInvalidOrder
	}
	// Failure injection is deliberately scoped to this named scenario. Replay
	// remains explicit Advice behavior, never an automatic proxy side effect.
	if selectedScenario(ctx) == retryScenario && attempt < totalAttempts {
		return value, attempt, errUnavailable
	}
	return value, attempt, nil
}

// GetFunc preserves every parameter and result across generated typed bridges.
type GetFunc = func(context.Context, string) (string, int, error)
