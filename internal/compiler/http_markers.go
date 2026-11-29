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

	"github.com/longxi-go/ioc/internal/httpcompiler"
)

const (
	controllerExclusiveMessage        = "controller is exclusive with component and bean"
	httpBaseRequiresControllerMessage = "HTTP base requires a Controller"
	httpOneRouteMessage               = "declaration requires exactly one HTTP route"
	httpBaseMethodMessage             = "controller base route cannot declare an HTTP method"
	httpEndpointSupplementsMessage    = "HTTP endpoints cannot carry IoC registration or supplement markers"
	httpControllerScopeMessage        = "HTTP Controller scope must be singleton or request"
	httpReceiverMessage               = "HTTP receiver must be a managed Controller"
	httpLibraryMessage                = "HTTP routes are unsupported in library generation"
	httpBackendMessage                = "HTTP endpoints require an explicit HTTP backend"
)

func hasHTTP(a annotation) bool {
	return len(a.routes) > 0
}

func httpMarker(a annotation) (httpcompiler.MarkerValue, error) {
	if len(a.routes) != 1 {
		return httpcompiler.MarkerValue{}, errors.New(httpOneRouteMessage)
	}
	result := a.routes[0]
	if err := validateStaticMarkerValue(result.Path); err != nil {
		return result, err
	}
	if _, err := httpcompiler.Path("", result.Path); err != nil {
		return result, err
	}
	return result, nil
}
