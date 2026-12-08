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

package httpcompiler

import (
	"fmt"
	"strings"
	"unicode"

	httpannotation "github.com/longxi-go/gosr/pkg/annotation/http"
	env "github.com/longxi-go/gosr/pkg/environment"
)

// Marker and Controller identify the only HTTP declaration protocol understood by
// core; concrete transport rules such as wildcard matching belong to adapters.
const (
	Controller              = httpannotation.ControllerName
	Marker                  = httpannotation.RequestMappingName
	Prefix                  = "http:"
	invalidPathFormat       = "invalid HTTP path %q"
	pathSeparator           = "/"
	repeatedPathSeparator   = pathSeparator + pathSeparator
	forbiddenPathCharacters = "?#%\\"
	currentPathSegment      = "."
	parentPathSegment       = ".."
)

// MarkerValue carries one decoded method/path pair into route validation and
// backend-independent declaration assembly.
type MarkerValue struct {
	Method string
	Path   string
}

// Path joins boundary slashes without cleaning meaningful endpoint trailing slashes
// or silently accepting ambiguous paths. Empty base denotes a standalone handler.
func Path(base, endpoint string) (string, error) {
	// 1. Validate each input before joining. Cleaning would silently reinterpret
	// duplicate separators, dot segments or escaped routing syntax.
	for _, p := range []string{base, endpoint} {
		if p == "" {
			continue
		}
		invalidSeparator := !strings.HasPrefix(p, pathSeparator) || strings.Contains(p, repeatedPathSeparator)
		invalidCharacters := strings.ContainsAny(p, forbiddenPathCharacters) || strings.Contains(p, env.PlaceholderPrefix)
		invalidWhitespace := strings.IndexFunc(p, unicode.IsSpace) >= 0 || strings.IndexFunc(p, unicode.IsControl) >= 0
		if invalidSeparator || invalidCharacters || invalidWhitespace {
			return "", fmt.Errorf(invalidPathFormat, p)
		}
		for segment := range strings.SplitSeq(p, pathSeparator) {
			if segment == currentPathSegment || segment == parentPathSegment {
				return "", fmt.Errorf(invalidPathFormat, p)
			}
		}
	}
	// 2. Join only boundary slashes; preserve an endpoint's trailing slash for
	// adapters whose routing distinguishes /resource from /resource/.
	if endpoint == "" {
		return base, nil
	}
	if base == "" || base == pathSeparator {
		return endpoint, nil
	}
	return strings.TrimRight(base, pathSeparator) + pathSeparator + strings.TrimLeft(endpoint, pathSeparator), nil
}
