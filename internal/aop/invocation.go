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
	"sync/atomic"

	"github.com/longxi-go/gosr/pkg/aop"
)

type contextKey struct{}

type ancestryKey struct{}

// A nonzero-sized allocation gives every call a distinct Context token.
type identity byte

type Options struct {
	Context   context.Context
	Signature aop.Signature
	Reporter  aop.ReportFunc
}

type Invocation struct {
	parent        *Invocation
	releaseParent stopFunc
	replayContext context.Context
	stop          context.CancelCauseFunc
	input         context.Context
	bound         context.Context
	signature     aop.Signature
	token         *identity
	reporter      aop.ReportFunc
	closed        atomic.Bool
}

// New binds one invocation identity to options.Context, which must be non-nil.
// options.Signature is immutable method metadata; options.Reporter handles
// secondary unwind failures without becoming part of the business chain.
func New(options Options) (*Invocation, error) {
	if options.Context == nil {
		return nil, &aop.Error{
			Code: aop.ProtocolMisuse,
		}
	}
	token := new(identity)
	parent, _ := options.Context.Value(ancestryKey{}).(*Invocation)
	// A retained Context must not revive a completed invocation as an active
	// ancestor or carry its terminal state into an independent root call.
	if parent != nil && parent.closed.Load() {
		parent = nil
	}
	// Replay termination is separate from business cancellation: a cleanup
	// failure poisons further attempts without canceling already-running work.
	replayContext, stop := context.WithCancelCause(context.Background())
	i := &Invocation{
		replayContext: replayContext,
		stop:          stop,
		parent:        parent,
		input:         options.Context,
		bound:         context.WithValue(options.Context, contextKey{}, token),
		signature:     options.Signature,
		token:         token,
		reporter:      options.Reporter,
	}
	if parent != nil {
		i.releaseParent = context.AfterFunc(parent.replayContext, func() {
			// Ordinary parent completion is not a terminal cleanup failure.
			if cause := context.Cause(parent.replayContext); cause != errInvocationEnded {
				stop(cause)
			}
		})
	}
	i.bound = context.WithValue(i.bound, ancestryKey{}, i)
	return i, nil
}

// ExecuteResult does not rewrite a completed business result on a late
// cancellation. work receives the identity-bound Context. cleanups contains
// only resources explicitly owned by this invocation, and unwinds in reverse.
func (i *Invocation) ExecuteResult(
	work func(context.Context) aop.InvocationResult,
	cleanups []aop.CleanupFunc,
) aop.InvocationResult {
	defer func() {
		if i.releaseParent != nil {
			i.releaseParent()
		}
		i.stop(errInvocationEnded)
	}()
	return i.unwindResult(func() aop.InvocationResult {
		if work == nil {
			return aop.InvocationResult{
				Err: &aop.Error{
					Code: aop.ProtocolMisuse,
				},
			}
		}
		if cause := cancellation(i.input); cause != nil {
			return aop.InvocationResult{
				Err: &aop.Error{
					Code:  aop.AdmissionRejected,
					Cause: cause,
				},
			}
		}
		return work(i.bound)
	}, cleanups, func() {
		i.closed.Store(true)
	})
}

// Execute adapts infrastructure-only lifecycle callbacks that expose an error
// channel but no business result tuple. Method advice must use ExecuteResult.
func (i *Invocation) Execute(work func(context.Context) error, cleanups []aop.CleanupFunc) error {
	result := i.ExecuteResult(func(ctx context.Context) aop.InvocationResult {
		return aop.InvocationResult{
			Err: work(ctx),
		}
	}, cleanups)
	return result.Err
}

type operationFunc = func() aop.InvocationResult

type completionFunc = func()

func (i *Invocation) unwindResult(
	work operationFunc,
	cleanups []aop.CleanupFunc,
	close completionFunc,
) (result aop.InvocationResult) {
	// 1. Track actual return independently of panic recovery. recover alone cannot
	// distinguish a normal return from runtime.Goexit.
	// Keep that distinction so cleanup never fabricates a returned result.
	returned := false
	defer func() {
		primary := recover()
		// 2. Retire continuation rights before cleanup. For a node, close also
		// joins admitted downstream work before its resources can be released.
		close()
		failures := runCleanups(cleanups)
		if len(failures) > 0 {
			// An unsafe cleanup boundary terminates further replay throughout
			// the active call ancestry, regardless of how outer Advice later
			// maps the returned error. Independent root calls remain unaffected.
			i.stopReplay(errors.Join(failures...))
		}
		if primary != nil || !returned {
			// 3a. There is no usable error return channel during panic or Goexit;
			// report secondary failures while preserving the original exit.
			for _, failure := range failures {
				i.report(aop.Diagnostic{
					Phase:   aop.Cleanup,
					Failure: failure,
				})
			}
			if primary != nil {
				panic(primary)
			}
			return
		}
		if len(failures) != 0 {
			// 3b. A normal return has a usable framework error channel. Preserve
			// its business cause, result slots and all cleanup failures together.
			if result.Err != nil {
				failures = append([]error{result.Err}, failures...)
			}
			result.Err = errors.Join(failures...)
		}
	}()
	result = work()
	returned = true
	return result
}

func (i *Invocation) validate(ctx context.Context) error {
	if i == nil || ctx == nil || ctx.Value(contextKey{}) != i.token || i.closed.Load() {
		return &aop.Error{
			Code: aop.ProtocolMisuse,
		}
	}
	return nil
}

func (i *Invocation) report(diagnostic aop.Diagnostic) {
	if i.reporter == nil {
		return
	}
	defer func() {
		// A diagnostic sink cannot replace the failure it was reporting.
		_ = recover()
	}()
	i.reporter(diagnostic)
}

// StopReplay marks this invocation and its active ancestors after a framework
// resource cleanup failure. It does not cancel already-running business work.
func (i *Invocation) StopReplay(cause error) {
	if cause != nil {
		i.stopReplay(cause)
	}
}
