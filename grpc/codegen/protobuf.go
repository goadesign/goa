// This file defines protobuf-specific attribute naming used by gRPC type,
// validation, and transformation generation.
package codegen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

type (
	// protoBufScope supplies the Go names used for protobuf fields and types in
	// one generated service package.
	protoBufScope struct {
		service *ServiceData
		pkg     string
	}
)

const (
	// wrappedField is the name of the single field of the wrapper messages
	// synthesized by wrapAttr for non-object protobuf message types
	// (primitives, arrays and maps).
	wrappedField = transformrules.ProtobufWrapperField
	// wrappedAttrMeta marks a synthesized wrapper message body so conversion
	// rules can identify it through a named protobuf type.
	wrappedAttrMeta = transformrules.ProtobufWrapperMeta

	// protoBufReservedNumberMeta and protoBufReservedNameMeta let an owning Goa
	// type preserve removed protobuf tags and field names across regeneration.
	protoBufReservedNumberMeta = "rpc:reserved:number"
	protoBufReservedNameMeta   = "rpc:reserved:name"
)

// Name returns the protocol buffer type name.
func (p *protoBufScope) Name(att *expr.AttributeExpr, pkg string, _, _ bool) string {
	return protoBufGoFullTypeName(att, pkg, p.service)
}

// Ref returns the protocol buffer type reference.
func (p *protoBufScope) Ref(att *expr.AttributeExpr, pkg string) string {
	return protoBufGoFullTypeRef(att, pkg, p.service)
}

// Package returns the protocol buffer package qualifier for att.
func (p *protoBufScope) Package(*expr.AttributeExpr) string {
	return p.pkg
}

// Enter keeps nested protobuf messages in the same generated package.
func (p *protoBufScope) Enter(*expr.AttributeExpr) codegen.Attributor {
	return p
}

// IsSumType reports that protobuf unions use generated oneof messages rather
// than Goa service values that hold one selected branch.
func (*protoBufScope) IsSumType() bool {
	return false
}

// ValidatorCall returns a call using the first choice for a protobuf validation
// function name. The service may add a suffix when another function uses it.
func (p *protoBufScope) ValidatorCall(att *expr.AttributeExpr, view, target, _ string) string {
	name := "Validate" + p.Name(att, "", false, true) + codegen.Goify(view, true)
	return fmt.Sprintf("%s(%s)", name, target)
}

// Field returns the exact Go field name produced by the supported protobuf
// tools.
func (p *protoBufScope) Field(att *expr.AttributeExpr, name string, firstUpper bool) string {
	planned, ok := p.service.protobuf.plan.fieldName(att)
	if !ok {
		panic(fmt.Sprintf("protobuf field %q was not planned", name))
	}
	return planned
}

// OneofWrapper returns the generated wrapper type for one branch in one
// parent message.
func (p *protoBufScope) OneofWrapper(attribute *expr.AttributeExpr) string {
	name, ok := p.service.protobuf.plan.wrapperName(attribute)
	if !ok {
		panic("protobuf oneof branch was not planned")
	}
	if p.pkg == "" {
		return name
	}
	return p.pkg + "." + name
}

// Scope returns the object that assigns unique Go names in this package.
func (p *protoBufScope) Scope() *codegen.NameScope {
	return p.service.Scope
}

// protoBufTypeContext describes Go fields generated from protobuf messages.
// Singular booleans, numbers, strings, enums, and their aliases use pointers
// so validation can tell an omitted field from an explicit zero value. Bytes
// remain slices. Message fields, including Any, already use pointers.
func protoBufTypeContext(pkg string, service *ServiceData) *codegen.AttributeContext {
	ctx := codegen.NewAttributeContext(true, false, false, pkg, service.Scope)
	ctx.IgnoreRequiredCollections = true
	ctx.Scope = &protoBufScope{service: service, pkg: pkg}
	return ctx
}

