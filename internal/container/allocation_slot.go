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

package container

import (
	"context"
	"errors"

	gs "github.com/longxi-go/gosr/pkg/ioc"
)

const (
	ownerClosedDuringAllocationMessage = "owner closed during allocation"
	recursiveCreationMessage           = "recursive creation"
)

func (e *Engine) get(ctx context.Context, b *bound, request resolution) (any, error) {
	// 1. Admit and retain the actual owner for the entire lookup/construction.
	// Linking its cancellation to the factory Context makes owner closure visible
	// while the engine mutex is released around user construction and hooks.
	t := request.task
	o, err := e.admitOwner(ctx, b, request)
	if err != nil {
		return nil, err
	}
	if o != nil {
		defer e.releaseOwner(o, t)
	}

	callCtx := ctx
	var cancel context.CancelFunc
	var stop afterFuncStopFunc
	if o != nil {
		callCtx, cancel = context.WithCancel(ctx)
		stop = context.AfterFunc(o.ctx, cancel)
		defer func() {
			stop()
			cancel()
		}()
	}
	// 2. Under the engine lock, reject recursive construction and select the
	// scope's shared slot. The ancestry check handles same-call recursion; the
	// wait graph in waitSlot also detects cycles between concurrent creators.
	e.mu.Lock()
	// Check the active ancestry before waiting on a shared slot: waiting for
	// our own in-progress Bean would deadlock rather than resolve a dependency.
	for ancestor := t.parent; ancestor != nil; ancestor = ancestor.parent {
		if e.tasks[ancestor] && ancestor.bean == b {
			e.mu.Unlock()
			return nil, failure(gs.DependencyCycle, b.recipe.Definition.ID, recursiveCreationMessage, nil)
		}
	}
	var s *slot
	if b.recipe.Definition.Scope == gs.Singleton {
		s = b.singleton
	} else if b.recipe.Definition.Scope != gs.Prototype {
		s = o.slots[b]
		if s == nil {
			s = &slot{}
			o.slots[b] = s
		}
	} else {
		s = &slot{}
	}
	// A published slot or in-flight creator is shared by this owner. Prototype
	// uses a fresh slot above, so it never joins another allocation's creator.
	if s.done != nil {
		return e.waitSlot(callCtx, t, s)
	}

	// 3. Claim this slot before releasing the lock, so exactly one creator runs
	// for a shared singleton/scoped slot. Other callers join its completion rather
	// than observing a partially initialized object or running a second factory.
	s.done = make(chan struct{})
	s.task = t
	t.bean = b
	e.mu.Unlock()
	value, record, err := e.create(callCtx, t, b, o)
	e.mu.Lock()
	// 4. Recheck publication rights under the same lock used by Close. Successful
	// construction alone is insufficient: cancellation/owner closure may have
	// happened during user code. Only an admitted, fully initialized allocation
	// becomes visible to callers waiting on done.
	applicationClosing := e.state == gs.Closing || e.state == gs.Closed
	ownerClosing := o != nil && o.closing
	// Construction can finish after revocation. Reject publication and unwind
	// that allocation instead of exposing a value whose owner is already closing.
	publicationClosed := applicationClosing || ownerClosing || callCtx.Err() != nil
	if err == nil && publicationClosed {
		err = callCtx.Err()
		if err == nil {
			err = failure(gs.InvalidState, b.recipe.Definition.ID, ownerClosedDuringAllocationMessage, nil)
		}
	}
	if err == nil {
		// The close gate and publication share one linearization point. No
		// closer can revoke ownership between validation and slot exposure.
		s.value = value
		if record != nil {
			s.target = record.value
		} else {
			s.target = value
		}
		s.task = nil
		t.bean = nil
		close(s.done)
		e.mu.Unlock()
		return value, nil
	}
	e.mu.Unlock()
	// 5. On failure, finish compensation before waking waiters. Cleanup runs
	// without the canceled factory Context so cancellation cannot abandon owned
	// resources. Waiters receive the complete construction-plus-cleanup failure.
	if record != nil {
		err = errors.Join(err, e.cleanupRecords(context.WithoutCancel(callCtx), t, []*allocation{record}))
	}
	e.mu.Lock()
	s.err = err
	s.task = nil
	t.bean = nil
	close(s.done)
	e.mu.Unlock()
	return nil, err
}

// waitSlot consumes the engine lock held by get and returns with it released.
// Both completion and cancellation remove the same wait edge before returning.
func (e *Engine) waitSlot(ctx context.Context, t *task, s *slot) (any, error) {
	if s.task == nil {
		value, err := s.value, s.err
		e.mu.Unlock()
		return value, err
	}
	// Add the wait relationship while creator identity is stable under the lock.
	// A cycle must fail before blocking, otherwise both creators could wait forever.
	if err := e.waitEdge(t, s.task); err != nil {
		e.mu.Unlock()
		return nil, err
	}
	done, creator := s.done, s.task
	e.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
		e.mu.Lock()
		e.unwait(t, creator)
		e.mu.Unlock()
		return nil, ctx.Err()
	}
	e.mu.Lock()
	e.unwait(t, creator)
	value, err := s.value, s.err
	e.mu.Unlock()
	return value, err
}
