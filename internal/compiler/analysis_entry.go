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
	"context"

	"github.com/longxi-go/gosr/tools/pkg/packageload"
	"golang.org/x/tools/go/packages"
)

// selectedEntryPath resolves the entry pattern once. Its types were already
// checked with the roots; reloading their entire dependency graph adds no checks.
func selectedEntryPath(ctx context.Context, g *generation) (string, error) {
	if g.options.Entry == "" {
		return "", nil
	}
	cfg := packageConfig(ctx, packageLoad{
		Dir:     g.dir,
		Tags:    g.options.Tags,
		Overlay: g.overlay,
	})
	cfg.Mode = packages.NeedName
	entries, err := packageload.Load(cfg, g.options.Entry)
	if err != nil {
		return "", err
	}
	if err := packageload.Errors(phaseTypeChecking, entries); err != nil {
		return "", err
	}
	if len(entries) != 1 {
		return "", nil
	}
	return entries[0].PkgPath, nil
}
