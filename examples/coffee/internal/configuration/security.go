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

package configuration

// SecurityUsersKey is the exact composite property holding local account records.
// Use a structured configuration source; numeric path fragments are not array keys.
const SecurityUsersKey = "cafe.security.users"

// Security configures the default credential verifier. No account or password is
// compiled into the example; a replacement Verifier can use a different source.
type Security struct {
	Users []User
}

// User is startup binding data, not an authenticated identity. PasswordHash is a
// bcrypt hash; only configured role names become permissions after validation.
type User struct {
	Name         string
	PasswordHash string `property:"password-hash"`
	Roles        []string
}