// makeProtoBufMessage ensures the resulting attribute is an object user type so
// that it can be directly mapped to a protobuf type (protobuf messages must
// always be objects). If the given attribute type is a primitive, array, or a
// map, it wraps the given attribute with an object with a single "field"
// attribute. For nested arrays/maps, the inner array/map is wrapped into a
// user type.
func makeProtoBufMessage(att *expr.AttributeExpr, tname string, owner expr.ExampleIdentity) *expr.AttributeExpr {
	att = expr.DupAtt(att)
	expr.RemovePkgPath(att)
	ut, isut := att.Type.(expr.UserType)
	switch {
	case att.Type == expr.Empty:
		att.Type = expr.NewGeneratedUserType(tname, &expr.AttributeExpr{Type: &expr.Object{}}, owner)
		return att
	case expr.IsPrimitive(att.Type):
		wrapAttr(att, tname, true, owner)
		return att
	case isut:
		if expr.IsArray(ut) || expr.IsMap(ut) {
			wrapAttr(att, tname, false, owner)
		}
	case expr.IsArray(att.Type) || expr.IsMap(att.Type):
		wrapAttr(att, tname, false, owner)
	case expr.IsObject(att.Type) || expr.IsUnion(att.Type):
		att.Type = expr.NewGeneratedUserType(tname, expr.DupAtt(att), owner)
	}
	if err := codegen.Walk(att, materializeProtobufObjectAlias); err != nil {
		panic(err) // bug
	}
	makeProtoBufMessageR(att, tname, owner, false, make(map[expr.UserType]struct{}))
	return att
}

// materializeProtobufObjectAlias gives each alias its own message fields before
// any of those fields acquire protobuf names. Named child types still refer to
// the declarations they use in the private protobuf graph.
func materializeProtobufObjectAlias(attribute *expr.AttributeExpr) error {
	named, ok := attribute.Type.(expr.UserType)
	if !ok {
		return nil
	}
	body := named.Attribute()
	if _, alias := body.Type.(expr.UserType); !alias {
		return nil
	}
	object := expr.AsObject(body.Type)
	if object == nil {
		return nil
	}
	body.Validation = expr.EffectiveValidation(body)
	body.Type = copyProtobufInlineObject(object)
	return nil
}

// copyProtobufInlineAttribute copies fields and collection elements owned by a
// message while retaining the referenced named declarations.
func copyProtobufInlineAttribute(attribute *expr.AttributeExpr) *expr.AttributeExpr {
	copy := expr.DupAttShallow(attribute)
	switch actual := attribute.Type.(type) {
	case *expr.Object:
		copy.Type = copyProtobufInlineObject(actual)
	case *expr.Array:
		array := *actual
		array.ElemType = copyProtobufInlineAttribute(actual.ElemType)
		copy.Type = &array
	case *expr.Map:
		copy.Type = &expr.Map{
			KeyType:  copyProtobufInlineAttribute(actual.KeyType),
			ElemType: copyProtobufInlineAttribute(actual.ElemType),
		}
	case *expr.Union:
		union := *actual
		union.Values = make([]*expr.NamedAttributeExpr, len(actual.Values))
		for index, branch := range actual.Values {
			union.Values[index] = &expr.NamedAttributeExpr{
				Name:      branch.Name,
				Attribute: copyProtobufInlineAttribute(branch.Attribute),
			}
		}
		copy.Type = &union
	}
	return copy
}

func copyProtobufInlineObject(object *expr.Object) *expr.Object {
	fields := make(expr.Object, len(*object))
	for index, field := range *object {
		fields[index] = &expr.NamedAttributeExpr{
			Name:      field.Name,
			Attribute: copyProtobufInlineAttribute(field.Attribute),
		}
	}
	return &fields
}

