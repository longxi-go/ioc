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

import "errors"

var (
	// ErrInvalid identifies invalid command/query input before persistence.
	ErrInvalid = errors.New("invalid order input")
	// ErrNotFound means no persisted order has the requested identity.
	ErrNotFound = errors.New("order not found")
	// ErrConflict distinguishes stale versions or disallowed state changes from absence.
	ErrConflict = errors.New("order state or version conflict")
)
