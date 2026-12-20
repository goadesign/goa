// This file tells the shared Go conversion code how protobuf wrappers,
// collections, unions, and nil values differ from service values.
package codegen

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

type (
	// protobufOneofAttributor returns the Go wrapper type generated for one
	// protobuf union branch.
	protobufOneofAttributor interface {
		OneofWrapper(*expr.AttributeExpr) string
	}
)

var (
	// transformToProtoProgram owns the immutable service-to-protobuf rules used
	// by every generated gRPC package.
	transformToProtoProgram *codegen.TransformProgram
	// transformFromProtoProgram owns the immutable protobuf-to-service rules used
	// by every generated gRPC package.
	transformFromProtoProgram *codegen.TransformProgram
	// renderGoArrayT writes a conversion between service and protobuf arrays.
	renderGoArrayT *template.Template
	// renderGoMapT writes a conversion between service and protobuf maps.
	renderGoMapT *template.Template
	// renderGoUnionToProtoT writes a service union into a protobuf oneof.
	renderGoUnionToProtoT *template.Template
	// renderGoUnionFromProtoT writes a protobuf oneof into a service union.
	renderGoUnionFromProtoT *template.Template
)

// grpcTransformProgram returns the one conversion program for a direction.
// Plans made from the returned value may share helpers after their complete
// generated type layouts and child calls have been compared.
func grpcTransformProgram(proto bool) *codegen.TransformProgram {
	if proto {
		return transformToProtoProgram
	}
	return transformFromProtoProgram
}

// The templates are initialized here because Go cannot initialize this cycle
// of template functions in the variable declarations.
func init() {
	var err error
	transformToProtoProgram, err = codegen.NewTransformProgramWithRules(transformrules.Protobuf(true), protoRenderingHooks(true))
	if err != nil {
		panic(fmt.Sprintf("create service-to-protobuf transform program: %s", err))
	}
	transformFromProtoProgram, err = codegen.NewTransformProgramWithRules(transformrules.Protobuf(false), protoRenderingHooks(false))
	if err != nil {
		panic(fmt.Sprintf("create protobuf-to-service transform program: %s", err))
	}

	fm := template.FuncMap{
		"transformAttribute":  codegen.TransformAttribute,
		"transformHelperName": codegen.TransformHelperName,
	}
	renderGoArrayT = template.Must(template.New("renderGoArray").Funcs(fm).Parse(grpcTemplates.Read(grpcTransformGoArrayT)))
	renderGoMapT = template.Must(template.New("renderGoMap").Funcs(fm).Parse(grpcTemplates.Read(grpcTransformGoMapT)))
	renderGoUnionToProtoT = template.Must(template.New("renderGoUnionToProto").Parse(grpcTemplates.Read(grpcTransformGoUnionToProtoT)))
	renderGoUnionFromProtoT = template.Must(template.New("renderGoUnionFromProto").Parse(grpcTemplates.Read(grpcTransformGoUnionFromProtoT)))
}

