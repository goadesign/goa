// This file verifies generated transformations between service values and
// protobuf messages.
package codegen

import (
	"testing"

	"goa.design/goa/v3/codegen/testutil"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	ctestdata "goa.design/goa/v3/codegen/testdata"
	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

func TestProtoBufTransform(t *testing.T) {
	root := codegen.RunDSL(t, ctestdata.TestTypesDSL)
	var (
		sd = &ServiceData{Name: "Service", Scope: codegen.NewNameScope()}

		// types to test
		primitive = expr.Int

		simple     = root.UserType("Simple")
		required   = root.UserType("Required")
		defaultT   = root.UserType("Default")
		customtype = root.UserType("CustomTypes")

		simpleMap  = root.UserType("SimpleMap")
		nestedMap  = root.UserType("NestedMap")
		arrayMap   = root.UserType("ArrayMap")
		defaultMap = root.UserType("DefaultMap")

		simpleArray  = root.UserType("SimpleArray")
		nestedArray  = root.UserType("NestedArray")
		mapArray     = root.UserType("MapArray")
		typeArray    = root.UserType("TypeArray")
		defaultArray = root.UserType("DefaultArray")

		recursive   = root.UserType("Recursive")
		composite   = root.UserType("Composite")
		customField = root.UserType("CompositeWithCustomField")
		optional    = root.UserType("Optional")
		defaults    = root.UserType("WithDefaults")

		resultType = root.UserType("ResultType")
		rtCol      = root.UserType("ResultTypeCollection")

		simpleOneOf    = root.UserType("SimpleOneOf")
		embeddedOneOf  = root.UserType("EmbeddedOneOf")
		recursiveOneOf = root.UserType("RecursiveOneOf")

		pkgOverride = root.UserType("CompositePkgOverride")

		// attribute contexts used in test cases
		svcCtx = codegen.NewAttributeContext(false, false, true, "proto", sd.Scope)
		ptrCtx = pointerContext("proto", sd.Scope)
	)

	// gRPC does not support any
	obj := expr.AsObject(defaults)
	for _, nat := range *obj {
		if nat.Name == "any" {
			nat.Attribute.Type = expr.String
		}
		if nat.Name == "required_any" {
			nat.Attribute.Type = expr.String
		}
	}
	tc := map[string][]struct {
		Name    string
		Source  expr.DataType
		Target  expr.DataType
		ToProto bool
		Ctx     *codegen.AttributeContext
	}{
		// test cases to transform service type to protocol buffer type
		"to-protobuf-type": {
			{"primitive-to-primitive", primitive, primitive, true, svcCtx},
			{"simple-to-simple", simple, simple, true, svcCtx},
			{"simple-to-required", simple, required, true, svcCtx},
			{"required-to-simple", required, simple, true, svcCtx},
			{"simple-to-default", simple, defaultT, true, svcCtx},
			{"default-to-simple", defaultT, simple, true, svcCtx},
			{"required-ptr-to-simple", required, simple, true, ptrCtx},
			{"simple-to-customtype", customtype, simple, true, svcCtx},
			{"customtype-to-customtype", customtype, customtype, true, svcCtx},

			// maps
			{"map-to-map", simpleMap, simpleMap, true, svcCtx},
			{"nested-map-to-nested-map", nestedMap, nestedMap, true, svcCtx},
			{"array-map-to-array-map", arrayMap, arrayMap, true, svcCtx},
			{"default-map-to-default-map", defaultMap, defaultMap, true, svcCtx},

			// arrays
			{"array-to-array", simpleArray, simpleArray, true, svcCtx},
			{"nested-array-to-nested-array", nestedArray, nestedArray, true, svcCtx},
			{"type-array-to-type-array", typeArray, typeArray, true, svcCtx},
			{"map-array-to-map-array", mapArray, mapArray, true, svcCtx},
			{"default-array-to-default-array", defaultArray, defaultArray, true, svcCtx},

			{"recursive-to-recursive", recursive, recursive, true, svcCtx},
			{"composite-to-custom-field", composite, customField, true, svcCtx},
			{"custom-field-to-composite", customField, composite, true, svcCtx},
			{"result-type-to-result-type", resultType, resultType, true, svcCtx},
			{"result-type-collection-to-result-type-collection", rtCol, rtCol, true, svcCtx},
			{"optional-to-optional", optional, optional, true, svcCtx},
			{"defaults-to-defaults", defaults, defaults, true, svcCtx},

			// oneofs
			{"oneof-to-oneof", simpleOneOf, simpleOneOf, true, svcCtx},
			{"embedded-oneof-to-embedded-oneof", embeddedOneOf, embeddedOneOf, true, svcCtx},
			{"recursive-oneof-to-recursive-oneof", recursiveOneOf, recursiveOneOf, true, svcCtx},

			// package override
			{"pkg-override-to-pkg-override", pkgOverride, pkgOverride, true, svcCtx},
		},

		// test cases to transform protocol buffer type to service type
		"to-service-type": {
			{"primitive-to-primitive", primitive, primitive, false, svcCtx},
			{"simple-to-simple", simple, simple, false, svcCtx},
			{"simple-to-required", simple, required, false, svcCtx},
			{"required-to-simple", required, simple, false, svcCtx},
			{"simple-to-default", simple, defaultT, false, svcCtx},
			{"default-to-simple", defaultT, simple, false, svcCtx},
			{"simple-to-required-ptr", simple, required, false, ptrCtx},
			{"simple-to-customtype", simple, customtype, false, svcCtx},
			{"customtype-to-customtype", customtype, customtype, false, svcCtx},

			// maps
			{"map-to-map", simpleMap, simpleMap, false, svcCtx},
			{"nested-map-to-nested-map", nestedMap, nestedMap, false, svcCtx},
			{"array-map-to-array-map", arrayMap, arrayMap, false, svcCtx},
			{"default-map-to-default-map", defaultMap, defaultMap, false, svcCtx},

			// arrays
			{"array-to-array", simpleArray, simpleArray, false, svcCtx},
			{"nested-array-to-nested-array", nestedArray, nestedArray, false, svcCtx},
			{"type-array-to-type-array", typeArray, typeArray, false, svcCtx},
			{"map-array-to-map-array", mapArray, mapArray, false, svcCtx},
			{"default-array-to-default-array", defaultArray, defaultArray, false, svcCtx},

			{"recursive-to-recursive", recursive, recursive, false, svcCtx},
			{"composite-to-custom-field", composite, customField, false, svcCtx},
			{"custom-field-to-composite", customField, composite, false, svcCtx},
			{"result-type-to-result-type", resultType, resultType, false, svcCtx},
			{"result-type-collection-to-result-type-collection", rtCol, rtCol, false, svcCtx},
			{"optional-to-optional", optional, optional, false, svcCtx},
			{"defaults-to-defaults", defaults, defaults, false, svcCtx},

			// oneofs
			{"oneof-to-oneof", simpleOneOf, simpleOneOf, false, svcCtx},
			{"embedded-oneof-to-embedded-oneof", embeddedOneOf, embeddedOneOf, false, svcCtx},
			{"recursive-oneof-to-recursive-oneof", recursiveOneOf, recursiveOneOf, false, svcCtx},

			// package override
			{"pkg-override-to-pkg-override", pkgOverride, pkgOverride, false, svcCtx},
		},
	}
	for _, name := range []string{"to-protobuf-type", "to-service-type"} {
		cases := tc[name]
		t.Run(name, func(t *testing.T) {
			for _, c := range cases {
				t.Run(c.Name, func(t *testing.T) {
					source := &expr.AttributeExpr{Type: c.Source}
					target := &expr.AttributeExpr{Type: c.Target}
					srcCtx := c.Ctx
					tgtCtx := c.Ctx
					if c.ToProto {
						target = makeProtoBufMessage(
							expr.DupAtt(target),
							target.Type.Name(),
							testGRPCMessageExampleIdentity(name+"/"+c.Name+"/target"),
						)
						freezeProtoBufTransformMessages(t, sd, target)
						tgtCtx = protoBufTypeContext("proto", sd)
					} else {
						source = makeProtoBufMessage(
							expr.DupAtt(source),
							source.Type.Name(),
							testGRPCMessageExampleIdentity(name+"/"+c.Name+"/source"),
						)
						freezeProtoBufTransformMessages(t, sd, source)
						srcCtx = protoBufTypeContext("proto", sd)
					}
					code, _, err := protoBufTransform(source, target, srcCtx, tgtCtx, c.ToProto, true)
					require.NoError(t, err)
					code = codegen.FormatTestCode(t, "package foo\nfunc transform(){\n"+code+"}")
					testutil.AssertGo(t, "testdata/golden/protobuf_type_encode_"+name+"_"+c.Name+".go.golden", code)
				})
			}
		})
	}
}

func TestProtoBufTransformAnyType(t *testing.T) {
	var (
		sd     = &ServiceData{Name: "Service", Scope: codegen.NewNameScope()}
		svcCtx = codegen.NewAttributeContext(false, false, true, "", sd.Scope)
	)
	sd.protobuf = newProtobufPackageCatalog("")
	sd.protobuf.plan = &protobufServicePlan{
		catalog:  sd.protobuf,
		fields:   make(map[*expr.AttributeExpr]protocNameKey),
		wrappers: make(map[*expr.AttributeExpr]protocNameKey),
		oneofs:   make(map[*expr.AttributeExpr]protocNameKey),
	}
	pbCtx := protoBufTypeContext("", sd)

	cases := []struct {
		Name    string
		ToProto bool
		NewVar  bool
		Ctx     *codegen.AttributeContext
	}{
		{"any-to-proto-new-var", true, true, svcCtx},
		{"proto-to-any-new-var", false, true, svcCtx},
		{"any-to-proto-assign-var", true, false, svcCtx},
		{"proto-to-any-assign-var", false, false, svcCtx},
	}

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			source := &expr.AttributeExpr{Type: expr.Any}
			target := &expr.AttributeExpr{Type: expr.Any}
			srcCtx := c.Ctx
			tgtCtx := c.Ctx
			if c.ToProto {
				tgtCtx = pbCtx
			} else {
				srcCtx = pbCtx
			}
			code, _, err := protoBufTransform(source, target, srcCtx, tgtCtx, c.ToProto, c.NewVar)
			require.NoError(t, err)
			t.Logf("Generated code: %s", code)

			// Check if transformation contains Any type conversion logic
			if c.ToProto {
				require.Contains(t, code, "func() *structpb.Value", "To proto conversion should generate Value type conversion function")
			} else {
				require.Contains(t, code, "func() any", "From proto conversion should generate any type conversion function")
			}

			// Check the assignment operator used based on newVar parameter
			if c.NewVar {
				require.Contains(t, code, "target :=", "New variable should use := operator")
			} else {
				require.Contains(t, code, "target =", "Assignment should use = operator")
				require.NotContains(t, code, "target :=", "Assignment should not use := operator")
			}
		})
	}
}

