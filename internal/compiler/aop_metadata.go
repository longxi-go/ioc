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
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"slices"

	core "github.com/longxi-go/gosr/pkg/annotation"
)

const conflictingEffectiveAnnotationFormat = "conflicting effective annotation %s.%s at %s and %s"

func effectiveMethodAnnotations(implementationType types.Type, method *proxyMethod, metadata map[*types.Func]annotation) ([]core.Usage, error) {
	var sources []annotation
	for _, exposed := range method.Interfaces {
		iface := exposed.Underlying().(*types.Interface)
		for i := 0; i < iface.NumMethods(); i++ {
			declaration := iface.Method(i)
			if declaration.Name() == method.Method.Name() {
				sources = append(sources, metadata[declaration.Origin()])
			}
		}
	}
	if implementationType != nil {
		if implementation := types.NewMethodSet(implementationType).Lookup(method.Method.Pkg(), method.Method.Name()); implementation != nil {
			function := implementation.Obj().(*types.Func)
			sources = append(sources, metadata[function.Origin()])
		}
	}
	return mergeMethodAnnotations(sources)
}

// Repeatable schemas do not imply union or inheritance across declarations.
func mergeMethodAnnotations(sources []annotation) ([]core.Usage, error) {
	groups := map[core.Identity][]core.Usage{}
	var identities []core.Identity
	for _, source := range sources {
		incoming := map[core.Identity][]core.Usage{}
		var order []core.Identity
		for _, usage := range source.usages {
			if _, exists := incoming[usage.Definition]; !exists {
				order = append(order, usage.Definition)
			}
			incoming[usage.Definition] = append(incoming[usage.Definition], usage)
		}
		for _, identity := range order {
			usages := incoming[identity]
			if previous, exists := groups[identity]; exists {
				if !slices.EqualFunc(previous, usages, equalUsageValues) {
					return nil, fmt.Errorf(conflictingEffectiveAnnotationFormat, identity.PackagePath, identity.Name, previous[0].Position, usages[0].Position)
				}
				for i := range previous {
					positions := slices.Clone(previous[i].Sources)
					if len(positions) == 0 {
						positions = []token.Position{previous[i].Position}
					}
					incoming := usages[i].Sources
					if len(incoming) == 0 {
						incoming = []token.Position{usages[i].Position}
					}
					for _, position := range incoming {
						if !slices.Contains(positions, position) {
							positions = append(positions, position)
						}
					}
					previous[i].Sources = positions
				}
				continue
			}
			identities = append(identities, identity)
			groups[identity] = usages
		}
	}
	var result []core.Usage
	for _, identity := range identities {
		result = append(result, groups[identity]...)
	}
	return result, nil
}

func equalUsageValues(a, b core.Usage) bool {
	if a.Definition != b.Definition || len(a.Attributes) != len(b.Attributes) {
		return false
	}
	for _, left := range a.Attributes {
		found := false
		for _, right := range b.Attributes {
			if left.Name == right.Name {
				found = equalAnnotationValue(left.Value, right.Value)
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func equalAnnotationValue(a, b core.Value) bool {
	if a.Kind() != b.Kind() {
		return false
	}
	switch a.Kind() {
	case core.ListKind:
		return slices.EqualFunc(a.Items(), b.Items(), equalAnnotationValue)
	case core.TypeRefKind:
		left, _ := a.Reference()
		right, _ := b.Reference()
		if left.PackagePath != "" && right.PackagePath != "" {
			return left.PackagePath == right.PackagePath && left.Name == right.Name
		}
		return left.Expression == right.Expression
	case core.IntegerKind, core.FloatKind:
		left, _ := a.Scalar()
		right, _ := b.Scalar()
		kind := token.INT
		if a.Kind() == core.FloatKind {
			kind = token.FLOAT
		}
		return constant.Compare(constant.MakeFromLiteral(left, kind, 0), token.EQL, constant.MakeFromLiteral(right, kind, 0))
	default:
		left, _ := a.Scalar()
		right, _ := b.Scalar()
		return left == right
	}
}
