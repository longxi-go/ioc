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

package security

// Role identifies the application-owned capability set, independent of HTTP.
type Role string

const (
	Cashier Role = "cashier"
	Barista Role = "barista"
	Manager Role = "manager"
)

// Permission names a use case; unknown permissions are never granted.
type Permission string

const (
	ReadOrders    Permission = "orders:read"
	CreateOrders  Permission = "orders:create"
	EditOrders    Permission = "orders:edit"
	CancelOrders  Permission = "orders:cancel"
	PrepareOrders Permission = "orders:prepare"
	ReadyOrders   Permission = "orders:ready"
	CollectOrders Permission = "orders:collect"
	DeleteOrders  Permission = "orders:delete"
)

type roleSet uint8

const (
	cashierRole roleSet = 1 << iota
	baristaRole
	managerRole
)

func (roles roleSet) allows(permission Permission) bool {
	// Reject unknown operations before consulting the manager override. Adding a
	// role must not accidentally grant an unrecognized or misspelled permission.
	var permitted roleSet
	switch permission {
	case ReadOrders:
		permitted = cashierRole | baristaRole | managerRole
	case CreateOrders, EditOrders, CancelOrders:
		permitted = cashierRole | managerRole
	case PrepareOrders, ReadyOrders, CollectOrders:
		permitted = baristaRole | managerRole
	case DeleteOrders:
		permitted = managerRole
	default:
		return false
	}
	return roles&permitted != 0
}
