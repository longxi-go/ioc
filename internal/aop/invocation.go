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

func New(options Options) *Invocation {
	if options.Context == nil {
		panic(&aop.Error{
			Code: aop.ProtocolMisuse,
		})
	}
	token := new(identity)
	parent, _ := options.Context.Value(ancestryKey{}).(*Invocation)
	if parent != nil && parent.closed.Load() {
		parent = nil
	}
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
			if cause := context.Cause(parent.replayContext); cause != errInvocationEnded {
				stop(cause)
			}
		})
	}
	i.bound = context.WithValue(i.bound, ancestryKey{}, i)
	return i
}

// Execute does not rewrite a completed business result on a late cancellation.
func (i *Invocation) Execute(work aop.ProceedFunc, cleanups []aop.CleanupFunc) (err error) {
	defer func() {
		if i.releaseParent != nil {
			i.releaseParent()
		}
		i.stop(errInvocationEnded)
	}()
	return i.unwind(func() error {
		if cause := cancellation(i.input); cause != nil {
			return &aop.Error{
				Code:  aop.AdmissionRejected,
				Cause: cause,
			}
		}
		return work(i.bound)
	}, cleanups, func() {
		i.closed.Store(true)
	})
}

type operationFunc = func() error

type completionFunc = func()

func (i *Invocation) unwind(work operationFunc, cleanups []aop.CleanupFunc, close completionFunc) (err error) {
	returned := false
	defer func() {
		primary := recover()
		close()
		failures := runCleanups(cleanups)
		if len(failures) > 0 {
			i.stopReplay(errors.Join(failures...))
		}
		if primary != nil || !returned {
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
			if err != nil {
				failures = append([]error{err}, failures...)
			}
			err = errors.Join(failures...)
		}
	}()
	err = work()
	returned = true
	return err
}

func (i *Invocation) validate(ctx context.Context) {
	if ctx == nil || ctx.Value(contextKey{}) != i.token || i.closed.Load() {
		panic(&aop.Error{
			Code: aop.ProtocolMisuse,
		})
	}
}

func (i *Invocation) report(diagnostic aop.Diagnostic) {
	if i.reporter == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	i.reporter(diagnostic)
}
