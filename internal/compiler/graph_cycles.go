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
	gs "github.com/longxi-go/gosr/pkg/ioc"
)

const directDependencyCycleMessage = "direct dependency cycle"

type dependencyTraversal struct {
	graph *graphValidation
	state map[string]visitState
	path  []string
}

func (g *graphValidation) validateCycles() error {
	traversal := dependencyTraversal{
		graph: g,
		state: make(map[string]visitState),
	}
	for _, r := range g.recipes {
		if err := traversal.visit(r.Definition.ID); err != nil {
			return err
		}
	}
	return nil
}

func (v *dependencyTraversal) visit(id string) error {
	// 1. A back-edge to the active DFS path is a construction cycle. A previously
	// completed subtree is different: two Beans may legitimately share it, as in
	// a diamond graph. Keep those states distinct to avoid false positives.
	if v.state[id] == visiting {
		return &gs.Error{
			Code:   gs.DependencyCycle,
			Bean:   id,
			Source: v.graph.byID[id].Definition.Source,
			// Detach the diagnostic from the mutable traversal stack before
			// later unwinding can reuse its backing array.
			Path:    append(append([]string{}, v.path...), id),
			Message: directDependencyCycleMessage,
		}
	}
	if v.state[id] == visited {
		return nil
	}
	// 2. Follow only certain direct construction edges. Deferred Providers and
	// condition-dependent candidates are validated at their actual resolution
	// boundary; treating every possible candidate as certain would reject valid
	// graphs whose alternatives can never be active together.
	v.state[id] = visiting
	v.path = append(v.path, id)
	for _, next := range v.graph.direct[id] {
		if err := v.visit(next); err != nil {
			return err
		}
	}
	// 3. Complete a node only after every direct dependency has completed. Remove
	// it from the active path so a later shared dependency is not mistaken for
	// recursive construction.
	v.path = v.path[:len(v.path)-1]
	v.state[id] = visited
	return nil
}
