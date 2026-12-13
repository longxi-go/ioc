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

package aop_test

import (
	"context"
	"fmt"

	"github.com/longxi-go/ioc/pkg/aop"
)

func ExampleRun() {
	host := &admissionHost{}
	err := aop.Run(aop.Options{
		Context: context.Background(),
		Host:    host,
	}, func(ctx context.Context, call *aop.Call) error {
		node, err := call.Node(ctx, nil)
		if err != nil {
			return err
		}
		defer node.Close()
		return node.Step(ctx, func(context.Context) error {
			return nil
		})
	})
	fmt.Println(err, host.released.Load())
	// Output: <nil> true
}
