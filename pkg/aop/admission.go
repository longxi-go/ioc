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

	contract "github.com/longxi-go/gosr/pkg/aop"
)

// ReleaseFunc relinquishes one admitted invocation after all downstream work
// and invocation-owned cleanup. A panic from Release is classified as a
// cleanup failure; it cannot replace an earlier target or Advice panic.
type ReleaseFunc = func()

// Admission pairs the effective owner context with its matching release.
// Implementations must reject closed owners before transferring this capability.
// The invocation engine calls Release exactly once after downstream cleanup.
type Admission struct {
	Context context.Context
	Release ReleaseFunc
}

// Host is implemented by a container for one target allocation. Acquiring a
// context alone does not grant invocation rights after the allocation closes.
type Host interface {
	// Admit checks the caller Context against this target's actual owner and
	// transfers an effective Context plus a release callback on success. The
	// caller holds that admission through downstream execution and cleanup.
	Admit(context.Context) (Admission, error)
}

func admissionCleanup(release ReleaseFunc) contract.CleanupFunc {
	return func() error {
		release()
		return nil
	}
}