// protoRenderingHooks writes the conversions selected by the protobuf rules.
// proto is true when the target is the protobuf value.
func protoRenderingHooks(proto bool) *codegen.TransformHooks {
	return &codegen.TransformHooks{
		PlainRequiredFields: func(att *expr.AttributeExpr, target bool) bool {
			// Only the protobuf side uses the external Go type. A result view
			// carries the same mapping but keeps pointer fields.
			return target == proto && isExternalMessage(att)
		},
		ConvertPrimitive: func(src, tgt *expr.AttributeExpr, srcVar string, srcPtr, tgtPtr bool, ta *codegen.TransformAttrs) (string, bool) {
			exp := convertType(src, tgt, srcPtr, tgtPtr, srcVar, proto, ta)
			if _, isSrcUT := src.Type.(expr.UserType); isSrcUT && !proto {
				// A service alias must keep its named Go type.
				deref := ""
				if srcPtr {
					deref = "*"
				}
				exp = fmt.Sprintf("%s(%s%s)", ta.TargetCtx.Scope.Ref(tgt, ta.TargetCtx.Pkg(tgt)), deref, srcVar)
			}
			return exp, true
		},
		TransformArray: func(source, target *expr.Array, sourceVar, targetVar string, newVar bool, ta *codegen.TransformAttrs) (string, error) {
			return renderArrayTransform(source, target, sourceVar, targetVar, newVar, proto, ta)
		},
		TransformMap: func(source, target *expr.Map, sourceVar, targetVar string, newVar bool, ta *codegen.TransformAttrs) (string, error) {
			return renderMapTransform(source, target, sourceVar, targetVar, newVar, proto, ta)
		},
		TransformUnion: func(source, target *expr.AttributeExpr, sourceVar, targetVar string, _ bool, _, _ *expr.AttributeExpr, ta *codegen.TransformAttrs) (string, error) {
			if proto {
				// The service union accessor returns the selected branch value.
				return renderUnionToProtoTransform(source, target, sourceVar, targetVar, false, ta)
			}
			// Select the matching branch in the service union.
			return renderUnionFromProtoTransform(source, target, sourceVar, targetVar, ta)
		},
		GuardCondition: func(src *expr.AttributeExpr, srcVar string, required, srcPtr bool) (string, bool) {
			// Validated protobuf collections may be nil when empty. Always
			// construct required service collections, including inside a
			// present wrapper; decoding already checks required wrappers.
			if !proto && required && (expr.IsArray(src.Type) || expr.IsMap(src.Type)) {
				return "", true
			}
			// Required primitive fields have already passed validation. Copy
			// them directly so a missing pointer still exposes an invalid input.
			// Primitive values without pointers also need no presence check.
			if expr.IsPrimitive(src.Type) && (required || !srcPtr) {
				return "", true
			}
			if proto && expr.IsUnion(src.Type) {
				if srcPtr {
					return fmt.Sprintf("if %s != nil && %s.Kind() != \"\" {\n", srcVar, srcVar), true
				}
				return fmt.Sprintf("if %s.Kind() != \"\" {\n", srcVar), true
			}
			return fmt.Sprintf("if %s != nil {\n", srcVar), true
		},
		ZeroTypeName: func(tgt *expr.AttributeExpr) (string, bool) {
			if proto {
				return protoBufNativeGoTypeName(tgt.Type), true
			}
			return "", false
		},
	}
}

// renderArrayTransform writes code that copies sourceVar into the target array.
// proto is true when the target is a protobuf array. The shared conversion code
// opens any protobuf wrapper around an array element.
func renderArrayTransform(source, target *expr.Array, sourceVar, targetVar string, newVar, proto bool, ta *codegen.TransformAttrs) (string, error) {
	elem := target.ElemType
	if proto {
		elem = transformrules.UnaliasPrimitive(elem)
	}
	targetRef := ta.TargetCtx.Scope.Ref(elem, ta.TargetCtx.Pkg(elem))
	if !proto {
		var err error
		targetRef, err = serviceCollectionTypeRef(elem, ta.TargetCtx)
		if err != nil {
			return "", err
		}
	}

	useHelper := protoCollectionUsesHelper(source.ElemType, target.ElemType)
	// Nullable named objects and inline objects keep nil entries at their
	// original positions before conversion code reads any object fields.
	guardNil := (!useHelper || !source.NonNullableElems) &&
		expr.IsObject(source.ElemType.Type) && expr.IsObject(target.ElemType.Type)

	loopVar, childAttrs := ta.EnterCollection()
	childAttrs, err := childAttrs.EnterLocalBlock(sourceVar, targetVar, loopVar, "val")
	if err != nil {
		return "", err
	}
	data := map[string]any{
		"ElemTypeRef":    targetRef,
		"SourceElem":     source.ElemType,
		"TargetElem":     target.ElemType,
		"SourceVar":      sourceVar,
		"TargetVar":      targetVar,
		"NewVar":         newVar,
		"TransformAttrs": childAttrs,
		"LoopVar":        loopVar,
		"ValVar":         "val",
		"GuardNil":       guardNil,
		"UseHelper":      useHelper,
	}
	var buf bytes.Buffer
	if err := renderGoArrayT.Execute(&buf, data); err != nil {
		return "", err
	}
	return ensureTrailingNewline(buf.String()), nil
}

