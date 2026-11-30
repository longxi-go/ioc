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
	"errors"
	"os"
	"path/filepath"
)

// materializeAnalysisAdditions fills only missing files inside the private
// inspection module. go/packages reads files before invoking ParseFile, so
// physically present bootstrap inputs can use dependency export data. The
// files are removed before final validation and stale-output comparisons.
func materializeAnalysisAdditions(g *generation) (func() error, error) {
	var created []string
	cleanup := func() error {
		var result error
		for _, path := range created {
			result = errors.Join(result, os.Remove(path))
		}
		return result
	}
	if !g.options.isolated {
		return cleanup, nil
	}
	for path, source := range g.overlay {
		relative, err := filepath.Rel(g.module.Dir, path)
		if err != nil || !safeRelative(relative) {
			continue
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			continue
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, inspectionFilePermissions)
		if err != nil {
			return nil, errors.Join(err, cleanup())
		}
		created = append(created, path)
		_, writeErr := file.Write(source)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return nil, errors.Join(err, cleanup())
		}
	}
	return cleanup, nil
}
