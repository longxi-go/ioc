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

package compiler

import (
	core "github.com/longxi-go/gosr/pkg/annotation"
	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"
	"github.com/longxi-go/ioc/internal/httpcompiler"
)

// annotation is the domain boundary after source validation. Presence, selectors,
// independent conditions and HTTP routes remain typed instead of sample objects.
type annotation struct {
	usages                                                []core.Usage
	source                                                *sourceannotation.SourceFile
	present                                               map[string]bool
	name                                                  string
	aliases, qualifiers, exposed, prerequisites, profiles []string
	scope                                                 string
	parameters                                            []parameterMarker
	properties                                            []propertyMarker
	onBean, onMissingBean                                 []conditionalMarker
	order                                                 *int
	routes                                                []httpcompiler.MarkerValue
}

type parameterMarker struct {
	Parameter  string
	Name       string
	Qualifiers []string
}

type propertyMarker struct {
	Prefix         string
	Name           []string
	HavingValue    *string
	MatchIfMissing bool
}

func (a annotation) flag(key string) bool {
	return a.present[key]
}

func (a annotation) empty() bool {
	return len(a.present) == 0
}

func (a annotation) one(key string) string {
	switch key {
	case markerName:
		return a.name
	case markerScope:
		return a.scope
	default:
		return ""
	}
}

func (a annotation) strings(key string) []string {
	switch key {
	case markerAlias:
		return a.aliases
	case markerQualifier:
		return a.qualifiers
	case markerExpose:
		return a.exposed
	case markerDependsOn:
		return a.prerequisites
	default:
		return nil
	}
}