// makeProtoBufMessageR gives each inline object a message declaration before
// collecting protobuf names. A named type already owns its object body, so
// namedBody prevents creating a second declaration for that same body.
func makeProtoBufMessageR(att *expr.AttributeExpr, tname string, owner expr.ExampleIdentity, namedBody bool, seen map[expr.UserType]struct{}) {
	if !namedBody {
		if _, inline := att.Type.(*expr.Object); inline {
			body := *att
			att.Type = expr.NewGeneratedUserType(codegen.ProtobufName(tname), &body, owner)
		}
	}
	ut, isut := att.Type.(expr.UserType)

	// Stop when a named type refers to an already visited declaration.
	if isut {
		origin := ut.Origin()
		if _, ok := seen[origin]; ok {
			return
		}
		seen[origin] = struct{}{}
	}

	wrap := func(att *expr.AttributeExpr) {
		switch {
		case expr.IsArray(att.Type):
			wrapAttr(att, "ArrayOf"+
				codegen.ProtobufName(protoBufShapeTypeName(expr.AsArray(att.Type).ElemType)), true, owner)
		case expr.IsMap(att.Type):
			m := expr.AsMap(att.Type)
			wrapAttr(att, "MapOf"+
				codegen.ProtobufName(protoBufShapeTypeName(m.KeyType))+
				codegen.ProtobufName(protoBufShapeTypeName(m.ElemType)), true, owner)
		}
	}

	switch {
	case expr.IsPrimitive(att.Type):
		return
	case isut:
		switch {
		case expr.IsArray(ut), expr.IsMap(ut):
			// A named collection owns its wrapper object directly. Adding
			// another named type here would declare two protobuf messages.
			attribute := ut.Attribute()
			wrapper := protoBufWrapperAttribute(attribute, false)
			wrapper.Description = attribute.Description
			for name, values := range attribute.Meta {
				wrapper.Meta[name] = append([]string(nil), values...)
			}
			ut.SetAttribute(wrapper)
		}
		makeProtoBufMessageR(ut.Attribute(), ut.Name(), expr.UserTypeExampleIdentity(ut), true, seen)
	case expr.IsArray(att.Type):
		ar := expr.AsArray(att.Type)
		elementOwner := owner.ArrayElement(0)
		makeProtoBufMessageR(ar.ElemType, tname+"Elem", elementOwner, false, seen)
		wrap(ar.ElemType)
	case expr.IsMap(att.Type):
		m := expr.AsMap(att.Type)
		valueOwner := owner.MapValue(0)
		makeProtoBufMessageR(m.ElemType, tname+"Value", valueOwner, false, seen)
		wrap(m.ElemType)
	case expr.IsUnion(att.Type):
		for _, nat := range expr.AsUnion(att.Type).Values {
			makeProtoBufMessageR(nat.Attribute, nat.Name, owner.UnionMember(nat.Name), false, seen)
		}
	case expr.IsObject(att.Type):
		for _, nat := range *(expr.AsObject(att.Type)) {
			makeProtoBufMessageR(nat.Attribute, nat.Name, owner.Member(nat.Name), false, seen)
		}
	}
}

// wrapAttr makes the attribute type a user type by wrapping the given
// attribute into an attribute named "field".
func wrapAttr(att *expr.AttributeExpr, tname string, req bool, owner expr.ExampleIdentity) {
	switch dt := att.Type.(type) {
	case expr.UserType:
		// Don't change the original user type. Create a copy and wrap that.
		att.Type = expr.NewGeneratedUserType(dt.Name(), protoBufWrapperAttribute(expr.DupAtt(dt.Attribute()), req), owner)
	default:
		att.Type = expr.NewGeneratedUserType(tname, protoBufWrapperAttribute(att, req), owner)
	}
	// Validation is moved to wrapped attribute.
	att.Validation = nil
}