// renderMapTransform writes code that copies sourceVar into the target map.
// proto is true when the target is a protobuf map. Protobuf map values may use
// wrapper messages; protobuf map keys may not.
func renderMapTransform(source, target *expr.Map, sourceVar, targetVar string, newVar, proto bool, ta *codegen.TransformAttrs) (string, error) {
	if err := codegen.IsCompatible(source.KeyType.Type, target.KeyType.Type, sourceVar+"[key]", targetVar+"[key]"); err != nil {
		return "", err
	}
	kt := target.KeyType
	et := target.ElemType
	if proto {
		kt = transformrules.UnaliasPrimitive(kt)
		et = transformrules.UnaliasPrimitive(et)
	}
	keyRef := ta.TargetCtx.Scope.Ref(kt, ta.TargetCtx.Pkg(kt))
	elemRef := ta.TargetCtx.Scope.Ref(et, ta.TargetCtx.Pkg(et))
	if !proto {
		var err error
		keyRef, err = serviceCollectionTypeRef(kt, ta.TargetCtx)
		if err != nil {
			return "", err
		}
		elemRef, err = serviceCollectionTypeRef(et, ta.TargetCtx)
		if err != nil {
			return "", err
		}
	}
	loopVar := ""
	if depth := codegen.MapDepth(target); depth > 0 {
		loopVar = string(rune(97 + depth))
	}
	elemTarget := "tv" + loopVar
	blockAttrs, err := ta.EnterLocalBlock(sourceVar, targetVar, "key", "val", "tk", elemTarget)
	if err != nil {
		return "", err
	}
	useHelper := protoCollectionUsesHelper(source.ElemType, target.ElemType)
	// A nil object value keeps its map key without calling a strict object
	// helper. Wrapper collections retain their existing empty value.
	guardNil := !proto && transformrules.IsProtobufWrapper(source.ElemType) ||
		expr.IsObject(source.ElemType.Type) && expr.IsObject(target.ElemType.Type)
	var elemTransform string
	if useHelper {
		elemTransform = fmt.Sprintf("%s = %s(val)\n", elemTarget, codegen.TransformHelperName(source.ElemType, target.ElemType, blockAttrs))
	} else {
		elemTransform, err = codegen.TransformAttribute(source.ElemType, target.ElemType, "val", elemTarget, !guardNil, blockAttrs)
		if err != nil {
			return "", err
		}
	}
	if guardNil {
		elemTransform = fmt.Sprintf("var %s %s\nif val != nil {\n%s}\n", elemTarget, elemRef, elemTransform)
	}
	data := map[string]any{
		"KeyTypeRef":     keyRef,
		"ElemTypeRef":    elemRef,
		"SourceKey":      source.KeyType,
		"TargetKey":      target.KeyType,
		"SourceVar":      sourceVar,
		"TargetVar":      targetVar,
		"NewVar":         newVar,
		"TransformAttrs": blockAttrs,
		"LoopVar":        loopVar,
		"ElemTransform":  elemTransform,
	}
	var buf bytes.Buffer
	if err := renderGoMapT.Execute(&buf, data); err != nil {
		return "", err
	}
	return ensureTrailingNewline(buf.String()), nil
}

// protoCollectionUsesHelper selects named object conversions, matching the
// shared transform planner. Collection wrappers contain arrays or maps on the
// service side, so they stay inline until their object elements are reached.
func protoCollectionUsesHelper(source, target *expr.AttributeExpr) bool {
	_, sourceNamed := source.Type.(expr.UserType)
	_, targetNamed := target.Type.(expr.UserType)
	return sourceNamed && targetNamed && expr.IsObject(source.Type) && expr.IsObject(target.Type)
}

