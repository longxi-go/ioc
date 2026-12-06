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

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/longxi-go/ioc"
)

func main() {
	if err := run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, output io.Writer) (result error) {
	application, err := ioc.NewApplicationContext(ctx)
	if err != nil {
		return err
	}
	defer func() {
		result = errors.Join(result, application.Close(context.WithoutCancel(ctx)))
	}()
	if err := application.Start(ctx); err != nil {
		return err
	}
	orders, err := application.GetBean[Orders](ctx)
	if err != nil {
		return err
	}
	value, attempts, err := orders.Get(ctx, "")
	if err != nil {
		return err
	}
	aspect, err := application.GetBean[*OrderAspect](ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "%s attempts=%d observations=%d\n", value, attempts, aspect.observed.Load())
	return err
}
