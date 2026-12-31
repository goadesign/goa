// This file verifies protobuf wire shaping, naming, JSON options, wrappers,
// and recursion follow generated-package declaration ownership.
package codegen

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

func TestProtoNativeType(t *testing.T) {
	cases := []struct {
		Name     string
		DataType expr.DataType
		Expected string
	}{{
		"Boolean", expr.Boolean, "bool",
	}, {
		"Int", expr.Int, "sint32",
	}, {
		"Int32", expr.Int32, "sint32",
	}, {
		"Int64", expr.Int64, "sint64",
	}, {
		"UInt", expr.UInt, "uint32",
	}, {
		"UInt32", expr.UInt32, "uint32",
	}, {
		"UInt64", expr.UInt64, "uint64",
	}, {
		"Float32", expr.Float32, "float",
	}, {
		"Float64", expr.Float64, "double",
	}, {
		"String", expr.String, "string",
	}, {
		"Bytes", expr.Bytes, "bytes",
	}, {
		"Any", expr.Any, "google.protobuf.Value",
	}}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := protoNativeType(c.DataType)
			if got != c.Expected {
				t.Errorf("got %q, expected %q", got, c.Expected)
			}
		})
	}
}

func TestProtobufMapKeyValidationUsesEmittedMap(t *testing.T) {
	mapped := &expr.AttributeExpr{
		Type: &expr.Map{
			KeyType:  &expr.AttributeExpr{Type: expr.Float64},
			ElemType: &expr.AttributeExpr{Type: expr.String},
		},
		Meta: expr.MetaExpr{"struct:field:proto": {"google.protobuf.Struct", "google/protobuf/struct.proto",
			"Struct", "google.golang.org/protobuf/types/known/structpb"}},
	}
	message := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "values", Attribute: mapped},
	}}
	require.NoError(t, validateProtobufMapKeys(message, "request"))
	require.ErrorContains(t, validateProtobufMapKeys(mapped, "request"), `request has map key type "float64"`)
}

func TestProtoBufNativeGoTypeName(t *testing.T) {
	cases := []struct {
		Name     string
		DataType expr.DataType
		Expected string
	}{{
		"Boolean", expr.Boolean, "bool",
	}, {
		"Int", expr.Int, "int32",
	}, {
		"Int32", expr.Int32, "int32",
	}, {
		"Int64", expr.Int64, "int64",
	}, {
		"UInt", expr.UInt, "uint32",
	}, {
		"UInt32", expr.UInt32, "uint32",
	}, {
		"UInt64", expr.UInt64, "uint64",
	}, {
		"Float32", expr.Float32, "float32",
	}, {
		"Float64", expr.Float64, "float64",
	}, {
		"String", expr.String, "string",
	}, {
		"Bytes", expr.Bytes, "[]byte",
	}, {
		"Any", expr.Any, "*structpb.Value",
	}}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := protoBufNativeGoTypeName(c.DataType)
			if got != c.Expected {
				t.Errorf("got %q, expected %q", got, c.Expected)
			}
		})
	}
}

// TestProtoBufTypeContextPreservesPrimitivePresence checks that protobuf Go
// values always retain scalar presence and never apply service defaults.
func TestProtoBufTypeContextPreservesPrimitivePresence(t *testing.T) {
	sd := &ServiceData{Scope: codegen.NewNameScope()}
	ctx := protoBufTypeContext("proto", sd)
	require.True(t, ctx.Pointer)
	require.False(t, ctx.IgnoreRequired)
	require.True(t, ctx.IgnoreRequiredCollections)
	require.True(t, ctx.Dup().LayoutPolicy().IgnoreRequiredCollections)
	require.False(t, ctx.UseDefault)
}

