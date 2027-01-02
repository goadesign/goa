package codegen

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/expr"
)

// collectValidation binds every copied value before choosing where each
// validator is named. Equal validators can share a name even when their copies
// still need distinct bindings for the calls in their bodies.
func (c *protobufPackageCatalog) collectValidation(attribute *expr.AttributeExpr, side validateKind, source protobufValidationSource, targetName, contextName string) {
	if c.validationsFrozen {
		panic("cannot collect a protobuf validator after validators freeze")
	}
	type expansion struct {
		typ    expr.UserType
		record *protobufValidationRecord
	}
	firstNew := len(c.validators)
	expanded := make(map[expansion]struct{})
	needsValidation := make(map[expr.UserType]bool)
	walkProtobufValidators(attribute, source, targetName, contextName, false,
		func(attribute *expr.AttributeExpr, typ expr.UserType, source protobufValidationSource, targetName, contextName string) bool {
			if expr.IsPrimitive(typ) || isUncheckedExternalMessage(attribute) {
				return false
			}
			needed, known := needsValidation[typ]
			if !known {
				policy := codegen.GoLayoutPolicy{Pointer: true}
				needed = codegen.NeedsValidationExcept(typ.Attribute(), policy, isUncheckedExternalMessage)
				needsValidation[typ] = needed
			}
			if !needed {
				return false
			}
			record := c.collectValidationUse(attribute, side, source, targetName, contextName)
			key := expansion{typ: typ, record: record}
			if _, ok := expanded[key]; ok {
				return false
			}
			expanded[key] = struct{}{}
			return true
		},
	)

	// The message and rule comparisons give equal records the same child
	// paths and validators. In path order, the first visit from this root
	// gives each record its least source. Later routes lead to the same
	// children, and a cycle back to a visited record only lengthens its path.
	named := make(map[*protobufValidationRecord]struct{})
	walkProtobufValidators(attribute, source, targetName, contextName, true,
		func(attribute *expr.AttributeExpr, _ expr.UserType, source protobufValidationSource, _, _ string) bool {
			record := c.validationRecord(attribute, side)
			if record == nil {
				return false
			}
			if _, ok := named[record]; ok {
				return false
			}
			named[record] = struct{}{}
			if !record.sourceSelected || compareProtobufValidationSources(source, record.source) < 0 {
				record.source = source
				record.sourceSelected = true
			}
			return true
		},
	)
	for _, record := range c.validators[firstNew:] {
		if !record.sourceSelected {
			panic(fmt.Sprintf("no naming path to protobuf validator for %q", record.message.plannedName))
		}
	}
}

// collectValidationUse binds an occurrence to the function for its message,
// error path and rules. The source here distinguishes roots and views during
// collection. The separate naming walk selects the path used in a name.
func (c *protobufPackageCatalog) collectValidationUse(
	attribute *expr.AttributeExpr,
	side validateKind,
	source protobufValidationSource,
	targetName, contextName string,
) *protobufValidationRecord {
	message := c.messageRecord(attribute)
	if message == nil {
		panic(fmt.Sprintf("no protobuf declaration collected for validation type %q", attribute.Type.Name()))
	}
	for _, record := range c.validators {
		if record.message == message && record.side == side && sameProtobufValidationSource(record.source, source) &&
			record.targetName == targetName && record.contextName == contextName &&
			sameProtobufValidationAttribute(record.attribute, attribute, make(map[protobufAttributePair]struct{})) {
			c.bindValidationUse(attribute, side, record)
			return record
		}
	}
	record := &protobufValidationRecord{
		message:     message,
		attribute:   attribute,
		source:      source,
		side:        side,
		targetName:  targetName,
		contextName: contextName,
	}
	c.validators = append(c.validators, record)
	c.bindValidationUse(attribute, side, record)
	return record
}

