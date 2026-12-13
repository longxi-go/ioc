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
	"go/types"

	core "github.com/longxi-go/gosr/pkg/annotation"

	"github.com/longxi-go/gosr/pkg/codegen/generated"

	sourceannotation "github.com/longxi-go/gosr/tools/pkg/annotation"

	gs "github.com/longxi-go/gosr/pkg/ioc"
	"github.com/longxi-go/ioc/pkg/bean"
	http "github.com/longxi-go/ioc/pkg/codegen/http"
)

const (
	runtimeModule                        = "github.com/longxi-go/ioc"
	contractsModule                      = "github.com/longxi-go/gosr"
	contractsPackage                     = contractsModule + "/pkg/ioc"
	eventPackage                         = "github.com/longxi-go/gosr/pkg/event"
	generatorID      generated.Generator = "ioc"
	generatedHeader                      = generated.Prefix + string(generatorID) + generated.Suffix
	schema                               = 7
)

// Options is private to the compiler boundary; pkg/codegen owns the public API.
type Options struct {
	// Builtins adds framework-provided shorthand bindings without changing canonical identities.
	Builtins                []core.Builtin
	Dir, Entry              string
	Library, Check, Inspect bool
	Tags, Roots             []string
	HTTP                    http.Adapter
	isolated                bool
}

// Report is the detached result used by the public facade and command runner.
type Report struct {
	Definitions []gs.BeanDefinition
	Files       []string
	Diagnostics []string
	Edges       []Edge
}

// Edge records a declared potential dependency, including deferred access.
type Edge struct {
	From, To string
	Kind     EdgeKind
	Source   gs.Source
	Access   gs.Access
}

type typeSpec struct {
	Code    string
	Imports map[string]string
	Hidden  []string
}

type shape struct {
	Kind dependencyKind
	Type types.Type
	Elem *shape
}

type argument struct {
	Shape   *shape
	Field   string
	Context bool
	Port    int
}

type recipe struct {
	AssemblyProcessor bool
	ProxyPolicy       proxyPolicy
	Proxy             *proxyModel
	Aspect            *aspectModel
	Definition        gs.BeanDefinition
	Package           string
	Function          string
	Component         string
	Result            types.Type
	Error             bool
	Args              []argument
	Exposed           []types.Type
	Conditions        []condition
	Hooks             []lifecycleHook
	ListenerType      bool
	Listeners         []listener
}

type listener struct {
	Method, ID string
	Event      types.Type
	Source     gs.Source
	Order      *int
	Lifecycle  bool
}

type condition = bean.Condition

type packageModel struct {
	Overrides       []*recipe
	AOP             *aopPackage
	AOPValueOrigins []types.Type
	Annotations     *sourceannotation.SourceCompiler
	Path, Name, Dir string
	Recipes         []*recipe
	Pkg             *types.Package
	Sources         map[string]string
	Constraint      string
	HTTP            http.Package
}
