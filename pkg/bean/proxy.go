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

package bean

import (
	"slices"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/aop"
)

// ProxyOverride binds an application-compiled interface plan to one published
// library definition. It changes publication only; the owner retains its raw
// factory, lifecycle adapters, scope and cleanup record.
type ProxyOverride struct {
	ID        string
	Factory   aop.ProxyFactory
	Accept    AcceptFunc
	Contracts []gs.Contract
}

// CloneProxyOverrides separates mutable contract sequences across catalogs.
func CloneProxyOverrides(source []ProxyOverride) []ProxyOverride {
	result := slices.Clone(source)
	for i := range result {
		result[i].Contracts = slices.Clone(result[i].Contracts)
	}
	return result
}
