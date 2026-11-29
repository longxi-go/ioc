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
	core "github.com/longxi-go/gosr/pkg/annotation"
	portable "github.com/longxi-go/gosr/pkg/annotation/ioc"
)

// Canonical definition names identify domain operations after source validation.
// Source spelling, aliases and schema validation belong to the shared compiler.
const (
	legacyAnnotationPrefix    = "+ioc:"
	legacyPropertiesPrefix    = "+nemo:"
	annotationDomainSeparator = ":"
	annotationPrefix          = core.UsagePrefix + portable.Namespace + annotationDomainSeparator
	markerProfile             = portable.ProfileName
	markerParam               = portable.ParamName
	markerBean                = portable.BeanName
	markerComponent           = portable.ComponentName
	markerName                = portable.NameAttribute
	markerScope               = portable.ScopeName
	markerQualifier           = portable.QualifierName
	markerExpose              = portable.ExposeName
	markerAlias               = portable.AliasesAttribute
	markerPrimary             = portable.PrimaryName
	markerLazy                = portable.LazyName
	markerOnProperty          = portable.ConditionalOnPropertyName
	markerOnMissingBean       = portable.ConditionalOnMissingBeanName
	markerOnBean              = portable.ConditionalOnBeanName
	markerOrder               = portable.OrderName
	markerDependsOn           = portable.DependsOnName
	markerListener            = portable.ListenerName
	markerListen              = portable.ListenName
	markerInject              = portable.InjectName
)