func TestHasAnyType(t *testing.T) {
	cases := []struct {
		Name     string
		Attr     *expr.AttributeExpr
		Expected bool
	}{{
		"NoAnyType", &expr.AttributeExpr{Type: expr.String}, false,
	}, {
		"DirectAnyType", &expr.AttributeExpr{Type: expr.Any}, true,
	}, {
		"ArrayWithAnyType", &expr.AttributeExpr{
			Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.Any}},
		}, true,
	}, {
		"MapWithAnyKeyType", &expr.AttributeExpr{
			Type: &expr.Map{
				KeyType:  &expr.AttributeExpr{Type: expr.Any},
				ElemType: &expr.AttributeExpr{Type: expr.String},
			},
		}, true,
	}, {
		"MapWithAnyElemType", &expr.AttributeExpr{
			Type: &expr.Map{
				KeyType:  &expr.AttributeExpr{Type: expr.String},
				ElemType: &expr.AttributeExpr{Type: expr.Any},
			},
		}, true,
	}, {
		"ObjectWithAnyField", &expr.AttributeExpr{
			Type: &expr.Object{
				&expr.NamedAttributeExpr{
					Name:      "field",
					Attribute: &expr.AttributeExpr{Type: expr.Any},
				},
			},
		}, true,
	}}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := hasAnyType(c.Attr)
			if got != c.Expected {
				t.Errorf("got %t, expected %t", got, c.Expected)
			}
		})
	}
}

// TestHasAnyTypeStopsAtRecursiveTypes checks that a cycle does not hide an Any
// field elsewhere in the same type.
func TestHasAnyTypeStopsAtRecursiveTypes(t *testing.T) {
	recursive := &expr.UserTypeExpr{TypeName: "Recursive", UID: "recursive"}
	recursive.AttributeExpr = &expr.AttributeExpr{Type: &expr.Object{
		&expr.NamedAttributeExpr{
			Name:      "next",
			Attribute: &expr.AttributeExpr{Type: recursive},
		},
		&expr.NamedAttributeExpr{
			Name:      "data",
			Attribute: &expr.AttributeExpr{Type: expr.Any},
		},
	}}
	require.True(t, hasAnyType(recursive.Attribute()))

	object := expr.AsObject(recursive.Attribute().Type)
	*object = (*object)[:1]
	require.False(t, hasAnyType(recursive.Attribute()))
}

func TestProtoBufMessageDefJSONNameOption(t *testing.T) {
	attr := &expr.AttributeExpr{
		Type: &expr.Object{
			&expr.NamedAttributeExpr{
				Name: "value",
				Attribute: &expr.AttributeExpr{
					Type: expr.String,
					Meta: expr.MetaExpr{
						"rpc:tag":        []string{"1"},
						"proto:tag:json": []string{"customValue"},
					},
				},
			},
		},
	}
	sd := &ServiceData{Scope: codegen.NewNameScope()}
	def := protoBufMessageDef(attr, sd)
	if !strings.Contains(def, `json_name = "customValue"`) {
		t.Fatalf("expected json_name option, got %q", def)
	}
}

func TestProtoBufMessageDefJSONNameOptionOneOf(t *testing.T) {
	attr := &expr.AttributeExpr{
		Type: &expr.Union{
			TypeName: "Animal",
			Values: []*expr.NamedAttributeExpr{
				{
					Name: "Cat",
					Attribute: &expr.AttributeExpr{
						Type: expr.String,
						Meta: expr.MetaExpr{
							"rpc:tag":        []string{"1"},
							"proto:tag:json": []string{"cat"},
						},
					},
				},
			},
		},
	}
	sd := &ServiceData{Scope: codegen.NewNameScope()}
	def := protoBufMessageDef(attr, sd)
	if !strings.Contains(def, `json_name = "cat"`) {
		t.Fatalf("expected json_name option in oneof, got %q", def)
	}
}

