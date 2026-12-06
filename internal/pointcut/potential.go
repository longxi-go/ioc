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

package pointcut

// MayMatch permits conservative source discovery when implementation annotations
// are not yet known. Execution identities remain exact; unknown annotation atoms
// never become an implicit negative match or an interface-only fallback.
func (e Expression) MayMatch(method Method) bool {
	return possible(e.root, method, make(map[*node]possibilities)).yes
}

type possibilities struct {
	yes, no bool
}

func possible(n *node, method Method, cache map[*node]possibilities) possibilities {
	if n == nil {
		return possibilities{
			no: true,
		}
	}
	if value, found := cache[n]; found {
		return value
	}
	value := possibleNode(n, method, cache)
	cache[n] = value
	return value
}

func possibleNode(n *node, method Method, cache map[*node]possibilities) possibilities {
	if n.op == atomOperation {
		if n.atom.Kind == Annotation {
			return possibilities{
				yes: true,
				no:  true,
			}
		}
		matched := matchesAtom(n.atom, method)
		return possibilities{
			yes: matched,
			no:  !matched,
		}
	}
	left := possible(n.left, method, cache)
	if n.op == notOperation {
		return possibilities{
			yes: left.no,
			no:  left.yes,
		}
	}
	right := possible(n.right, method, cache)
	if n.op == andOperation {
		return possibilities{
			yes: left.yes && right.yes,
			no:  left.no || right.no,
		}
	}
	return possibilities{
		yes: left.yes || right.yes,
		no:  left.no && right.no,
	}
}
