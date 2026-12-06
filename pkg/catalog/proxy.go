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

package catalog

import (
	"slices"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/bean"
)

const invalidProxyOverrideMessage = "invalid or duplicate application proxy override"

func applyProxyOverrides(plan bean.Plan, registrations []bean.Registration) error {
	seen := map[string]bool{}
	for _, override := range plan.Proxies {
		index := slices.IndexFunc(registrations, func(r bean.Registration) bool {
			return r.Definition.ID == override.ID
		})
		if index < 0 || seen[override.ID] || override.Factory == nil || override.Accept == nil || len(override.Contracts) == 0 {
			return &gs.Error{
				Code:    gs.InvalidDefinition,
				Bean:    override.ID,
				Message: invalidProxyOverrideMessage,
			}
		}
		seen[override.ID] = true
		r := &registrations[index]
		r.Proxy, r.AcceptProxy = override.Factory, override.Accept
		r.Definition.Contracts = slices.Clone(override.Contracts)
		if err := r.Validate(); err != nil {
			return err
		}
	}
	return nil
}
