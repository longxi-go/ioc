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
	"go/types"

	aopcontracts "github.com/longxi-go/gosr/pkg/aop"
)

const aopSignatureTypeFormat = "iocAOPType(gosraop.TypeDefinition{Kind: gosraop.%s, Name: %q, PackagePath: %q, Display: %q})"

// These are Go identifier spellings, not duplicated runtime enum wire values.
// Generated descriptors reference Gosr's public typed constants.
type aopTypeSymbol string

const (
	aopBooleanSymbol       aopTypeSymbol = "BooleanKind"
	aopUnsignedSymbol      aopTypeSymbol = "UnsignedKind"
	aopIntegerSymbol       aopTypeSymbol = "IntegerKind"
	aopFloatSymbol         aopTypeSymbol = "FloatKind"
	aopComplexSymbol       aopTypeSymbol = "ComplexKind"
	aopStringSymbol        aopTypeSymbol = "StringKind"
	aopUnsafePointerSymbol aopTypeSymbol = "UnsafePointerKind"
	aopPointerSymbol       aopTypeSymbol = "PointerKind"
	aopArraySymbol         aopTypeSymbol = "ArrayKind"
	aopSliceSymbol         aopTypeSymbol = "SliceKind"
	aopMapSymbol           aopTypeSymbol = "MapKind"
	aopChannelSymbol       aopTypeSymbol = "ChannelKind"
	aopFunctionSymbol      aopTypeSymbol = "FunctionKind"
	aopStructSymbol        aopTypeSymbol = "StructKind"
	aopInterfaceSymbol     aopTypeSymbol = "InterfaceKind"
)

func aopDescriptor(typ types.Type) string {
	name, path := "", ""
	if named, ok := types.Unalias(typ).(*types.Named); ok {
		name = named.Obj().Name()
		if named.Obj().Pkg() != nil {
			path = named.Obj().Pkg().Path()
		}
	}
	kind := aopTypeKind(typ)
	return fmt.Sprintf(aopSignatureTypeFormat, kind, name, path, canonical(typ))
}

func aopTypeKind(typ types.Type) aopTypeSymbol {
	switch underlying := typ.Underlying().(type) {
	case *types.Basic:
		switch {
		case underlying.Info()&types.IsBoolean != 0:
			return aopBooleanSymbol
		case underlying.Info()&types.IsUnsigned != 0:
			return aopUnsignedSymbol
		case underlying.Info()&types.IsInteger != 0:
			return aopIntegerSymbol
		case underlying.Info()&types.IsFloat != 0:
			return aopFloatSymbol
		case underlying.Info()&types.IsComplex != 0:
			return aopComplexSymbol
		case underlying.Info()&types.IsString != 0:
			return aopStringSymbol
		default:
			return aopUnsafePointerSymbol
		}
	case *types.Pointer:
		return aopPointerSymbol
	case *types.Array:
		return aopArraySymbol
	case *types.Slice:
		return aopSliceSymbol
	case *types.Map:
		return aopMapSymbol
	case *types.Chan:
		return aopChannelSymbol
	case *types.Signature:
		return aopFunctionSymbol
	case *types.Struct:
		return aopStructSymbol
	case *types.Interface:
		return aopInterfaceSymbol
	default:
		panic(aopcontracts.InvalidSignature)
	}
}
