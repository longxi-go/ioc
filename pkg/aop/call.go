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
	"context"
	"errors"

	contract "github.com/longxi-go/gosr/pkg/aop"
	engine "github.com/longxi-go/ioc/internal/aop"
)

// Options describes one invocation, never a singleton chain's mutable state.
type Options struct {
	Context   context.Context
	Signature contract.Signature
	Host      Host
	Reporter  contract.ReportFunc
	Cleanups  []contract.CleanupFunc
}

// WorkFunc enters a generated typed chain while its owner admission is held.
type WorkFunc = func(context.Context, *Call) error

// Call creates nodes scoped to this invocation; it exposes no business dispatcher.
type Call struct {
	core *engine.Invocation
}

// Run acquires actual owner protection before any advice executes. Release is
// the outermost cleanup, so call resources unwind before the target owner's
// lifetime guard is released, including on panic and goroutine termination.
// options.Context is the caller's non-nil Context; options.Host identifies the
// actual target allocation. work is non-nil and receives the admitted Context
// and invocation-local Call. options.Cleanups run before owner protection ends.
func Run(options Options, work WorkFunc) error {
	if options.Context == nil || options.Host == nil || work == nil {
		return &contract.Error{
			Code: contract.ProtocolMisuse,
		}
	}
	admission, err := options.Host.Admit(options.Context)
	if err != nil {
		return err
	}
	if admission.Context == nil || admission.Release == nil {
		return invalidAdmission(admission.Release)
	}
	if options.Reporter == nil {
		options.Reporter = ReportDiagnostic
		if reporter, ok := options.Host.(DiagnosticReporter); ok {
			options.Reporter = reporter.Report
		}
	}
	core, err := engine.New(engine.Options{
		Context:   admission.Context,
		Signature: options.Signature,
		Reporter:  options.Reporter,
	})
	if err != nil {
		return errors.Join(err, engine.Cleanup(admissionCleanup(admission.Release)))
	}
	// 1. Run invocation-owned resources first; release owner protection last.
	cleanups := make([]contract.CleanupFunc, 1, len(options.Cleanups)+1)
	cleanups[0] = admissionCleanup(admission.Release)
	cleanups = append(cleanups, options.Cleanups...)
	result := core.ExecuteResult(func(ctx context.Context) contract.InvocationResult {
		err := work(ctx, &Call{
			core: core,
		})
		return contract.InvocationResult{
			Err: err,
		}
	}, cleanups)
	return result.Err
}

func invalidAdmission(release func()) error {
	misuse := &contract.Error{
		Code: contract.ProtocolMisuse,
	}
	if release == nil {
		return misuse
	}
	cleanup := engine.Cleanup(admissionCleanup(release))
	return errors.Join(misuse, cleanup)
}
