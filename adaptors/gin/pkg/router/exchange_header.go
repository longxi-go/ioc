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

package router

import (
	"net/http"
	"net/textproto"
	"slices"
	"strings"
)

func headerValues(header http.Header, name string) []string {
	keys := matchingHeaderKeys(header, name)
	values := make([]string, 0)
	for _, key := range keys {
		values = append(values, header[key]...)
	}
	return values
}

func headerNames(header http.Header) []string {
	canonical := make(map[string]string, len(header))
	for name := range header {
		folded := strings.ToLower(name)
		current, found := canonical[folded]
		if !found || name < current {
			canonical[folded] = textproto.CanonicalMIMEHeaderKey(name)
		}
	}
	names := make([]string, 0, len(canonical))
	for _, name := range canonical {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func setHeaderValues(header http.Header, name string, values []string) {
	deleteHeaderValues(header, name)
	if len(values) != 0 {
		header[textproto.CanonicalMIMEHeaderKey(name)] = append([]string(nil), values...)
	}
}

func deleteHeaderValues(header http.Header, name string) {
	for _, key := range matchingHeaderKeys(header, name) {
		delete(header, key)
	}
}

func matchingHeaderKeys(header http.Header, name string) []string {
	keys := make([]string, 0, 1)
	for key := range header {
		if strings.EqualFold(key, name) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}
