// Package transformrules owns the structural rules that Goa applies while
// planning conversions for its built-in transports.
package transformrules

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"goa.design/goa/v3/expr"
)

type (
	// Rules selects the structural decisions for one built-in conversion.
	// Callers cannot replace the individual rules with callbacks.
	Rules struct {
		direction protobufDirection
	}

	// Wrapper describes a field of a generated message wrapper. Target is set
	// when the conversion must allocate a wrapper before assigning the field.
	Wrapper struct {
		// FieldName is the Go selector to read or assign inside the wrapper.
		FieldName string
		// Target is the complete protobuf type used to allocate a wrapper.
		Target *expr.AttributeExpr
	}

	// protobufDirection selects the source or target as the protobuf message.
	protobufDirection uint8

	// attributePair prevents repeated comparisons of recursive helper types.
	attributePair struct {
		first *expr.AttributeExpr
		next  *expr.AttributeExpr
	}
)

const (
	// ProtobufWrapperField names the single synthesized field of a wrapper.
	ProtobufWrapperField = "field"

	// ProtobufWrapperMeta marks the body of a synthesized wrapper message.
	ProtobufWrapperMeta = "grpc:wrapped"
)

const (
	// toProtobuf means the generated conversion writes a protobuf message.
	toProtobuf protobufDirection = iota + 1
	// fromProtobuf means the generated conversion reads a protobuf message.
	fromProtobuf
)

// Protobuf returns the structural rules for reading or writing a protobuf message.
func Protobuf(protobufTarget bool) Rules {
	if protobufTarget {
		return Rules{direction: toProtobuf}
	}
	return Rules{direction: fromProtobuf}
}

// Valid reports whether these rules select a built-in conversion.
func (r Rules) Valid() bool {
	return r.direction == toProtobuf || r.direction == fromProtobuf
}

// UnwrapPair selects the field inside a protobuf wrapper when present. The
// direction determines whether the generated conversion reads or writes it.
func (r Rules) UnwrapPair(source, target *expr.AttributeExpr) (*expr.AttributeExpr, *expr.AttributeExpr, Wrapper) {
	if r.direction == toProtobuf {
		if IsProtobufWrapper(target) {
			return source, UnwrapProtobuf(target), Wrapper{FieldName: "Field", Target: target}
		}
		return source, target, Wrapper{}
	}
	if IsProtobufWrapper(source) {
		return UnwrapProtobuf(source), target, Wrapper{FieldName: "Field"}
	}
	return source, target, Wrapper{}
}

// FieldPair replaces primitive aliases with the attributes used when
// planning a conversion between matched fields.
func (r Rules) FieldPair(source, target *expr.AttributeExpr) (*expr.AttributeExpr, *expr.AttributeExpr) {
	return UnaliasPrimitive(source), UnaliasPrimitive(target)
}

// PlanUnionHelpers records the authored branch pairs that need local
// conversion helpers. Union rendering uses the same branch predicate.
func (r Rules) PlanUnionHelpers(source, target *expr.AttributeExpr, record func(*expr.AttributeExpr, *expr.AttributeExpr)) {
	sourceUnion, targetUnion := expr.AsUnion(source.Type), expr.AsUnion(target.Type)
	for index, sourceBranch := range sourceUnion.Values {
		targetBranch := targetUnion.Values[index]
		if ProtobufUnionUsesHelper(sourceBranch.Attribute, targetBranch.Attribute) {
			record(sourceBranch.Attribute, targetBranch.Attribute)
		}
	}
}

// SameHelperDefinition compares the attributes read by generated protobuf
// conversion helpers. Field numbers only select their serialized positions.
func (r Rules) SameHelperDefinition(firstSource, firstTarget, nextSource, nextTarget *expr.AttributeExpr) bool {
	return sameHelperAttribute(firstSource, nextSource, make(map[attributePair]struct{})) &&
		sameHelperAttribute(firstTarget, nextTarget, make(map[attributePair]struct{}))
}

// IsProtobufWrapper reports whether a named value contains a generated protobuf
// wrapper. The marker distinguishes wrappers from authored one-field objects.
func IsProtobufWrapper(att *expr.AttributeExpr) bool {
	ut, ok := att.Type.(expr.UserType)
	if !ok {
		return false
	}
	wrapper := ut.Attribute()
	if len(wrapper.Meta[ProtobufWrapperMeta]) > 0 {
		return true
	}
	return IsProtobufWrapper(wrapper)
}

// UnwrapProtobuf returns the attribute wrapped by the wrapper message referenced
// by att as synthesized by wrapAttr. att must either carry the
// ProtobufWrapperMeta marker directly (it is the wrapper user type attribute
// itself) or reference a (possibly nested) wrapper user type. UnwrapProtobuf
// panics when att is not a wrapper or when the wrapper field is missing:
// both denote a violation of the wrapping contract established at message
// creation.
func UnwrapProtobuf(att *expr.AttributeExpr) *expr.AttributeExpr {
	wrapper := att
	for len(wrapper.Meta[ProtobufWrapperMeta]) == 0 {
		ut, ok := wrapper.Type.(expr.UserType)
		if !ok {
			panic(fmt.Sprintf("attribute of type %q is not a protobuf wrapper message", att.Type.Name())) // bug
		}
		wrapper = ut.Attribute()
	}
	field := expr.AsObject(wrapper.Type).Attribute(ProtobufWrapperField)
	if field == nil {
		panic(fmt.Sprintf("protobuf wrapper message of type %q has no %q attribute", att.Type.Name(), ProtobufWrapperField)) // bug
	}
	return field
}

