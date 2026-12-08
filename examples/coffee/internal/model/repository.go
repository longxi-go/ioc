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

package model

import (
	"context"
	"time"
)

// Repository owns atomic version/state checks as well as persistence. Contexts
// must be non-nil and apply to the whole operation. Returned values are usable
// only when the error is nil; implementations return detached snapshots and
// leave event publication to the caller after a successful commit.
type Repository interface {
	// Create validates editable details, derives prices from the menu and starts
	// at Placed/version 1. now supplies both timestamps.
	Create(context.Context, Details, time.Time) (Order, error)
	// Get distinguishes invalid identities from missing persisted orders.
	Get(context.Context, int64) (Order, error)
	// List validates explicit bounds and returns newest identities first, with
	// count and rows drawn from the same database snapshot.
	List(context.Context, Query) (Page, error)
	// Update permits edits only while Placed, preserving creation time and
	// advancing the observed version atomically. now sets the update timestamp.
	Update(context.Context, Edit, time.Time) (Order, error)
	// Transition requires a legal workflow edge and the observed version. A
	// success increments the version and sets the timestamp from now.
	Transition(context.Context, Change, time.Time) (Order, error)
	// Delete requires Cancelled and the observed version, returning the removed
	// snapshot so a post-commit event can still describe the deleted order.
	Delete(context.Context, Mutation) (Order, error)
}
