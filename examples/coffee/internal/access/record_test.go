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
	"testing"
)

func TestRecordIsRequestLocalAndSnapshotDetached(t *testing.T) {
	ctx, record := Begin(context.Background())
	Operation(ctx, "Orders.Get")
	Actor(ctx, "cashier")
	Fail(ctx, Forbidden)
	snapshot := record.Snapshot()
	if snapshot.Operation != "Orders.Get" || snapshot.Actor != "cashier" || snapshot.Failure != Forbidden {
		t.Fatalf("missing request attribution: %+v", snapshot)
	}
	other, separate := Begin(ctx)
	Operation(other, "Orders.List")
	if separate.Snapshot().Operation != "Orders.List" || record.Snapshot() != snapshot {
		t.Fatal("nested request record mutated its parent")
	}
	Actor(ctx, "manager")
	if snapshot.Actor != "cashier" {
		t.Fatal("snapshot changed after publication")
	}
}

func TestRecordConcurrentAccess(t *testing.T) {
	ctx, record := Begin(context.Background())
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			Operation(ctx, "Orders.Get")
			Actor(ctx, "cashier")
			Fail(ctx, Forbidden)
			_ = record.Snapshot()
		})
	}
	workers.Wait()
	if record.Snapshot().Failure != Forbidden {
		t.Fatal("missing failure classification")
	}
	// Service calls may run without an HTTP request record.
	Operation(context.Background(), "Orders.Get")
	Actor(context.Background(), "cashier")
	Fail(context.Background(), Forbidden)
}
