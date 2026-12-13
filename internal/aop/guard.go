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
	"sync"

	"github.com/longxi-go/gosr/pkg/aop"
)

// guard closes admission before waiting for work already admitted by this node.
type guard struct {
	mu        sync.Mutex
	active    bool
	used      bool
	replaying bool
	busy      bool
	running   sync.WaitGroup
}

func (g *guard) check() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.active {
		return &aop.Error{
			Code: aop.ProtocolMisuse,
		}
	}
	return nil
}

func (g *guard) enter() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.active || g.used || g.replaying {
		return &aop.Error{
			Code: aop.ProtocolMisuse,
		}
	}
	// Commit the single-use permit while holding the same lock as close;
	// Close must never miss work admitted just before it starts waiting.
	g.used = true
	g.running.Add(1)
	return nil
}

func (g *guard) enterReplay() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.active || g.used || g.busy {
		return &aop.Error{
			Code: aop.ProtocolMisuse,
		}
	}
	// replaying permanently excludes ordinary Next; busy excludes only an
	// overlapping attempt, so a completed Replay may be followed by another.
	g.replaying, g.busy = true, true
	g.running.Add(1)
	return nil
}

func (g *guard) finishReplay() {
	g.mu.Lock()
	g.busy = false
	g.mu.Unlock()
	g.running.Done()
}

func (g *guard) close() {
	g.mu.Lock()
	// Revoke first, then wait without the lock so admitted work can finish.
	g.active = false
	g.mu.Unlock()
	g.running.Wait()
}