// walkProtobufValidators follows every field and collection part in either
// authored order or naming order. visit decides which named bodies to expand.
func walkProtobufValidators(
	attribute *expr.AttributeExpr,
	source protobufValidationSource,
	targetName, contextName string,
	ordered bool,
	visit func(*expr.AttributeExpr, expr.UserType, protobufValidationSource, string, string) bool,
) {
	switch actual := attribute.Type.(type) {
	case expr.UserType:
		if visit(attribute, actual, source, targetName, contextName) {
			walkProtobufValidators(actual.Attribute(), source, targetName, contextName, ordered, visit)
		}
	case *expr.Object:
		fields := validationFields(*actual, ordered)
		for _, field := range fields {
			walkProtobufValidators(field.Attribute, source.field(field.Name), codegen.Goify(field.Name, false), field.Name, ordered, visit)
		}
	case *expr.Array:
		walkProtobufValidators(actual.ElemType, source.arrayElement(), "elem", "elem", ordered, visit)
	case *expr.Map:
		walkProtobufValidators(actual.KeyType, source.mapKey(), "key", "key", ordered, visit)
		walkProtobufValidators(actual.ElemType, source.mapValue(), "val", "val", ordered, visit)
	case *expr.Union:
		branches := validationFields(actual.Values, ordered)
		for _, branch := range branches {
			walkProtobufValidators(branch.Attribute, source.unionBranch(branch.Name), codegen.Goify(branch.Name, false), branch.Name, ordered, visit)
		}
	}
}

// validationFields keeps authored order during binding and follows the names
// of the corresponding path steps during naming.
func validationFields(fields []*expr.NamedAttributeExpr, ordered bool) []*expr.NamedAttributeExpr {
	if !ordered || len(fields) < 2 {
		return fields
	}
	sorted := slices.Clone(fields)
	slices.SortFunc(sorted, func(left, right *expr.NamedAttributeExpr) int {
		return cmp.Compare(left.Name, right.Name)
	})
	return sorted
}

// sameProtobufValidationAttribute compares the source types and validation
// rules without comparing the protobuf message name.
func sameProtobufValidationAttribute(left, right *expr.AttributeExpr, seen map[protobufAttributePair]struct{}) bool {
	if left == right {
		return true
	}
	if left == nil || right == nil || !reflect.DeepEqual(left.Validation, right.Validation) ||
		!reflect.DeepEqual(left.DefaultValue, right.DefaultValue) ||
		!reflect.DeepEqual(left.Meta["struct:field:type"], right.Meta["struct:field:type"]) {
		return false
	}
	pair := protobufAttributePair{left: left, right: right}
	if _, ok := seen[pair]; ok {
		return true
	}
	seen[pair] = struct{}{}
	if left.Type.Kind() != right.Type.Kind() {
		return false
	}
	switch left := left.Type.(type) {
	case expr.Primitive:
		return left == right.Type.(expr.Primitive)
	case expr.UserType:
		right := right.Type.(expr.UserType)
		return sameProtobufValidationAttribute(left.Attribute(), right.Attribute(), seen)
	case *expr.Object:
		right := right.Type.(*expr.Object)
		if len(*left) != len(*right) {
			return false
		}
		for index, named := range *left {
			other := (*right)[index]
			if named.Name != other.Name || !sameProtobufValidationAttribute(named.Attribute, other.Attribute, seen) {
				return false
			}
		}
		return true
	case *expr.Array:
		right := right.Type.(*expr.Array)
		return left.NonNullableElems == right.NonNullableElems && sameProtobufValidationAttribute(left.ElemType, right.ElemType, seen)
	case *expr.Map:
		right := right.Type.(*expr.Map)
		return sameProtobufValidationAttribute(left.KeyType, right.KeyType, seen) && sameProtobufValidationAttribute(left.ElemType, right.ElemType, seen)
	case *expr.Union:
		right := right.Type.(*expr.Union)
		if len(left.Values) != len(right.Values) {
			return false
		}
		for index, named := range left.Values {
			other := right.Values[index]
			if named.Name != other.Name || !sameProtobufValidationAttribute(named.Attribute, other.Attribute, seen) {
				return false
			}
		}
		return true
	default:
		panic(fmt.Sprintf("unknown protobuf validation type %T", left))
	}
}
