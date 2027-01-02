package codegen

import (
	"fmt"

	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

// validateProtobufMapKeys checks a finalized message before shaping can turn
// its collections into wrapper messages. The path names the DSL fields.
func validateProtobufMapKeys(message *expr.AttributeExpr, path string) error {
	seen := make(map[expr.UserType]struct{})
	var walk func(*expr.AttributeExpr, string, bool) error
	walk = func(attribute *expr.AttributeExpr, path string, field bool) error {
		switch actual := attribute.Type.(type) {
		case expr.UserType:
			if _, ok := seen[actual]; ok {
				return nil
			}
			seen[actual] = struct{}{}
			// The catalog still emits the declaration for a named type
			// even if a field refers to an external message in its place.
			return walk(actual.Attribute(), path, false)
		case *expr.Object:
			for _, member := range *actual {
				if err := walk(member.Attribute, path+"."+member.Name, true); err != nil {
					return err
				}
			}
		case *expr.Array:
			return walk(actual.ElemType, path+"[]", false)
		case *expr.Map:
			// A field override replaces the map itself. A root or nested
			// collection still emits a map inside its generated wrapper.
			if !field || len(attribute.Meta["struct:field:proto"]) == 0 {
				if err := validateProtobufMapKey(actual.KeyType, path); err != nil {
					return err
				}
			}
			return walk(actual.ElemType, path+"{value}", false)
		case *expr.Union:
			for _, branch := range actual.Values {
				if err := walk(branch.Attribute, path+"."+branch.Name, true); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(message, path, false)
}

// validateProtobufMapKey checks the underlying Goa key type and the scalar
// spelling selected by protoType, including an override on the key.
func validateProtobufMapKey(key *expr.AttributeExpr, path string) error {
	const supported = "gRPC map keys must be boolean, integer, or string"
	base := transformrules.UnaliasPrimitive(key)
	switch base.Type.Kind() {
	case expr.BooleanKind, expr.IntKind, expr.Int32Kind, expr.Int64Kind,
		expr.UIntKind, expr.UInt32Kind, expr.UInt64Kind, expr.StringKind:
	default:
		return fmt.Errorf("%s has map key type %q, %s", path, key.Type.Name(), supported)
	}
	// The attribute is a scalar or an alias to a scalar, so protoType does
	// not need a package catalog to compute the schema name.
	wire := protoType(key, nil)
	switch wire {
	case "bool", "string", "int32", "int64", "uint32", "uint64", "sint32", "sint64",
		"fixed32", "fixed64", "sfixed32", "sfixed64":
		return nil
	default:
		return fmt.Errorf("%s has map key type %q mapped to protobuf type %q, %s", path, key.Type.Name(), wire, supported)
	}
}
