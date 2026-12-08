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

// decodeAnnotations adapts already validated source usages into the IoC model.
// The shared source compiler owns spelling aliases, targets, attribute types and
// defaults. This boundary owns only IoC/HTTP interpretation; it neither resolves
// Bean dependencies nor evaluates runtime Environment conditions.
func decodeAnnotations(usages []core.Usage) (annotation, error) {
	// 1. Retain every usage for later metadata consumers, including custom and AOP
	// annotations that do not contribute IoC selectors. The presence map below
	// describes domain markers only; it is not a complete annotation inventory.
	result := annotation{
		present: map[string]bool{},
		usages:  usages,
	}
	// 2. Dispatch by canonical definition identity, never the written namespace
	// or import alias. A custom schema named Component must not allocate a Bean.
	for _, usage := range usages {
		if usage.Definition.PackagePath != portableAnnotations && usage.Definition.PackagePath != httpAnnotations {
			continue
		}
		name := usage.Definition.Name
		// Presence must be recorded even for marker-only definitions such as
		// Primary, Lazy and Listener. Those have no payload to decode in this
		// switch, but later graph and lifecycle phases still consume their flags.
		result.present[name] = true
		switch name {
		case markerBean, markerComponent, httpcompiler.Controller:
			// These declarations create definitions and share naming/alias rules.
			// An omitted name allows later name derivation; an explicit empty name
			// must remain distinguishable so static validation can reject it.
			result.name = attributeText(usage, portable.NameAttribute)
			if attributePresent(usage, portable.NameAttribute) {
				result.present[markerName] = true
			}
			result.aliases = append(result.aliases, attributeStrings(usage, portable.AliasesAttribute)...)
		case markerInject:
			// Injection describes a lookup, not a new definition. Qualifiers narrow
			// that lookup; registration aliases do not belong to this operation.
			result.name = attributeText(usage, portable.NameAttribute)
			if attributePresent(usage, portable.NameAttribute) {
				result.present[markerName] = true
			}
			result.qualifiers = append(result.qualifiers, attributeStrings(usage, portable.QualifiersAttribute)...)
		case markerParam:
			// Keep each parameter selector intact. Flattening names and qualifiers
			// would lose which constructor argument they constrain.
			result.parameters = append(result.parameters, parameterMarker{
				Parameter:  attributeText(usage, portable.ParameterAttribute),
				Name:       attributeText(usage, portable.NameAttribute),
				Qualifiers: attributeStrings(usage, portable.QualifiersAttribute),
			})
		case markerScope:
			// Retain the supplied scope identifier. Ownership and lifetime checks
			// belong to definition analysis and container assembly, not decoding.
			result.scope = attributeText(usage, core.ValueAttribute)
		case markerQualifier:
			// Repeated qualifiers contribute to the same definition or lookup.
			result.qualifiers = append(result.qualifiers, attributeText(usage, core.ValueAttribute))
		case markerExpose:
			// Retain the source-scoped type expression. Later type analysis resolves
			// its actual Go identity before checking assignability and proxy exposure.
			result.exposed = append(result.exposed, attributeText(usage, core.ValueAttribute))
		case markerDependsOn:
			// These are explicit initialization prerequisites, not injection edges;
			// the prerequisite graph validates them after definitions are collected.
			result.prerequisites = append(result.prerequisites, attributeText(usage, core.ValueAttribute))
		case markerProfile:
			// Validate predicate syntax later, but defer matching active profiles
			// until the application's Environment has been prepared.
			result.profiles = attributeStrings(usage, core.ValueAttribute)
		case markerOrder:
			// The source compiler preserves Go integer spelling. Accept its bases
			// and separators, but require the value to fit this platform's int.
			// A pointer preserves an explicitly declared zero versus no Order.
			literal := strings.ReplaceAll(attributeText(usage, core.ValueAttribute), integerLiteralSeparator, "")
			order, err := strconv.ParseInt(literal, 0, strconv.IntSize)
			if err != nil {
				return annotation{}, err
			}
			value := int(order)
			result.order = &value
		case markerOnProperty:
			// One occurrence is one property predicate; repeated occurrences remain
			// separate predicates. Prefix/name/expected values are not expanded here
			// because their placeholders depend on the startup Environment.
			property := propertyMarker{
				Prefix:         attributeText(usage, portable.PrefixAttribute),
				Name:           attributeStrings(usage, portable.NameAttribute),
				MatchIfMissing: attributeText(usage, portable.MatchIfMissingAttribute) == annotationTrueLiteral,
			}
			if attributePresent(usage, portable.HavingValueAttribute) {
				// Empty is a valid explicit expectation. A nil pointer instead asks
				// for the condition's default matching rule, not equality with "".
				value := attributeText(usage, portable.HavingValueAttribute)
				property.HavingValue = &value
			}
			result.properties = append(result.properties, property)
		case markerOnBean, markerOnMissingBean:
			// Both conditions use the same attribute shape. Preserve type and name
			// independently: condition compilation emits a separate existence
			// predicate for each supplied attribute, which may match different Beans.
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
				// Keep positive and negative predicates separate; eligibility analysis
				// must retain their polarity instead of guessing a default candidate.
				result.onBean = append(result.onBean, condition)
			} else {
				result.onMissingBean = append(result.onMissingBean, condition)
			}
		case httpcompiler.Marker:
			// RequestMapping already has explicit method/path attributes; route
			// compilation later combines Controller prefixes and native validation.
			result.routes = append(result.routes, httpcompiler.MarkerValue{
				Method: attributeText(usage, httpannotation.MethodAttribute),
				Path:   attributeText(usage, httpannotation.PathAttribute),
			})
		default:
			// HTTP shorthand definitions normalize to the same route model using
			// the explicit shortcut catalog. Marker-only IoC definitions need no
			// payload, so falling through without a shortcut is intentional.
			if method, ok := httpcompiler.Shortcuts()[name]; ok {
				result.routes = append(result.routes, httpcompiler.MarkerValue{
					Method: method,
					Path:   attributeText(usage, core.ValueAttribute),
				})
			}
		}
	}
	// 3. Reject static selector mistakes only after assembling the domain model.
	// This does not evaluate runtime conditions or mutate the retained usages.
	if err := normalizeMarkers(result); err != nil {
		return annotation{}, err
	}
	return result, nil
}

// attributePresent reports explicit supply, independently of the effective value.
// Defaults can provide false, zero or an empty value without making it supplied.
func attributePresent(usage core.Usage, name string) bool {
	for _, attribute := range usage.Attributes {
		if attribute.Name == name {
			return attribute.Present
		}
	}
	return false
}

// attributeText preserves checked type-reference spelling for later Go resolution.
// Scalar values have already passed the shared compiler's schema checks; this
// adapter must not infer a type reference from arbitrary string content.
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

// attributeStrings reads a schema-validated collection in declaration order.
// A nil slice alone does not indicate omission; callers needing that distinction
// must inspect attributePresent or the original Usage.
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