// TestConvertPrimitiveFromProtoUsesFinalCustomTypeImportAlias verifies that a
// protobuf conversion casts to the package name written by the import header.
func TestConvertPrimitiveFromProtoUsesFinalCustomTypeImportAlias(t *testing.T) {
	const (
		packagePath = "generated.local/gen/grpc/values"
		customPath  = "example.com/custom/wire"
	)
	generation, err := codegen.NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	pkg, err := generation.ClaimPackage(packagePath)
	require.NoError(t, err)
	require.NoError(t, pkg.DeclareImport(codegen.NewImport("wire", customPath)))
	require.NoError(t, pkg.RequireImport(codegen.NewImport("wire", "example.com/fixed/wire")))
	require.NoError(t, generation.Freeze())
	require.Equal(t, "wire2", pkg.ImportName(customPath))

	target := &expr.AttributeExpr{
		Type: expr.Int,
		Meta: expr.MetaExpr{
			"struct:field:type": {"wire.Value", customPath, "wire"},
		},
	}
	targetContext := codegen.NewAttributeContext(false, false, true, "", pkg.Scope())
	attrs := &codegen.TransformAttrs{TargetCtx: targetContext}

	converted := convertPrimitiveFromProto(
		&expr.AttributeExpr{Type: expr.Int},
		target,
		false,
		false,
		"source",
		attrs,
	)
	require.Equal(t, "wire2.Value(source)", converted)
}

