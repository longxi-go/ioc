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

package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalysisAdditionsBelongOnlyToPrivateView(t *testing.T) {
	for _, isolated := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, generatedFileName)
		g := generation{
			options: Options{
				isolated: isolated,
			},
			module: module{
				Dir: dir,
			},
			overlay: map[string][]byte{path: []byte("package fixture\n")},
		}
		cleanup, err := materializeAnalysisAdditions(&g)
		if err != nil {
			t.Fatal(err)
		}
		_, statErr := os.Stat(path)
		if isolated && statErr != nil {
			t.Fatalf("missing private source: %v", statErr)
		}
		if !isolated && !os.IsNotExist(statErr) {
			t.Fatalf("wrote original source: %v", statErr)
		}
		if err := cleanup(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("temporary source survived: %v", err)
		}
	}
}