func TestProtoBufMessageDefReservations(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		dsl.Type("Activation", func() {
			dsl.Meta("rpc:reserved:number", "20", "3", "15")
			dsl.Meta("rpc:reserved:name", "linked_control_point_id", "deployment_id")
			dsl.Field(1, "id", dsl.String)
		})
	})
	activation := root.UserType("Activation")
	sd := &ServiceData{Scope: codegen.NewNameScope()}
	def := protoBufMessageDef(activation.Attribute(), sd)
	require.Contains(t, def, "reserved 3, 15, 20;")
	require.Contains(t, def, `reserved "deployment_id", "linked_control_point_id";`)

	proto := "syntax = \"proto3\";\npackage test;\noption go_package = \"example.com/test;test\";\nmessage Activation" + def
	fpath := codegen.CreateTempFile(t, proto)
	require.NoError(t, protoc(defaultProtocCmd, fpath))
}

func TestMakeProtoBufMessageMarksWrappers(t *testing.T) {
	cases := []struct {
		Name string
		Type func() expr.DataType
		// ElemWrapped indicates that the wrapped field is an array whose
		// element is itself a synthesized wrapper message.
		ElemWrapped bool
		// FieldKind is the expected kind of the attribute wrapped by the
		// top-level message.
		FieldKind expr.Kind
	}{{
		Name:      "primitive",
		Type:      func() expr.DataType { return expr.Int },
		FieldKind: expr.IntKind,
	}, {
		Name: "array",
		Type: func() expr.DataType {
			return &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.Int}}
		},
		FieldKind: expr.ArrayKind,
	}, {
		Name: "map",
		Type: func() expr.DataType {
			return &expr.Map{
				KeyType:  &expr.AttributeExpr{Type: expr.String},
				ElemType: &expr.AttributeExpr{Type: expr.Int},
			}
		},
		FieldKind: expr.MapKind,
	}, {
		Name: "array-of-array",
		Type: func() expr.DataType {
			return &expr.Array{ElemType: &expr.AttributeExpr{
				Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.Int}},
			}}
		},
		ElemWrapped: true,
		FieldKind:   expr.ArrayKind,
	}}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			att := makeProtoBufMessage(
				&expr.AttributeExpr{Type: c.Type()},
				"Message",
				testGRPCMessageExampleIdentity(c.Name),
			)
			require.True(t, transformrules.IsProtobufWrapper(att), "expected message to be marked as a wrapper")
			field := transformrules.UnwrapProtobuf(att)
			assert.Equal(t, c.FieldKind, field.Type.Kind(), "unexpected wrapped field kind")
			if c.ElemWrapped {
				elem := expr.AsArray(field.Type).ElemType
				require.True(t, transformrules.IsProtobufWrapper(elem), "expected nested array element to be marked as a wrapper")
				inner := transformrules.UnwrapProtobuf(elem)
				assert.Equal(t, expr.ArrayKind, inner.Type.Kind(), "unexpected nested wrapped field kind")
			}
		})
	}
}

func TestMakeProtoBufMessageNamedCollectionsOwnWrapperBodies(t *testing.T) {
	cases := []struct {
		name string
		typ  expr.DataType
	}{
		{"array", &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}},
		{"map", &expr.Map{KeyType: &expr.AttributeExpr{Type: expr.String}, ElemType: &expr.AttributeExpr{Type: expr.Int}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			minimum := 1
			collection := &expr.UserTypeExpr{
				TypeName: "Collection",
				UID:      "collection",
				AttributeExpr: &expr.AttributeExpr{
					Type:        test.typ,
					Description: "Selected collection values.",
					Meta:        expr.MetaExpr{"struct:name:proto": {"SelectedValues"}},
					Validation:  &expr.ValidationExpr{MinLength: &minimum},
				},
			}
			message := makeProtoBufMessage(&expr.AttributeExpr{Type: &expr.Object{
				{Name: "values", Attribute: &expr.AttributeExpr{Type: collection}},
			}}, "Request", testGRPCMessageExampleIdentity("named-collection-body"))
			values := expr.AsObject(message.Type).Attribute("values")
			named := values.Type.(expr.UserType)
			require.Same(t, collection, named.Origin())
			body, ok := named.Attribute().Type.(*expr.Object)
			require.True(t, ok, "the named collection must own its object body directly")
			require.Len(t, *body, 1)
			require.Equal(t, collection.Description, named.Attribute().Description)
			require.Equal(t, []string{"SelectedValues"}, named.Attribute().Meta["struct:name:proto"])
			require.Equal(t, []string{wrappedField}, named.Attribute().Meta[wrappedAttrMeta])
			require.Nil(t, named.Attribute().Validation)
			field := body.Attribute(wrappedField)
			require.Equal(t, test.typ.Kind(), field.Type.Kind())
			require.Equal(t, &minimum, field.Validation.MinLength)
			require.Equal(t, []string{"1"}, field.Meta["rpc:tag"])
			require.Equal(t, test.typ.Kind(), collection.Type.Kind(), "the service type must remain a collection")
		})
	}
}

