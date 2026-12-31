package codegen

import (
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

type (
	// protobufValidationView copies the part of a wire graph used by each
	// selected shape. Two views of a shared wire type own separate checks.
	protobufValidationView struct {
		attributes map[protobufAttributePair]*expr.AttributeExpr
		types      map[protobufValidationViewType]expr.UserType
	}

	// protobufValidationViewType identifies the wire declaration and the
	// selected body used by one occurrence of that declaration.
	protobufValidationViewType struct {
		wire     expr.UserType
		selected *expr.AttributeExpr
	}
)

// grpcProtobufValidationForView keeps the complete protobuf layout and copies
// only the validation rules for fields carried by the selected result.
func grpcProtobufValidationForView(response, selected *expr.AttributeExpr) *expr.AttributeExpr {
	view := &protobufValidationView{
		attributes: make(map[protobufAttributePair]*expr.AttributeExpr),
		types:      make(map[protobufValidationViewType]expr.UserType),
	}
	return view.copy(response, selected)
}

// copy keeps one attribute per wire occurrence and selected shape. A nil
// selection copies the wire shape without validation for an omitted field.
func (v *protobufValidationView) copy(wire, selected *expr.AttributeExpr) *expr.AttributeExpr {
	pair := protobufAttributePair{left: wire, right: selected}
	if copy := v.attributes[pair]; copy != nil {
		return copy
	}
	copy := expr.DupAttShallow(wire)
	if selected == nil {
		copy.Validation = nil
	}
	v.attributes[pair] = copy
	if named, ok := wire.Type.(expr.UserType); ok {
		copy.Type = v.copyType(wire, named, selected)
		return copy
	}
	var selection expr.DataType
	if selected != nil {
		for {
			named, ok := selected.Type.(expr.UserType)
			if !ok {
				break
			}
			selected = named.Attribute()
		}
		selection = selected.Type
	}

	switch actual := wire.Type.(type) {
	case *expr.Object:
		var fields expr.Object
		if selection != nil {
			selectedObject := expr.AsObject(selection)
			if selectedObject == nil {
				panic("selected gRPC result view does not match its protobuf response")
			}
			fields = *selectedObject
		}
		object := make(expr.Object, 0, len(*actual))
		for _, field := range *actual {
			object.Set(field.Name, v.copy(field.Attribute, fields.Attribute(field.Name)))
		}
		if copy.Validation != nil {
			required := copy.Validation.Required[:0]
			for _, name := range copy.Validation.Required {
				if fields.Attribute(name) != nil && selected.IsRequired(name) {
					required = append(required, name)
				}
			}
			copy.Validation.Required = required
		}
		copy.Type = &object
	case *expr.Array:
		var element *expr.AttributeExpr
		if selection != nil {
			selectedArray := expr.AsArray(selection)
			if selectedArray == nil {
				panic("selected gRPC result view does not match its protobuf response array")
			}
			element = selectedArray.ElemType
		}
		array := *actual
		array.ElemType = v.copy(actual.ElemType, element)
		copy.Type = &array
	case *expr.Map:
		var key, element *expr.AttributeExpr
		if selection != nil {
			mapping := expr.AsMap(selection)
			if mapping == nil {
				panic("selected gRPC result view does not match its protobuf response map")
			}
			key, element = mapping.KeyType, mapping.ElemType
		}
		copy.Type = &expr.Map{KeyType: v.copy(actual.KeyType, key), ElemType: v.copy(actual.ElemType, element)}
	case *expr.Union:
		var selectedUnion *expr.Union
		if selection != nil {
			selectedUnion = expr.AsUnion(selection)
			if selectedUnion == nil || len(selectedUnion.Values) != len(actual.Values) {
				panic("selected gRPC result view does not match its protobuf response union")
			}
		}
		union := *actual
		union.Values = make([]*expr.NamedAttributeExpr, len(actual.Values))
		for index, branch := range actual.Values {
			var selectedBranch *expr.AttributeExpr
			if selectedUnion != nil {
				selectedBranch = selectedUnion.Values[index].Attribute
			}
			union.Values[index] = &expr.NamedAttributeExpr{
				Name:      branch.Name,
				Attribute: v.copy(branch.Attribute, selectedBranch),
			}
		}
		copy.Type = &union
	}
	return copy
}

// copyType registers the selected definition before copying its fields so
// recursive references select that exact copy.
func (v *protobufValidationView) copyType(wire *expr.AttributeExpr, named expr.UserType, selected *expr.AttributeExpr) expr.UserType {
	var wrapper *expr.AttributeExpr
	if len(named.Attribute().Meta[wrappedAttrMeta]) > 0 {
		wrapper = transformrules.UnwrapProtobuf(wire)
		if selected != nil {
			selected = unwrapSelectedGRPCView(selected, wrapper.Type.Kind())
		}
	} else if selected != nil {
		if selectedType, ok := selected.Type.(expr.UserType); ok {
			selected = selectedType.Attribute()
		}
	}
	key := protobufValidationViewType{wire: named, selected: selected}
	if copy := v.types[key]; copy != nil {
		return copy
	}
	copy := named.Dup(nil)
	v.types[key] = copy
	if wrapper == nil {
		copy.SetAttribute(v.copy(named.Attribute(), selected))
		return copy
	}
	body := expr.DupAttShallow(named.Attribute())
	if selected == nil {
		body.Validation = nil
	}
	body.Type = &expr.Object{{Name: wrappedField, Attribute: v.copy(wrapper, selected)}}
	copy.SetAttribute(body)
	return copy
}

// unwrapSelectedGRPCView follows service type names until the selection has
// the same value shape as the protobuf wrapper field.
func unwrapSelectedGRPCView(selected *expr.AttributeExpr, kind expr.Kind) *expr.AttributeExpr {
	for selected.Type.Kind() != kind {
		userType, ok := selected.Type.(expr.UserType)
		if !ok {
			panic("selected gRPC result view does not match its protobuf wrapper")
		}
		selected = userType.Attribute()
	}
	return selected
}
