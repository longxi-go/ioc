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
	"errors"
	"fmt"
	"strings"

	env "github.com/longxi-go/gosr/pkg/environment"
)

const (
	staticAnnotationValueCannotContainPlaceholdersFormat = "static annotation value %q cannot contain placeholders"
	staticAnnotationValueMustBeNonblankMessage           = "static annotation value must be nonblank"
)

// normalizeMarkers validates selectors that must be fixed during generation.
// It does not rewrite values or expand Environment placeholders. Runtime property
// predicates intentionally remain outside these static-identity checks.
func normalizeMarkers(a annotation) error {
	// 1. An omitted registration name can be derived later. A supplied name must
	// identify one fixed Bean, including when its supplied value is empty.
	if a.flag(markerName) {
		if err := validateStaticMarkerValue(a.name); err != nil {
			return err
		}
	}
	// 2. Aliases, qualifiers, exposure types and prerequisites participate in
	// generated identity or graph binding. Expanding them at startup would change
	// the graph after generation-time validation, so all must be static/nonblank.
	for _, value := range append(append(append(append([]string{}, a.aliases...), a.qualifiers...), a.exposed...), a.prerequisites...) {
		if err := validateStaticMarkerValue(value); err != nil {
			return err
		}
	}
	if a.flag(markerScope) {
		// Validate the supplied identifier here; scope ownership and lifetime
		// compatibility belong to definition analysis and container assembly.
		if err := validateStaticMarkerValue(a.scope); err != nil {
			return err
		}
	}
	// 3. Conditional selectors retain nil for omitted dimensions. Validate only
	// supplied dimensions here; eligibility analysis owns positive/negative
	// existence semantics once all candidate definitions are available.
	for _, marker := range append(append([]conditionalMarker{}, a.onBean...), a.onMissingBean...) {
		for _, value := range []*string{marker.Type, marker.Name} {
			if value != nil {
				if err := validateStaticMarkerValue(*value); err != nil {
					return err
				}
			}
		}
	}
	// 4. Parameter selectors belong to individual constructor arguments. An empty
	// optional Bean name permits type-based lookup, whereas the parameter name
	// itself and any supplied qualifiers must identify static source entities.
	for _, marker := range a.parameters {
		for _, value := range append([]string{marker.Parameter}, marker.Qualifiers...) {
			if err := validateStaticMarkerValue(value); err != nil {
				return err
			}
		}
		if marker.Name != "" {
			if err := validateStaticMarkerValue(marker.Name); err != nil {
				return err
			}
		}
	}
	// 5. Profile activation is runtime state, but the predicate grammar is known
	// now. Reject malformed negation and placeholders before publishing adapters.
	for _, profile := range a.profiles {
		if err := validateStaticMarkerValue(profile); err != nil {
			return err
		}
		if _, _, err := env.ParseProfilePredicate(profile); err != nil {
			return err
		}
	}
	return nil
}

func validateStaticMarkerValue(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New(staticAnnotationValueMustBeNonblankMessage)
	}
	if strings.Contains(value, env.PlaceholderPrefix) {
		// Runtime substitution is supported for property conditions, not for
		// identities used to build the generated dependency graph.
		return fmt.Errorf(staticAnnotationValueCannotContainPlaceholdersFormat, value)
	}
	return nil
}