// renderUnionToProtoTransform writes a service union from sourceVar into the
// protobuf oneof in targetVar.
func renderUnionToProtoTransform(source, target *expr.AttributeExpr, sourceVar, targetVar string, sourcePtr bool, ta *codegen.TransformAttrs) (string, error) {
	if err := codegen.IsCompatible(source.Type, target.Type, sourceVar, targetVar); err != nil {
		return "", err
	}
	src, tgt := expr.AsUnion(source.Type), expr.AsUnion(target.Type)
	cases := make([]map[string]any, 0, len(src.Values))
	for i, sv := range src.Values {
		tv := tgt.Values[i]
		fieldName := ta.TargetCtx.Scope.Field(tv.Attribute, tv.Name, true)
		scope := ta.TargetCtx.Scope.(protobufOneofAttributor)
		wrapperType := scope.OneofWrapper(tv.Attribute)
		cases = append(cases, map[string]any{
			"TypeTag":           sv.Name,
			"SourceFieldName":   codegen.Goify(sv.Name, true),
			"TargetWrapperType": wrapperType,
			"TargetFieldName":   fieldName,
			"ConvertedValue":    convertType(sv.Attribute, tv.Attribute, false, false, "actual", true, ta),
		})
	}

	data := map[string]any{
		"SourceVar": sourceVar,
		"TargetVar": targetVar,
		"SourcePtr": sourcePtr,
		"Cases":     cases,
	}
	var buf bytes.Buffer
	if err := renderGoUnionToProtoT.Execute(&buf, data); err != nil {
		return "", err
	}
	return ensureTrailingNewline(buf.String()), nil
}

// renderUnionFromProtoTransform writes the protobuf oneof in sourceVar into the
// service union in targetVar.
func renderUnionFromProtoTransform(source, target *expr.AttributeExpr, sourceVar, targetVar string, ta *codegen.TransformAttrs) (string, error) {
	if err := codegen.IsCompatible(source.Type, target.Type, sourceVar, targetVar); err != nil {
		return "", err
	}
	src, tgt := expr.AsUnion(source.Type), expr.AsUnion(target.Type)
	cases := make([]map[string]any, 0, len(src.Values))
	for i, sv := range src.Values {
		tv := tgt.Values[i]
		sourceFieldName := ta.SourceCtx.Scope.Field(sv.Attribute, sv.Name, true)
		scope := ta.SourceCtx.Scope.(protobufOneofAttributor)
		wrapperType := scope.OneofWrapper(sv.Attribute)
		cases = append(cases, map[string]any{
			"SourceValueTypeRef": "*" + wrapperType,
			"TargetFieldName":    codegen.Goify(tv.Name, true),
			"ConvertedValue":     convertType(sv.Attribute, tv.Attribute, false, false, "val."+sourceFieldName, false, ta),
		})
	}
	data := map[string]any{
		"SourceVar": sourceVar,
		"TargetVar": targetVar,
		"Cases":     cases,
	}
	var buf bytes.Buffer
	if err := renderGoUnionFromProtoT.Execute(&buf, data); err != nil {
		return "", err
	}
	return ensureTrailingNewline(buf.String()), nil
}

// ensureTrailingNewline appends a newline when surrounding generated code must
// continue on the next line.
func ensureTrailingNewline(code string) string {
	if code != "" && !strings.HasSuffix(code, "\n") {
		code += "\n"
	}
	return code
}

// serviceCollectionTypeRef reads the retained Go layout for a decoded collection
// value. Object elements keep their pointers and nested collections keep the
// pointer and import choices already used by the service declaration.
func serviceCollectionTypeRef(attribute *expr.AttributeExpr, context *codegen.AttributeContext) (string, error) {
	resolver, ok := context.Scope.(codegen.GoTypeLayoutResolver)
	if !ok {
		return "", fmt.Errorf("service collection has no linked Go type resolver")
	}
	layout, err := resolver.GoTypeLayout(attribute, context.LayoutPolicy())
	if err != nil {
		return "", err
	}
	if expr.IsObject(attribute.Type) {
		return layout.RefWithPointer(true), nil
	}
	return layout.Def(), nil
}
