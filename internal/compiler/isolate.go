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
	"errors"
	"os"
	"path/filepath"
)

const inspectionDirectoryPattern = "ioc-inspect-*"

// isolateReadOnly gives Go tooling private module metadata and copied source
// views. This avoids restoring files after a tool writes them, which would race
// user edits and would make read-only commands observable as writers.
func isolateReadOnly(ctx context.Context, options Options) (report *Report, resultErr error) {
	// 1. Locate the caller's real module before constructing a private view.
	// Relative package patterns and module replacements must keep their original
	// meaning even though Go tooling will run in another directory.
	originalDir := options.Dir
	if originalDir == "" {
		originalDir = currentDirectory
	}
	originalDir, err := filepath.Abs(originalDir)
	if err != nil {
		return nil, err
	}
	root, err := loadModule(ctx, originalDir)
	if err != nil {
		return nil, err
	}
	// 2. Give the invocation its own source/module-metadata copies. Cleanup is
	// deferred immediately so failures during discovery or copying do not leak
	// the view; retain a removal error alongside the original inspection error.
	temporary, err := os.MkdirTemp("", inspectionDirectoryPattern)
	if err != nil {
		return nil, err
	}
	defer func() {
		resultErr = errors.Join(resultErr, os.RemoveAll(temporary))
	}()

	// 3. Mirror workspace members and rewrite local module/workspace paths to
	// those mirrors. An external local replacement remains external; this view
	// isolates owned files, not every filesystem resource reachable by a symlink.
	workspace := inspectionWorkspace{
		originalDir: originalDir,
		root:        root,
		temporary:   temporary,
	}
	if err := workspace.discover(ctx); err != nil {
		return nil, err
	}
	if err := workspace.copyModules(); err != nil {
		return nil, err
	}
	// 4. Pass the private workspace through this invocation's Context rather
	// than changing process-wide environment variables. Concurrent inspections
	// and application builds must not inherit each other's module selection.
	env, err := inspectionEnvironment(ctx, originalDir)
	if err != nil {
		return nil, err
	}
	workPath, err := workspace.writeWorkspace()
	if err != nil {
		return nil, err
	}
	env = replaceEnvironment(env, goWorkKey, workPath)
	options, err = workspace.options(options)
	if err != nil {
		return nil, err
	}
	// 5. Run normal compilation and translate report paths back to the caller's
	// files, including a partial report returned with an error. Diagnostics must
	// remain actionable after the temporary view has been removed.
	report, resultErr = Run(context.WithValue(ctx, environmentKey{}, env), options)
	workspace.restore(report)
	return report, resultErr
}