func TestMakeProtoBufMessageDistinguishesEqualUIDOrigins(t *testing.T) {
	first := protobufArrayTraversalType("First", "shared")
	second := protobufArrayTraversalType("Second", "shared")
	body := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "first", Attribute: &expr.AttributeExpr{Type: first}},
		{Name: "second", Attribute: &expr.AttributeExpr{Type: second}},
	}}

	message := makeProtoBufMessage(body, "Request", testGRPCMessageExampleIdentity("equal-UID-origins"))
	object := expr.AsObject(message.Type.(expr.UserType).Attribute().Type)
	wireFirst := object.Attribute("first").Type.(expr.UserType)
	wireSecond := object.Attribute("second").Type.(expr.UserType)
	require.True(t, transformrules.IsProtobufWrapper(&expr.AttributeExpr{Type: wireFirst}))
	require.True(t, transformrules.IsProtobufWrapper(&expr.AttributeExpr{Type: wireSecond}))
}

func TestMakeProtoBufMessageDistinguishesNormalizedMethodNames(t *testing.T) {
	service := &expr.ServiceExpr{Name: "Values"}
	dashedMethod := &expr.MethodExpr{Name: "foo-bar", Service: service}
	underscoreMethod := &expr.MethodExpr{Name: "foo_bar", Service: service}
	dashedOwner := expr.GRPCRequestMessageExampleIdentity(dashedMethod)
	underscoreOwner := expr.GRPCRequestMessageExampleIdentity(underscoreMethod)
	dashed := makeProtoBufMessage(
		&expr.AttributeExpr{Type: &expr.Object{
			{Name: "dashed", Attribute: &expr.AttributeExpr{Type: expr.String}},
		}},
		"FooBarRequest",
		dashedOwner,
	)
	underscore := makeProtoBufMessage(
		&expr.AttributeExpr{Type: &expr.Object{
			{Name: "underscore", Attribute: &expr.AttributeExpr{Type: expr.String}},
		}},
		"FooBarRequest",
		underscoreOwner,
	)
	require.NotEqual(t, dashed.Type.(expr.UserType).ID(), underscore.Type.(expr.UserType).ID())

	cases := []struct {
		name        string
		first       *expr.AttributeExpr
		firstOwner  expr.ExampleIdentity
		firstField  string
		second      *expr.AttributeExpr
		secondOwner expr.ExampleIdentity
		secondField string
	}{
		{
			name:        "dashed then underscore",
			first:       dashed,
			firstOwner:  dashedOwner,
			firstField:  "dashed",
			second:      underscore,
			secondOwner: underscoreOwner,
			secondField: "underscore",
		},
		{
			name:        "underscore then dashed",
			first:       underscore,
			firstOwner:  underscoreOwner,
			firstField:  "underscore",
			second:      dashed,
			secondOwner: dashedOwner,
			secondField: "dashed",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			generator := expr.NewExampleGenerator(expr.NewFakerRandomizerFactory("test"))
			first := test.first.Example(generator.At(test.firstOwner)).(map[string]any)
			second := test.second.Example(generator.At(test.secondOwner)).(map[string]any)

			require.Contains(t, first, test.firstField)
			require.NotContains(t, first, test.secondField)
			require.Contains(t, second, test.secondField)
			require.NotContains(t, second, test.firstField)
		})
	}
}

