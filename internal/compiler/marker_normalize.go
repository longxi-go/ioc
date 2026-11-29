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

// normalizeMarkers translates structured source attributes to the internal selector
// representation only after parsing, so legacy supplements remain unknown syntax.
func normalizeMarkers(a annotation) error {
	if a.flag(markerName) {
		if err := validateStaticMarkerValue(a.name); err != nil {
			return err
		}
	}
	for _, value := range append(append(append(append([]string{}, a.aliases...), a.qualifiers...), a.exposed...), a.prerequisites...) {
		if err := validateStaticMarkerValue(value); err != nil {
			return err
		}
	}
	if a.flag(markerScope) {
		if err := validateStaticMarkerValue(a.scope); err != nil {
			return err
		}
	}
	for _, marker := range append(append([]conditionalMarker{}, a.onBean...), a.onMissingBean...) {
		for _, value := range []*string{marker.Type, marker.Name} {
			if value != nil {
				if err := validateStaticMarkerValue(*value); err != nil {
					return err
				}
			}
		}
	}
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
		return fmt.Errorf(staticAnnotationValueCannotContainPlaceholdersFormat, value)
	}
	return nil
}
