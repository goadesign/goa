// This file builds a repeatable key from every detail that changes a generated
// union's Go or JSON definition.
package codegen

import (
	"strconv"
	"strings"

	"goa.design/goa/v3/expr"
)

type (
	// UnionDeclarationID identifies one authored OneOf declaration and the Go
	// definition emitted for the current copy. Copies of the same authored
	// attribute share an identity, while separate OneOf declarations do not.
	UnionDeclarationID struct {
		authored   *expr.AttributeExpr
		definition UnionTypeID
	}

	// UnionTypeID identifies the Go and JSON definition emitted for a union.
	// It is distinct from expr.Union.Hash, which describes design compatibility.
	UnionTypeID string
)

// NewUnionDeclarationID returns the identity of the OneOf stored in attribute.
// Transport copies keep the authored attribute, so they find the same
// declaration when their emitted definitions also match.
func NewUnionDeclarationID(attribute *expr.AttributeExpr) UnionDeclarationID {
	union, ok := attribute.Type.(*expr.Union)
	if !ok {
		panic("union declaration identity requires a OneOf attribute")
	}
	return UnionDeclarationID{
		authored:   attribute.AuthoredAttribute(),
		definition: NewUnionTypeID(union),
	}
}

// NewUnionTypeID returns a repeatable key for union's generated Go and JSON
// definitions. The key includes the effective JSON envelope keys and every
// detail that changes a generated Go branch type: package location, field type
// metadata, and whether the value may be nil.
//
// The key reads like a Go source listing. It defines each named type once, where
// the type is first used, and later uses refer back to that definition. The key
// therefore stays short when many types refer to each other. Copies that repeat
// a recursive type to different depths have the same key.
func NewUnionTypeID(union *expr.Union) UnionTypeID {
	var key strings.Builder
	writeUnionTypeID(&key, union, make(map[expr.UserType]int))
	return UnionTypeID(key.String())
}

// writeUnionTypeID appends one union definition using length-prefixed values
// and counts for variable-length lists. userTypes numbers the named types
// that key already defines.
func writeUnionTypeID(key *strings.Builder, union *expr.Union, userTypes map[expr.UserType]int) {
	writeUnionIDPart(key, "union")
	writeUnionIDPart(key, union.TypeName)
	writeUnionIDPart(key, union.GetTypeKey())
	writeUnionIDPart(key, union.GetValueKey())
	writeUnionIDPart(key, strconv.FormatBool(union.Flatten))
	writeUnionIDPart(key, strconv.FormatBool(union.Untagged))
	writeUnionIDPart(key, strconv.Itoa(len(union.Values)))
	for _, value := range union.Values {
		writeUnionIDPart(key, value.Name)
		writeUnionAttributeID(key, value.Attribute, userTypes)
	}
}

// writeUnionAttributeID appends every attribute detail that changes generated
// Go code.
func writeUnionAttributeID(key *strings.Builder, att *expr.AttributeExpr, userTypes map[expr.UserType]int) {
	writeUnionIDPart(key, strconv.FormatBool(IsNilable(att.Type)))
	if metaType, ok := att.Meta["struct:field:type"]; ok {
		writeUnionIDPart(key, "meta-type")
		writeUnionIDPart(key, strconv.Itoa(len(metaType)))
		for _, value := range metaType {
			writeUnionIDPart(key, value)
		}
	}
	switch actual := att.Type.(type) {
	case expr.Primitive:
		writeUnionIDPart(key, "primitive")
		writeUnionIDPart(key, GoNativeTypeName(actual))
	case expr.UserType:
		writeUnionIDPart(key, "user")
		writeUnionIDPart(key, Goify(actual.Name(), true))
		if loc := UserTypeLocation(actual); loc != nil {
			writeUnionIDPart(key, loc.RelImportPath)
		} else {
			writeUnionIDPart(key, "")
		}
		origin := actual.Origin()
		if index, ok := userTypes[origin]; ok {
			writeUnionIDPart(key, "user-ref")
			writeUnionIDPart(key, strconv.Itoa(index))
			return
		}
		userTypes[origin] = len(userTypes)
		// A copy made to convert one view omits fields that the generated Go
		// type has. The original type always has them all.
		writeUnionAttributeID(key, origin.Attribute(), userTypes)
	case *expr.Array:
		writeUnionIDPart(key, "array")
		writeUnionAttributeID(key, actual.ElemType, userTypes)
	case *expr.Map:
		writeUnionIDPart(key, "map")
		writeUnionAttributeID(key, actual.KeyType, userTypes)
		writeUnionAttributeID(key, actual.ElemType, userTypes)
	case *expr.Object:
		writeUnionObjectID(key, att, actual, userTypes)
	case *expr.Union:
		writeUnionTypeID(key, actual, userTypes)
	case expr.CompositeExpr:
		writeUnionAttributeID(key, actual.Attribute(), userTypes)
	default:
		panic("unknown union branch data type")
	}
}

// writeUnionObjectID appends the inline Go struct emitted for an object.
func writeUnionObjectID(key *strings.Builder, parent *expr.AttributeExpr, object *expr.Object, userTypes map[expr.UserType]int) {
	writeUnionIDPart(key, "object")
	writeUnionIDPart(key, strconv.Itoa(len(*object)))
	for _, field := range *object {
		writeUnionIDPart(key, GoifyAtt(field.Attribute, field.Name, true))
		writeUnionIDPart(key, AttributeTagsWithName(parent, field.Name, field.Attribute))
		writeUnionIDPart(key, strconv.FormatBool(goFieldIsPointer(parent, field.Name, false, true)))
		writeUnionAttributeID(key, field.Attribute, userTypes)
	}
}

// writeUnionIDPart appends one unambiguous string component to key.
func writeUnionIDPart(key *strings.Builder, value string) {
	key.WriteString(strconv.Itoa(len(value)))
	key.WriteByte(':')
	key.WriteString(value)
}