// TestProtoBufTransformNilableDefaults checks that absent protobuf bytes and
// Any fields use their service defaults without treating present empty or null
// values as absent.
func TestProtoBufTransformNilableDefaults(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		d.API("nilable-defaults", func() {})
		d.Type("NilableDefaults", func() {
			d.Field(1, "bytes", d.Bytes, func() {
				d.Default([]byte("fallback"))
			})
			d.Field(2, "value", d.Any, func() {
				d.Default("fallback")
			})
		})
	})
	defaults := root.UserType("NilableDefaults")
	source := makeProtoBufMessage(
		&expr.AttributeExpr{Type: defaults},
		"NilableDefaults",
		testGRPCMessageExampleIdentity("nilable-defaults/source"),
	)
	target := &expr.AttributeExpr{Type: defaults}
	sd := &ServiceData{Name: "Service", Scope: codegen.NewNameScope()}
	freezeProtoBufTransformMessages(t, sd, source)
	sourceCtx := protoBufTypeContext("proto", sd)
	targetCtx := codegen.NewAttributeContext(false, false, true, "service", sd.Scope)

	generated, _, err := protoBufTransform(source, target, sourceCtx, targetCtx, false, true)
	require.NoError(t, err)
	generated = codegen.FormatTestCode(t, "package foo\nfunc transform(){\n"+generated+"}")
	testutil.AssertGo(t, "testdata/golden/protobuf_type_encode_to-service-type_nilable-defaults.go.golden", generated)
}

