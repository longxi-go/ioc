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
	"strconv"
	"strings"

	core "github.com/longxi-go/gosr/pkg/annotation"
	httpannotation "github.com/longxi-go/gosr/pkg/annotation/http"
	portable "github.com/longxi-go/gosr/pkg/annotation/ioc"
	"github.com/longxi-go/ioc/internal/httpcompiler"
)

const (
	integerLiteralSeparator = "_"
	annotationTrueLiteral   = "true"
)

func decodeAnnotations(usages []core.Usage) (annotation, error) {
	result := annotation{
		present: map[string]bool{},
		usages:  usages,
	}
	for _, usage := range usages {
		if usage.Definition.PackagePath != portableAnnotations && usage.Definition.PackagePath != httpAnnotations {
			continue
		}
		name := usage.Definition.Name
		result.present[name] = true
		switch name {
		case markerBean, markerComponent, httpcompiler.Controller:
			result.name = attributeText(usage, portable.NameAttribute)
			if attributePresent(usage, portable.NameAttribute) {
				result.present[markerName] = true
			}
			result.aliases = append(result.aliases, attributeStrings(usage, portable.AliasesAttribute)...)
		case markerInject:
			result.name = attributeText(usage, portable.NameAttribute)
			if attributePresent(usage, portable.NameAttribute) {
				result.present[markerName] = true
			}
			result.qualifiers = append(result.qualifiers, attributeStrings(usage, portable.QualifiersAttribute)...)
		case markerParam:
			result.parameters = append(result.parameters, parameterMarker{
				Parameter:  attributeText(usage, portable.ParameterAttribute),
				Name:       attributeText(usage, portable.NameAttribute),
				Qualifiers: attributeStrings(usage, portable.QualifiersAttribute),
			})
		case markerScope:
			result.scope = attributeText(usage, core.ValueAttribute)
		case markerQualifier:
			result.qualifiers = append(result.qualifiers, attributeText(usage, core.ValueAttribute))
		case markerExpose:
			result.exposed = append(result.exposed, attributeText(usage, core.ValueAttribute))
		case markerDependsOn:
			result.prerequisites = append(result.prerequisites, attributeText(usage, core.ValueAttribute))
		case markerProfile:
			result.profiles = attributeStrings(usage, core.ValueAttribute)
		case markerOrder:
			literal := strings.ReplaceAll(attributeText(usage, core.ValueAttribute), integerLiteralSeparator, "")
			order, err := strconv.ParseInt(literal, 0, strconv.IntSize)
			if err != nil {
				return annotation{}, err
			}
			value := int(order)
			result.order = &value
		case markerOnProperty:
			property := propertyMarker{
				Prefix:         attributeText(usage, portable.PrefixAttribute),
				Name:           attributeStrings(usage, portable.NameAttribute),
				MatchIfMissing: attributeText(usage, portable.MatchIfMissingAttribute) == annotationTrueLiteral,
			}
			if attributePresent(usage, portable.HavingValueAttribute) {
				value := attributeText(usage, portable.HavingValueAttribute)
				property.HavingValue = &value
			}
			result.properties = append(result.properties, property)
		case markerOnBean, markerOnMissingBean:
			condition := conditionalMarker{}
			if attributePresent(usage, portable.TypeAttribute) {
				value := attributeText(usage, portable.TypeAttribute)
				condition.Type = &value
			}
			if attributePresent(usage, portable.NameAttribute) {
				value := attributeText(usage, portable.NameAttribute)
				condition.Name = &value
			}
			if name == markerOnBean {
				result.onBean = append(result.onBean, condition)
			} else {
				result.onMissingBean = append(result.onMissingBean, condition)
			}
		case httpcompiler.Marker:
			result.routes = append(result.routes, httpcompiler.MarkerValue{
				Method: attributeText(usage, httpannotation.MethodAttribute),
				Path:   attributeText(usage, httpannotation.PathAttribute),
			})
		default:
			if method, ok := httpcompiler.Shortcuts()[name]; ok {
				result.routes = append(result.routes, httpcompiler.MarkerValue{
					Method: method,
					Path:   attributeText(usage, core.ValueAttribute),
				})
			}
		}
	}
	if err := normalizeMarkers(result); err != nil {
		return annotation{}, err
	}
	return result, nil
}

func attributePresent(usage core.Usage, name string) bool {
	for _, attribute := range usage.Attributes {
		if attribute.Name == name {
			return attribute.Present
		}
	}
	return false
}

func attributeText(usage core.Usage, name string) string {
	for _, attribute := range usage.Attributes {
		if attribute.Name != name {
			continue
		}
		if reference, ok := attribute.Value.Reference(); ok {
			return reference.Expression
		}
		value, _ := attribute.Value.Scalar()
		return value
	}
	return ""
}

func attributeStrings(usage core.Usage, name string) []string {
	for _, attribute := range usage.Attributes {
		if attribute.Name != name {
			continue
		}
		var values []string
		for _, item := range attribute.Value.Items() {
			value, _ := item.Scalar()
			values = append(values, value)
		}
		return values
	}
	return nil
}
