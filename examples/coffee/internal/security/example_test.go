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

package security_test

import (
	"context"
	"fmt"

	"github.com/longxi-go/ioc/examples/coffee/internal/security"
)

func ExampleRequire() {
	// A trusted verifier normally constructs the Principal after authentication.
	principal, err := security.NewPrincipal("counter-1", security.Cashier)
	if err != nil {
		panic(err)
	}
	ctx := security.WithPrincipal(context.Background(), principal)
	fmt.Println(security.Require(ctx, security.CreateOrders))
	fmt.Println(security.Require(ctx, security.DeleteOrders))
	// Output:
	// <nil>
	// permission denied
}
