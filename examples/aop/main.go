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
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/longxi-go/ioc"
)

const (
	commandName   = "aop"
	scenarioFlag  = "scenario"
	scenarioUsage = "Example scenario: success, denied or retry"
	summaryFormat = "scenario=%s value=%q target_calls=%d observations=%d result=%s\n"
	resultSuccess = "success"
	resultDenied  = "denied"
)

func main() {
	if err := runCLI(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runCLI(ctx context.Context, args []string, output, diagnostics io.Writer) error {
	flags := flag.NewFlagSet(commandName, flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	chosen := flags.String(scenarioFlag, string(successScenario), scenarioUsage)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errScenario
	}
	return runScenario(ctx, output, scenario(*chosen))
}

func run(ctx context.Context, output io.Writer) error {
	return runScenario(ctx, output, successScenario)
}

// runScenario owns one application per run so target state and observations
// cannot leak between scenarios. Expected policy denial is printed as an outcome;
// framework, cleanup and unexpected business failures still fail the command.
func runScenario(ctx context.Context, output io.Writer, chosen scenario) (result error) {
	if !chosen.valid() {
		return errScenario
	}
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
	counts, err := application.GetBean[*InvocationCounts](ctx)
	if err != nil {
		return err
	}
	value, _, businessErr := orders.Get(withScenario(ctx, chosen), "")
	resultKind := resultSuccess
	if businessErr != nil {
		if chosen != deniedScenario || !errors.Is(businessErr, errDenied) {
			return businessErr
		}
		resultKind = resultDenied
	}
	_, err = fmt.Fprintf(output, summaryFormat, chosen, value,
		counts.targets.Load(), counts.observations.Load(), resultKind)
	return err
}
