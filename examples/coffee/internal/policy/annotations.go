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

package policy

// Authenticated marks HTTP entries requiring a verified Principal before decoding.
// It is method metadata, not an IoC scope or a built-in framework annotation.
// +at:annotation:Definition
// +at:annotation:Target={method}
type Authenticated struct{}

// RequestLogged selects a generated entry's logical method for HTTP access logs.
// Final response commitment remains the HTTP completion boundary's responsibility.
// +at:annotation:Definition
// +at:annotation:Target={method}
type RequestLogged struct{}

// RequiresPermission protects a business use case even outside HTTP dispatch.
// +at:annotation:Definition
// +at:annotation:Target={method}
type RequiresPermission struct {
	// Value is interpreted by the application policy, not the annotation compiler.
	// +at:annotation:Attribute:name=value
	Value string
}