// freezeProtoBufTransformMessages prepares the message names consumed by one
// standalone transformation test outside full service analysis.
func freezeProtoBufTransformMessages(t *testing.T, sd *ServiceData, attribute *expr.AttributeExpr) {
	sd.protobuf = newProtobufPackageCatalog("proto")
	require.NoError(t, sd.protobuf.collectMessage(attribute, protobufMessageSource{}))
	planTestProtobufCatalog(t, sd)
	sd.protobuf.freezeMessageNames()
}

func pointerContext(pkg string, scope *codegen.NameScope) *codegen.AttributeContext {
	return codegen.NewAttributeContext(true, false, true, pkg, scope)
}

// protoBufTransform writes code that copies source into target. One side is a
// service value and the other is a protobuf value. proto is true when the
// target is the protobuf value. newVar chooses between := and =.
func protoBufTransform(source, target *expr.AttributeExpr, sourceCtx, targetCtx *codegen.AttributeContext, proto, newVar bool) (string, []*codegen.TransformFunctionData, error) {
	prefix := "protobuf"
	if proto {
		original := target
		target = expr.DupAtt(target)
		targetCtx.Scope.(*protoBufScope).service.protobuf.plan.bindAttributeCopy(original, target)
		removeMeta(target)
		prefix = "svc"
	} else {
		original := source
		source = expr.DupAtt(source)
		sourceCtx.Scope.(*protoBufScope).service.protobuf.plan.bindAttributeCopy(original, source)
		removeMeta(source)
	}
	ta := &codegen.TransformAttrs{
		SourceCtx: sourceCtx,
		TargetCtx: targetCtx,
		Prefix:    prefix,
		Hooks:     protoHooks(proto),
	}
	return codegen.GoTransformWithAttrs(source, target, "source", "target", ta, newVar)
}

// protoHooks adapts the built-in rules for tests using the generic callback API.
func protoHooks(proto bool) *codegen.TransformHooks {
	rules := transformrules.Protobuf(proto)
	hooks := protoRenderingHooks(proto)
	hooks.UnwrapPair = func(source, target *expr.AttributeExpr) (*expr.AttributeExpr, *expr.AttributeExpr, *codegen.WrapDirective) {
		source, target, wrapper := rules.UnwrapPair(source, target)
		if wrapper.FieldName == "" {
			return source, target, nil
		}
		return source, target, &codegen.WrapDirective{
			WrapTarget: wrapper.Target != nil,
			Target:     wrapper.Target,
			FieldName:  wrapper.FieldName,
		}
	}
	hooks.FieldPairAttrs = rules.FieldPair
	hooks.PlanUnionHelpers = rules.PlanUnionHelpers
	hooks.SameHelperDefinition = rules.SameHelperDefinition
	return hooks
}
