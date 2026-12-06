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
	"go/token"
	"go/types"

	core "github.com/longxi-go/gosr/pkg/annotation"
	"github.com/longxi-go/ioc/internal/pointcut"
	"golang.org/x/tools/go/packages"
)

type aopPackage struct {
	pkg          *packages.Package
	methods      map[*types.Func]annotation
	aspects      map[*types.Named]*aspectModel
	declarations map[token.Pos]annotation
}

type aspectModel struct {
	Type      *types.Named
	Package   *packageModel
	Group     string
	Pointcuts map[string]pointcut.Declaration
	Advices   []*adviceModel
}

type adviceModel struct {
	Observe    bool
	Aspect     *aspectModel
	Bean       *recipe
	Method     *types.Func
	Annotation annotation
	Selector   pointcut.Expression
	Order      *int
}

type proxyModel struct {
	TargetOverride types.Type
	Name           string
	Methods        []*proxyMethod
	Variants       []proxyVariant
}

type proxyVariant struct {
	Type    types.Type
	Methods []*proxyMethod
}

type proxyPolicy struct {
	Declared        bool
	Enabled         bool
	InterfaceOnly   bool
	Implementations []types.Type
}

type proxyMethod struct {
	Native      bool
	Method      *types.Func
	Interfaces  []types.Type
	Annotations []core.Usage
	Advices     []*adviceModel
}
