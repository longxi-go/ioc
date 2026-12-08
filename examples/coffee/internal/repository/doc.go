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

// Package repository persists orders through bound SQL and versioned SQLite
// transactions. The infrastructure-owned pool opens immediate transactions so
// version/state checks and writes share one lock boundary. A list count and its
// rows share one transaction snapshot. Returned orders are detached values with
// UTC millisecond timestamps; this package neither publishes events nor maps
// failures to HTTP responses, and never closes the borrowed connection pool.
package repository
