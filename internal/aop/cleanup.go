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
	"slices"

	"github.com/longxi-go/gosr/pkg/aop"
)

// CallbackPanic preserves the value for diagnostics without reflecting on it.
type CallbackPanic struct {
	Value any
}

func (p *CallbackPanic) Error() string {
	return string(aop.CleanupFailed)
}

func (p *CallbackPanic) Unwrap() error {
	err, _ := p.Value.(error)
	return err
}

func runCleanups(cleanups []aop.CleanupFunc) []error {
	var failures []error
	for _, cleanup := range slices.Backward(cleanups) {
		if err := Cleanup(cleanup); err != nil {
			failures = append(failures, err)
		}
	}
	return failures
}

// Cleanup isolates a framework-owned callback even when allocation or assembly
// fails before an invocation exists. Callers retain every reported cause.
func Cleanup(cleanup aop.CleanupFunc) error {
	if err := runCleanup(cleanup); err != nil {
		return &aop.Error{
			Code:  aop.CleanupFailed,
			Cause: err,
		}
	}
	return nil
}

func runCleanup(cleanup aop.CleanupFunc) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = &CallbackPanic{
				Value: value,
			}
		}
	}()
	if cleanup == nil {
		return nil
	}
	return cleanup()
}