// protoBufWrapperAttribute puts a scalar or collection in one protobuf object
// field. Collection rules stay on that field so empty values retain their
// existing validation behavior.
func protoBufWrapperAttribute(attr *expr.AttributeExpr, req bool) *expr.AttributeExpr {
	res := &expr.AttributeExpr{
		Type: &expr.Object{
			&expr.NamedAttributeExpr{
				Name: wrappedField,
				Attribute: &expr.AttributeExpr{
					Type:       attr.Type,
					Meta:       expr.MetaExpr{"rpc:tag": []string{"1"}},
					Validation: attr.Validation,
				},
			},
		},
		Meta: expr.MetaExpr{wrappedAttrMeta: []string{wrappedField}},
	}
	if req && !expr.IsArray(attr.Type) && !expr.IsMap(attr.Type) {
		res.Validation = &expr.ValidationExpr{
			Required: []string{wrappedField},
		}
	}
	return res
}

// protoBufMessageName returns the protocol buffer message name of the given
// attribute type.
func protoBufMessageName(att *expr.AttributeExpr, service *ServiceData) string {
	return protoBufFullMessageName(att, "", service)
}

// protoBufSourceMessageName returns the message name written to the .proto
// file.
func protoBufSourceMessageName(att *expr.AttributeExpr, service *ServiceData) string {
	userType, ok := att.Type.(expr.UserType)
	if !ok {
		if composite, ok := att.Type.(expr.CompositeExpr); ok {
			return protoBufSourceMessageName(composite.Attribute(), service)
		}
		panic(fmt.Sprintf("data type is not a protobuf message: received type %T", att.Type)) // bug
	}
	record := service.protobuf.message(att)
	if record == nil {
		panic(fmt.Sprintf("protobuf message %q has no planned name", userType.Name()))
	}
	return record.protoName
}

// protoBufFullMessageName returns the protocol buffer message name of the
// given user type qualified with the given package name if applicable.
func protoBufFullMessageName(att *expr.AttributeExpr, pkg string, service *ServiceData) string {
	switch actual := att.Type.(type) {
	case expr.UserType:
		if service.protobuf == nil {
			panic(fmt.Sprintf("protobuf message %q has no package catalog", actual.Name()))
		}
		record := service.protobuf.message(att)
		if record == nil {
			panic(fmt.Sprintf("protobuf message %q has no frozen declaration", actual.Name()))
		}
		n := record.name
		if pkg == "" {
			return n
		}
		return pkg + "." + n
	case expr.CompositeExpr:
		return protoBufFullMessageName(actual.Attribute(), pkg, service)
	default:
		panic(fmt.Sprintf("data type is not a protobuf message: received type %T", actual)) // bug
	}
}

// protoBufGoFullTypeName returns the protocol buffer type name qualified with
// the given package name for the given attribute generated after compiling
// the proto file (in *.pb.go).
func protoBufGoFullTypeName(att *expr.AttributeExpr, pkg string, service *ServiceData) string {
	if isExternalMessage(att) {
		proto := att.Meta["struct:field:proto"]
		typ := proto[2]
		if len(proto) > 3 {
			elems := strings.Split(proto[3], "/")
			typ = elems[len(elems)-1] + "." + typ
		}
		return typ
	}
	if primitive := transformrules.PrimitiveAlias(att); primitive != nil {
		return protoBufGoFullTypeName(primitive, pkg, service)
	}
	switch actual := att.Type.(type) {
	case *expr.Union:
		if service.protobuf == nil {
			panic(fmt.Sprintf("protobuf oneof %q has no package catalog", actual.Name()))
		}
		name := service.protobuf.unionName(att)
		if pkg == "" {
			return name
		}
		return pkg + "." + name
	case expr.UserType, expr.CompositeExpr:
		return protoBufFullMessageName(att, pkg, service)
	case expr.Primitive:
		return protoBufNativeGoTypeName(att.Type)
	case *expr.Array:
		return "[]" + protoBufGoFullTypeRef(actual.ElemType, pkg, service)
	case *expr.Map:
		return fmt.Sprintf("map[%s]%s",
			protoBufGoFullTypeRef(actual.KeyType, pkg, service),
			protoBufGoFullTypeRef(actual.ElemType, pkg, service))
	case *expr.Object:
		return service.Scope.GoTypeDef(att, false, false)
	default:
		panic(fmt.Sprintf("unknown data type %T", actual)) // bug
	}
}

