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

package main

import (
	managed "github.com/longxi-go/ioc/pkg/context"
	"github.com/longxi-go/nemo/pkg/codec"
	nemoenv "github.com/longxi-go/nemo/pkg/environment"
	"github.com/longxi-go/nemo/pkg/source"
)

const explicitConfigurationSource = "coffee-explicit-yaml"

// configurationOption adds a required structured source before Environment
// preparation. It binds account lists through Nemo rather than decoding a second
// independent configuration model. CLI properties retain their higher precedence.
func configurationOption(path string) (managed.Option, error) {
	decoder, err := codec.ForFormat(codec.FormatYAML)
	if err != nil {
		return nil, err
	}
	provider, err := source.NewFile(explicitConfigurationSource, path, decoder, false)
	if err != nil {
		return nil, err
	}
	return managed.WithEnvironmentOptions(nemoenv.WithProviders(provider)), nil
}
