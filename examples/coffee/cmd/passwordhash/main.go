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
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/crypto/bcrypt"
)

const (
	maximumPasswordBytes = 72
	lineTerminatorBytes  = 2
	inputOverflowBytes   = 1
	invalidInputMessage  = "password input must contain one nonempty line of at most 72 bytes"
	lineFeed             = "\n"
	carriageReturnLF     = "\r\n"
)

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(input io.Reader, output io.Writer) error {
	// 1. Bound input before allocation; bcrypt rejects passwords beyond 72 bytes.
	// Read one extra byte to distinguish overflow from an exact terminal CRLF.
	password, err := io.ReadAll(io.LimitReader(input, maximumPasswordBytes+lineTerminatorBytes+inputOverflowBytes))
	if err != nil {
		return err
	}
	defer clear(password)
	if bytes.HasSuffix(password, []byte(carriageReturnLF)) {
		password = bytes.TrimSuffix(password, []byte(carriageReturnLF))
	} else {
		password = bytes.TrimSuffix(password, []byte(lineFeed))
	}
	if len(password) == 0 || len(password) > maximumPasswordBytes || bytes.ContainsAny(password, carriageReturnLF) {
		return errors.New(invalidInputMessage)
	}
	// 2. Hash only after validation, and write no plaintext or auxiliary output.
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(output, string(hash))
	return err
}