// isExternalMessage reports whether att maps to a protobuf message whose Go
// type is named by struct:field:proto rather than generated by Goa, such as
// google.protobuf.Timestamp.
func isExternalMessage(att *expr.AttributeExpr) bool {
	return len(att.Meta["struct:field:proto"]) > 2
}

// isUncheckedExternalMessage reports whether att is a field, element, or
// branch that holds a message whose Go type Goa does not generate. Goa writes
// no validator for such a message; generation rejects the rules that a
// validator would have to check. The mapping has no effect when written on a
// type's own definition, whose message Goa still generates and validates.
func isUncheckedExternalMessage(att *expr.AttributeExpr) bool {
	_, named := att.Type.(expr.UserType)
	return named && isExternalMessage(att) && !expr.IsPrimitive(att.Type)
}

// uncheckedExternalMessageRule returns an error when att maps a type to an
// external message and that type defines a rule Goa would have to check on
// the message. Required primitive fields are accepted: Goa reads them as plain
// values, which cannot record absence.
func uncheckedExternalMessageRule(att *expr.AttributeExpr) error {
	if !isUncheckedExternalMessage(att) {
		return nil
	}
	externalLayout := codegen.GoLayoutPolicy{IgnoreRequired: true, IgnoreRequiredCollections: true}
	if !codegen.NeedsValidation(att, externalLayout) {
		return nil
	}
	return fmt.Errorf(
		"a field is mapped to protobuf message %q, which Goa does not generate, so Goa cannot validate it over gRPC: "+
			"remove the rules that need a generated check, or remove the \"struct:field:proto\" mapping",
		att.Meta["struct:field:proto"][0],
	)
}

// protoBufShapeTypeName returns the type name used when Goa wraps an array or
// map inside a protobuf message. It reads the design but does not reserve a Go
// name for the generated message.
func protoBufShapeTypeName(att *expr.AttributeExpr) string {
	if protos := att.Meta["struct:field:proto"]; len(protos) > 0 {
		return protos[0]
	}
	switch actual := att.Type.(type) {
	case expr.Primitive:
		return protoNativeType(actual)
	case expr.UserType:
		if names := att.Meta["struct:name:proto"]; len(names) > 0 {
			return names[0]
		}
		if names := actual.Attribute().Meta["struct:name:proto"]; len(names) > 0 {
			return names[0]
		}
		return codegen.ProtobufName(actual.Name())
	case expr.CompositeExpr:
		return protoBufShapeTypeName(actual.Attribute())
	case *expr.Object:
		return "Object"
	case *expr.Union:
		if actual.TypeName != "" {
			return codegen.ProtobufName(actual.TypeName)
		}
		return "Union"
	default:
		panic(fmt.Sprintf("unknown protobuf shaping type %T", actual)) // bug
	}
}

// protoType returns the protocol buffer type name for the given attribute.
func protoType(att *expr.AttributeExpr, sd *ServiceData) string {
	if protos := att.Meta["struct:field:proto"]; len(protos) > 0 {
		return protos[0]
	}
	return protoBufMessageDef(att, sd)
}