func TestMakeProtoBufMessageSharesAuthoredCollectionWrapperIdentity(t *testing.T) {
	arrayAlias := &expr.UserTypeExpr{
		TypeName: "Strings",
		UID:      "strings",
		AttributeExpr: &expr.AttributeExpr{Type: &expr.Array{
			ElemType: &expr.AttributeExpr{Type: expr.String},
		}},
	}
	mapAlias := &expr.UserTypeExpr{
		TypeName: "Labels",
		UID:      "labels",
		AttributeExpr: &expr.AttributeExpr{Type: &expr.Map{
			KeyType:  &expr.AttributeExpr{Type: expr.String},
			ElemType: &expr.AttributeExpr{Type: expr.Int},
		}},
	}
	owner := testGRPCMessageExampleIdentity("shared-collection-aliases")
	build := func(fields []string) *expr.AttributeExpr {
		attributes := make(expr.Object, len(fields))
		for index, name := range fields {
			typ := expr.UserType(arrayAlias)
			if name == "map_a" || name == "map_b" {
				typ = mapAlias
			}
			attributes[index] = &expr.NamedAttributeExpr{
				Name:      name,
				Attribute: &expr.AttributeExpr{Type: typ},
			}
		}
		return makeProtoBufMessage(
			&expr.AttributeExpr{Type: &attributes},
			"SharedCollectionsRequest",
			owner,
		)
	}
	forward := build([]string{"array_a", "map_a", "array_b", "map_b"})
	reverse := build([]string{"map_b", "array_b", "map_a", "array_a"})
	example := func(message *expr.AttributeExpr) map[string]any {
		generator := expr.NewExampleGenerator(expr.NewFakerRandomizerFactory("test"))
		return message.Example(generator.At(owner)).(map[string]any)
	}

	forwardExample := example(forward)
	reverseExample := example(reverse)
	require.Equal(t, forwardExample, reverseExample)
	require.Equal(t, forwardExample["array_a"], forwardExample["array_b"])
	require.Equal(t, forwardExample["map_a"], forwardExample["map_b"])
}

// protobufArrayTraversalType builds an authored array declaration that protobuf
// conversion must wrap in a message.
func protobufArrayTraversalType(name, uid string) *expr.UserTypeExpr {
	return &expr.UserTypeExpr{
		AttributeExpr: &expr.AttributeExpr{Type: &expr.Array{
			ElemType: &expr.AttributeExpr{Type: expr.String},
		}},
		TypeName: name,
		UID:      uid,
	}
}

func TestUnwrapAttrPanicsOnNonWrapper(t *testing.T) {
	cases := []struct {
		Name string
		Att  *expr.AttributeExpr
	}{{
		Name: "primitive",
		Att:  &expr.AttributeExpr{Type: expr.Int},
	}, {
		Name: "object",
		Att: &expr.AttributeExpr{Type: &expr.Object{
			{Name: "id", Attribute: &expr.AttributeExpr{Type: expr.Int}},
		}},
	}, {
		// A user type with an attribute literally named "field" but no
		// marker: only the marker set at wrapping time identifies wrappers.
		Name: "unmarked user type with field attribute",
		Att: &expr.AttributeExpr{Type: &expr.UserTypeExpr{
			TypeName: "NotAWrapper",
			AttributeExpr: &expr.AttributeExpr{Type: &expr.Object{
				{Name: "field", Attribute: &expr.AttributeExpr{Type: expr.Int}},
			}},
		}},
	}}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			assert.False(t, transformrules.IsProtobufWrapper(c.Att))
			require.Panics(t, func() { transformrules.UnwrapProtobuf(c.Att) })
		})
	}
}
