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

// Render views separate declared call shape from proxy state and binding policy.
// Fields are source fragments only after static selection and type validation.
type aopFileView struct {
	Pointcuts []string
	Proxies   []aopProxyView
	Bridges   []aopBridgeView
}

type aopProxyView struct {
	Name                     string
	Target                   string
	Bean                     string
	Variants                 []aopVariantView
	TypeSwitch               bool
	UnexpectedImplementation string
	Declarations             []string
	Methods                  []aopMethodView
}

type aopMethodView struct {
	aopFunctionView
	Native              bool
	NativeEntry         string
	HasTyped            bool
	HasReplay           bool
	NeedsTuple          bool
	Records             []string
	MetadataConstructor string
	InterfaceMetadata   []string
	Bindings            []aopBindingView
}

type aopFunctionView struct {
	Name               string
	Field              string
	Parameters         string
	Results            string
	Function           string
	ParameterList      []string
	ArgumentList       []string
	Arguments          string
	EffectiveArguments string
	EntryArguments     string
	ResultNames        string
	ErrorResult        string
	InputContext       string
	HasContext         bool
	HasError           bool
	ParameterMetadata  []string
	ResultMetadata     []string
	ArgumentsMetadata  []string
	ResultSlots        []aopResultView
}

type aopResultView struct {
	Name string
	Type string
}

type aopBindingView struct {
	Kind        aopBindingKind
	ID          string
	Bean        string
	Group       string
	Bridge      string
	Arguments   string
	ResultNames string
	Singleton   bool
	HasOrder    bool
	Order       int
}

type aopBridgeView struct {
	Name           string
	Receiver       string
	ReceiverMethod string
	Method         string
	Parameters     string
	Results        string
	Arguments      string
}

type aopVariantView struct {
	Bean    string
	Type    string
	Methods []aopMethodView
}