// protoBufMessageDef returns the protocol buffer code that defines a message
// which matches the data structure definition (the part that comes after
// `message foo`). The message is defined using the proto3 syntax.
func protoBufMessageDef(att *expr.AttributeExpr, sd *ServiceData) string {
	switch actual := att.Type.(type) {
	case expr.Primitive:
		return protoNativeType(att.Type)
	case *expr.Array:
		return "repeated " + protoType(actual.ElemType, sd)
	case *expr.Map:
		return fmt.Sprintf("map<%s, %s>", protoType(actual.KeyType, sd), protoType(actual.ElemType, sd))
	case *expr.Union:
		return protoBufUnionDef(actual.Name(), att, actual, sd)
	case expr.UserType:
		if actual == expr.Empty {
			return " {}"
		}
		if prim := transformrules.PrimitiveAlias(att); prim != nil {
			return protoBufMessageDef(prim, sd)
		}
		return protoBufSourceMessageName(att, sd)
	case *expr.Object:
		var ss []string
		ss = append(ss, " {")
		ss = append(ss, protoBufReservations(att)...)
		for _, nat := range *actual {
			if expr.IsUnion(nat.Attribute.Type) {
				ss = append(ss, protoBufUnionDef(nat.Name, nat.Attribute, expr.AsUnion(nat.Attribute.Type), sd))
				continue
			}
			var (
				fn   string
				fnum uint64
				typ  string
				opt  string
				desc string
			)
			{
				fn = protobufSourceFieldName(nat.Name)
				if sd.protobuf != nil {
					fn = sd.protobuf.plan.sourceFieldName(nat.Attribute)
				}
				fnum = rpcTag(nat.Attribute)
				if prim := transformrules.PrimitiveAlias(nat.Attribute); prim != nil {
					typ = protoType(prim, sd)
				} else {
					typ = protoType(nat.Attribute, sd)
				}
				if expr.IsPrimitive(nat.Attribute.Type) && transformrules.UnaliasPrimitive(nat.Attribute).Type.Kind() != expr.AnyKind {
					opt = "optional "
				}
				if nat.Attribute.Description != "" {
					desc = codegen.Comment(nat.Attribute.Description) + "\n\t"
				}
			}
			optJSON := protoJSONOption(nat.Attribute)
			ss = append(ss, fmt.Sprintf("\t%s%s%s %s = %d%s;", desc, opt, typ, fn, fnum, optJSON))
		}
		ss = append(ss, "}")
		return strings.Join(ss, "\n")
	default:
		panic(fmt.Sprintf("unknown data type %T", actual)) // bug
	}
}

// protoBufReservations renders removed field numbers and names declared on a
// Goa type. Sorting keeps generated schemas stable when metadata values are
// assembled from multiple design files.
func protoBufReservations(att *expr.AttributeExpr) []string {
	var reservations []string
	if values := att.Meta[protoBufReservedNumberMeta]; len(values) > 0 {
		numbers := make([]uint64, len(values))
		for i, value := range values {
			number, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				panic(fmt.Sprintf("invalid protobuf reserved field number %q: %v", value, err))
			}
			numbers[i] = number
		}
		slices.Sort(numbers)
		parts := make([]string, len(numbers))
		for i, number := range numbers {
			parts[i] = strconv.FormatUint(number, 10)
		}
		reservations = append(reservations, "\treserved "+strings.Join(parts, ", ")+";")
	}
	if values := att.Meta[protoBufReservedNameMeta]; len(values) > 0 {
		names := slices.Clone(values)
		slices.Sort(names)
		parts := make([]string, len(names))
		for i, name := range names {
			parts[i] = strconv.Quote(name)
		}
		reservations = append(reservations, "\treserved "+strings.Join(parts, ", ")+";")
	}
	return reservations
}

// protoBufUnionDef renders a protobuf oneof using the source names stored in
// the service plan. Tests that render an isolated message use the same fallback
// spelling rules without reserving package names.
func protoBufUnionDef(name string, attribute *expr.AttributeExpr, union *expr.Union, sd *ServiceData) string {
	oneofName := codegen.ProtobufFieldName(name)
	fieldNames := make([]string, len(union.Values))
	for index, branch := range union.Values {
		fieldNames[index] = protobufSourceFieldName(branch.Name)
	}
	if sd.protobuf == nil {
		for slices.Contains(fieldNames, oneofName) {
			oneofName += "_oneof"
		}
	} else {
		oneofName = sd.protobuf.plan.sourceOneofName(attribute)
		for index, branch := range union.Values {
			fieldNames[index] = sd.protobuf.plan.sourceFieldName(branch.Attribute)
		}
	}
	def := "\toneof " + oneofName + " {"
	for i, nat := range union.Values {
		fn := fieldNames[i]
		fnum := rpcTag(nat.Attribute)
		var typ string
		if prim := transformrules.PrimitiveAlias(nat.Attribute); prim != nil {
			typ = protoType(prim, sd)
		} else {
			typ = protoType(nat.Attribute, sd)
		}
		var desc string
		if d := nat.Attribute.Description; d != "" {
			desc = codegen.Comment(d) + "\n\t"
		}
		opt := protoJSONOption(nat.Attribute)
		def += fmt.Sprintf("\n\t\t%s%s %s = %d%s;", desc, typ, fn, fnum, opt)
	}
	return def + "\n\t}"
}

