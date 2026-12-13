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
	"sync/atomic"
	"testing"

	contract "github.com/longxi-go/gosr/pkg/aop"
	"github.com/longxi-go/ioc/pkg/aop"
)

type admissionHost struct {
	released atomic.Bool
	release  func()
}

func (h *admissionHost) Admit(ctx context.Context) (aop.Admission, error) {
	return aop.Admission{
		Context: ctx,
		Release: func() {
			h.released.Store(true)
			if h.release != nil {
				h.release()
			}
		},
	}, nil
}

func TestCallRequiresAdmissionAndPreservesResults(t *testing.T) {
	host := &admissionHost{}
	ctx, cancel := context.WithCancelCause(context.Background())
	cause := errors.New("request disconnected")
	err := aop.Run(aop.Options{
		Context: ctx,
		Host:    host,
	}, func(ctx context.Context, call *aop.Call) error {
		node, err := call.Node(ctx, nil)
		if err != nil {
			return err
		}
		defer node.Close()
		cancel(cause)
		return node.Step(context.WithoutCancel(ctx), func(context.Context) error {
			t.Fatal("WithoutCancel removed owner cancellation")
			return nil
		})
	})
	if !errors.Is(err, cause) || !errors.Is(err, context.Canceled) || !host.released.Load() {
		t.Fatalf("admission or cancellation lost: %v", err)
	}
}

func TestContinuationIsSingleUseAndExpiresWithAdvice(t *testing.T) {
	host := &admissionHost{}
	var retained *aop.Node
	var retainedContext context.Context
	count := 0
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    host,
	}, func(ctx context.Context, call *aop.Call) error {
		var err error
		retained, err = call.Node(ctx, nil)
		if err != nil {
			return err
		}
		retainedContext = ctx
		defer retained.Close()
		work := func(context.Context) error {
			count++
			return nil
		}
		if err := retained.Step(ctx, work); err != nil {
			return err
		}
		if err := retained.Step(ctx, work); !errors.Is(err, &contract.Error{
			Code: contract.ProtocolMisuse,
		}) {
			return errors.New("second continuation did not return protocol misuse")
		}
		return nil
	})
	if err != nil || count != 1 {
		t.Fatal("continuation repeated", err, count)
	}
	if len(retained.Arguments()) != 0 {
		t.Fatal("closed node changed its detached argument snapshot")
	}
	if err := retained.Step(retainedContext, func(context.Context) error {
		t.Fatal("expired continuation executed")
		return nil
	}); !errors.Is(err, &contract.Error{
		Code: contract.ProtocolMisuse,
	}) {
		t.Fatalf("late continuation error = %v, want ProtocolMisuse", err)
	}
}

func TestCallNodeRejectsForeignContextWithError(t *testing.T) {
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    &admissionHost{},
	}, func(_ context.Context, call *aop.Call) error {
		_, err := call.Node(context.Background(), nil)
		return err
	})
	if !errors.Is(err, &contract.Error{
		Code: contract.ProtocolMisuse,
	}) {
		t.Fatalf("foreign Context error = %v, want ProtocolMisuse", err)
	}
}

func TestRunReturnsProtocolErrorsForInvalidInputs(t *testing.T) {
	host := &admissionHost{}
	cases := []struct {
		name    string
		options aop.Options
		work    aop.WorkFunc
	}{
		{
			name: "nil context",
			options: aop.Options{
				Host: host,
			},
			work: func(context.Context, *aop.Call) error {
				return nil
			},
		},
		{
			name: "nil host",
			options: aop.Options{
				Context: context.Background(),
			},
			work: func(context.Context, *aop.Call) error {
				return nil
			},
		},
		{
			name: "nil work",
			options: aop.Options{
				Context: context.Background(),
				Host:    host,
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := aop.Run(test.options, test.work)
			if !errors.Is(err, &contract.Error{
				Code: contract.ProtocolMisuse,
			}) {
				t.Fatalf("error = %v, want ProtocolMisuse", err)
			}
		})
	}
	released := &atomic.Bool{}
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host: malformedAdmissionHost{
			release: func() {
				released.Store(true)
			},
		},
	}, func(context.Context, *aop.Call) error {
		return nil
	})
	if !errors.Is(err, &contract.Error{
		Code: contract.ProtocolMisuse,
	}) || !released.Load() {
		t.Fatalf("invalid admission was not rejected and released: %v, released=%t", err, released.Load())
	}
}

func TestRunReturnsReleasePanicAsCleanupError(t *testing.T) {
	releasePanic := errors.New("release failed")
	host := &admissionHost{
		release: func() {
			panic(releasePanic)
		},
	}
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    host,
	}, func(context.Context, *aop.Call) error {
		return nil
	})
	if !errors.Is(err, &contract.Error{
		Code: contract.CleanupFailed,
	}) || !errors.Is(err, releasePanic) {
		t.Fatalf("release panic error = %v, want CleanupFailed wrapping the cause", err)
	}
	if !host.released.Load() {
		t.Fatal("release callback did not run")
	}
}

func TestRunPreservesBusinessPanicWhenAdmissionReleasePanics(t *testing.T) {
	businessPanic := errors.New("business panic")
	releasePanic := errors.New("release panic")
	reported := make(chan contract.Diagnostic, 1)
	host := &admissionHost{
		release: func() {
			panic(releasePanic)
		},
	}
	var recovered any
	func() {
		defer func() {
			recovered = recover()
		}()
		_ = aop.Run(aop.Options{
			Context: context.Background(),
			Host:    host,
			Reporter: func(diagnostic contract.Diagnostic) {
				reported <- diagnostic
			},
		}, func(context.Context, *aop.Call) error {
			panic(businessPanic)
		})
	}()
	if recovered != businessPanic {
		t.Fatalf("recovered panic = %v, want original business panic", recovered)
	}
	select {
	case diagnostic := <-reported:
		failure, ok := diagnostic.Failure.(error)
		if diagnostic.Phase != contract.Cleanup || !ok || !errors.Is(failure, releasePanic) {
			t.Fatalf("cleanup diagnostic = %+v", diagnostic)
		}
	default:
		t.Fatal("release panic was not reported")
	}
}

type malformedAdmissionHost struct {
	release func()
}

func (h malformedAdmissionHost) Admit(context.Context) (aop.Admission, error) {
	return aop.Admission{
		Release: h.release,
	}, nil
}