// PrimitiveAlias returns the primitive expression if the given expression is an alias to one
func PrimitiveAlias(att *expr.AttributeExpr) *expr.AttributeExpr {
	if ut, ok := att.Type.(*expr.UserTypeExpr); ok {
		if _, ok := ut.Type.(expr.Primitive); ok {
			return ut.AttributeExpr
		}
		return PrimitiveAlias(ut.AttributeExpr)
	}
	return nil
}

// UnaliasPrimitive returns the base attribute of the given attribute when it is an
// alias to a primitive type, the attribute itself otherwise.
func UnaliasPrimitive(at *expr.AttributeExpr) *expr.AttributeExpr {
	if prim := PrimitiveAlias(at); prim != nil {
		return prim
	}
	return at
}

// ProtobufUnionUsesHelper reports whether protobuf union rendering emits a
// TransformHelperName call for the branch. Planning and rendering use this
// same rule so their helper order cannot differ.
func ProtobufUnionUsesHelper(source, target *expr.AttributeExpr) bool {
	if expr.IsAlias(source.Type) || expr.IsAlias(target.Type) {
		return UnaliasPrimitive(source).Type != UnaliasPrimitive(target).Type
	}
	_, named := source.Type.(expr.UserType)
	return named || expr.IsObject(source.Type)
}

// sameHelperAttribute compares the facts that can change gRPC conversion
// code. Field descriptions, documentation, examples, and validation limits do
// not affect that code. Required fields, defaults, generated field types, and
// protobuf wrappers do.
func sameHelperAttribute(first, next *expr.AttributeExpr, seen map[attributePair]struct{}) bool {
	if first == next {
		return true
	}
	if first == nil || next == nil {
		return false
	}
	pair := attributePair{first: first, next: next}
	if _, ok := seen[pair]; ok {
		return true
	}
	seen[pair] = struct{}{}
	if !sameHelperMeta(first.Meta, next.Meta) ||
		!reflect.DeepEqual(first.DefaultValue, next.DefaultValue) {
		return false
	}
	firstObject := expr.AsObject(first.Type)
	nextObject := expr.AsObject(next.Type)
	if (firstObject == nil) != (nextObject == nil) {
		return false
	}
	if firstObject != nil {
		// Mapped fields read validation from the occurrence when present,
		// otherwise from its immediate named type. No field graph is changed.
		firstRequired, nextRequired := first.Validation, next.Validation
		if named, ok := first.Type.(expr.UserType); ok && firstRequired == nil {
			firstRequired = named.Attribute().Validation
		}
		if named, ok := next.Type.(expr.UserType); ok && nextRequired == nil {
			nextRequired = named.Attribute().Validation
		}
		for _, field := range *firstObject {
			name := strings.SplitN(field.Name, ":", 2)[0]
			firstHas := firstRequired != nil && slices.Contains(firstRequired.Required, name)
			nextHas := nextRequired != nil && slices.Contains(nextRequired.Required, name)
			if firstHas != nextHas {
				return false
			}
		}
	}
	return sameHelperDataType(first.Type, next.Type, seen)
}

// sameHelperMeta compares only metadata read while gRPC conversion code
// is planned or written. Other metadata can change generated documentation or
// validation, but it cannot change a conversion function.
func sameHelperMeta(first, next expr.MetaExpr) bool {
	for _, name := range []string{
		"struct:field:proto",
		"struct:field:type",
		ProtobufWrapperMeta,
	} {
		if !slices.Equal(first[name], next[name]) {
			return false
		}
	}
	return true
}

// sameHelperDataType compares the nested fields and collection rules that
// gRPC conversion hooks may inspect while writing one helper body.
func sameHelperDataType(first, next expr.DataType, seen map[attributePair]struct{}) bool {
	if first == nil || next == nil || reflect.TypeOf(first) != reflect.TypeOf(next) {
		return first == next
	}
	switch first := first.(type) {
	case expr.Primitive:
		return first == next.(expr.Primitive)
	case *expr.Array:
		next := next.(*expr.Array)
		return first.NonNullableElems == next.NonNullableElems &&
			sameHelperAttribute(first.ElemType, next.ElemType, seen)
	case *expr.Map:
		next := next.(*expr.Map)
		return sameHelperAttribute(first.KeyType, next.KeyType, seen) &&
			sameHelperAttribute(first.ElemType, next.ElemType, seen)
	case *expr.Object:
		next := next.(*expr.Object)
		if len(*first) != len(*next) {
			return false
		}
		for index, field := range *first {
			other := (*next)[index]
			if field.Name != other.Name || !sameHelperAttribute(field.Attribute, other.Attribute, seen) {
				return false
			}
		}
		return true
	case *expr.Union:
		next := next.(*expr.Union)
		if first.TypeName != next.TypeName || first.TypeKey != next.TypeKey ||
			first.ValueKey != next.ValueKey || len(first.Values) != len(next.Values) {
			return false
		}
		for index, branch := range first.Values {
			other := next.Values[index]
			if branch.Name != other.Name || !sameHelperAttribute(branch.Attribute, other.Attribute, seen) {
				return false
			}
		}
		return true
	case expr.UserType:
		return sameHelperAttribute(first.Attribute(), next.(expr.UserType).Attribute(), seen)
	default:
		panic(fmt.Sprintf("cannot compare gRPC helper type %T", first))
	}
}
