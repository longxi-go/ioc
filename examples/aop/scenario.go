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
	"context"
	"errors"
)

// scenario selects a deterministic policy, not a framework execution mode.
// The value travels with one invocation and never changes singleton Bean state.
type scenario string

const (
	successScenario scenario = "success"
	deniedScenario  scenario = "denied"
	retryScenario   scenario = "retry"
)

var (
	errScenario = errors.New("scenario must be success, denied or retry")
	errDenied   = errors.New("order access denied")
)

type scenarioKey struct{}

func (s scenario) valid() bool {
	switch s {
	case successScenario, deniedScenario, retryScenario:
		return true
	default:
		return false
	}
}

func withScenario(ctx context.Context, selected scenario) context.Context {
	return context.WithValue(ctx, scenarioKey{}, selected)
}

func selectedScenario(ctx context.Context) scenario {
	selected, ok := ctx.Value(scenarioKey{}).(scenario)
	if !ok {
		// Ordinary callers do not opt into fault injection or retries.
		return successScenario
	}
	return selected
}
