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

package access

import (
	"context"
	"sync"
)

// Failure is an application log category, never a raw error message.
type Failure string

const (
	Unauthenticated Failure = "access:unauthenticated"
	Forbidden       Failure = "access:forbidden"
	Panicked        Failure = "http:panic"
	ClientFailure   Failure = "http:client"
	ServerFailure   Failure = "http:server"
)

// Snapshot detaches scalar log attribution without retaining request objects.
type Snapshot struct {
	Operation string
	Actor     string
	Failure   Failure
}

// Record belongs to one request. Advice may annotate it while the HTTP owner
// snapshots it after unwind; the mutex also supports joined concurrent work.
type Record struct {
	mu    sync.Mutex
	value Snapshot
}

type recordKey struct{}

// Begin creates independent attribution storage; nested requests do not reuse a
// parent's record. ctx must be non-nil and retains its cancellation and identity.
func Begin(ctx context.Context) (context.Context, *Record) {
	record := &Record{}
	return context.WithValue(ctx, recordKey{}, record), record
}

// Snapshot returns a stable copy; it grants no access to the live request.
func (r *Record) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.value
}

// Operation records the statically selected operation, not an untrusted URL.
func Operation(ctx context.Context, operation string) {
	if record, ok := ctx.Value(recordKey{}).(*Record); ok {
		record.mu.Lock()
		record.value.Operation = operation
		record.mu.Unlock()
	}
}

// Actor accepts only the identifier produced by credential verification.
func Actor(ctx context.Context, actor string) {
	if record, ok := ctx.Value(recordKey{}).(*Record); ok {
		record.mu.Lock()
		record.value.Actor = actor
		record.mu.Unlock()
	}
}

// Fail records a bounded category; errors, headers and bodies never enter it.
func Fail(ctx context.Context, failure Failure) {
	if record, ok := ctx.Value(recordKey{}).(*Record); ok {
		record.mu.Lock()
		record.value.Failure = failure
		record.mu.Unlock()
	}
}