func protoJSONOption(att *expr.AttributeExpr) string {
	if att == nil || att.Meta == nil {
		return ""
	}
	if names := att.Meta["proto:tag:json"]; len(names) > 0 && names[0] != "" {
		return fmt.Sprintf(" [json_name = %q]", names[0])
	}
	return ""
}

// protoBufGoFullTypeRef returns the Go code qualified with package name that
// refers to the Go type generated by compiling the protocol buffer
// (in *.pb.go) for the given attribute.
func protoBufGoFullTypeRef(att *expr.AttributeExpr, pkg string, service *ServiceData) string {
	name := protoBufGoFullTypeName(att, pkg, service)
	if expr.IsObject(att.Type) || expr.IsUnion(att.Type) {
		return "*" + name
	}
	return name
}

// protoNativeType returns the protocol buffer built-in type
// corresponding to the given primitive type. It panics if t is not a
// primitive type.
func protoNativeType(t expr.DataType) string {
	switch t.Kind() {
	case expr.BooleanKind:
		return "bool"
	case expr.IntKind:
		return "sint32"
	case expr.Int32Kind:
		return "sint32"
	case expr.Int64Kind:
		return "sint64"
	case expr.UIntKind:
		return "uint32"
	case expr.UInt32Kind:
		return "uint32"
	case expr.UInt64Kind:
		return "uint64"
	case expr.Float32Kind:
		return "float"
	case expr.Float64Kind:
		return "double"
	case expr.StringKind:
		return "string"
	case expr.BytesKind:
		return "bytes"
	case expr.AnyKind:
		return "google.protobuf.Value"
	default:
		panic(fmt.Sprintf("cannot compute native protocol buffer type for %T", t)) // bug
	}
}

// protoBufNativeGoTypeName returns the Go type corresponding to the given
// primitive type generated by the protocol buffer compiler after compiling
// the ".proto" file (in *.pb.go).
func protoBufNativeGoTypeName(t expr.DataType) string {
	switch t.Kind() {
	case expr.BooleanKind:
		return "bool"
	case expr.IntKind:
		return "int32"
	case expr.Int32Kind:
		return "int32"
	case expr.Int64Kind:
		return "int64"
	case expr.UIntKind:
		return "uint32"
	case expr.UInt32Kind:
		return "uint32"
	case expr.UInt64Kind:
		return "uint64"
	case expr.Float32Kind:
		return "float32"
	case expr.Float64Kind:
		return "float64"
	case expr.StringKind:
		return "string"
	case expr.BytesKind:
		return "[]byte"
	case expr.AnyKind:
		return "*structpb.Value"
	default:
		panic(fmt.Sprintf("cannot compute native protocol buffer type for %T %v", t, t)) // bug
	}
}

// rpcTag returns the unique numbered RPC tag from the given attribute. Every
// gRPC message field carries a tag by the time codegen runs: DSL validation
// rejects untagged fields and synthesized wrapper fields are tagged at
// creation, so a missing or unparseable tag is a bug.
func rpcTag(a *expr.AttributeExpr) uint64 {
	t, ok := a.FieldTag()
	if !ok {
		panic(fmt.Sprintf("attribute of type %q has no rpc:tag meta", a.Type.Name())) // bug
	}
	tag, err := strconv.ParseUint(t, 10, 64)
	if err != nil {
		panic(err) // bug
	}
	return tag
}
