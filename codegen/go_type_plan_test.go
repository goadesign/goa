// This file verifies that Go type planning retains every expression-derived
// layout decision before generated package names freeze.
package codegen

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/expr"
)

// TestGoTypePlanRetainsNestedOwners verifies that a binding changes the owner
// inherited by declarations nested beneath the bound occurrence.
func TestGoTypePlanRetainsNestedOwners(t *testing.T) {
	const (
		rootOwner  = "generated.local/gen/service"
		unionOwner = "generated.local/gen/unions"
	)
	generation, err := NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	branch := goTypeTestUserType("ChoiceText", expr.String)
	union := &expr.Union{
		TypeName: "Choice",
		Values: []*expr.NamedAttributeExpr{
			{Name: "text", Attribute: &expr.AttributeExpr{Type: branch}},
		},
	}
	attribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "choice", Attribute: &expr.AttributeExpr{Type: union}},
	}}
	unionDeclaration := declareGoTypeTestUnion(t, generation, unionOwner, union)
	branchDeclaration := declareGoTypeTestUserType(t, generation, unionOwner, branch)
	binder := func(request GoTypeBindingRequest) (GoTypeBinding, error) {
		switch request.Attribute.Type {
		case union:
			require.Equal(t, rootOwner, request.InheritedOwner)
			return GoTypeBinding{Owner: unionOwner, Union: unionDeclaration}, nil
		case branch:
			require.Equal(t, unionOwner, request.InheritedOwner)
			return GoTypeBinding{Owner: request.InheritedOwner, Type: branchDeclaration}, nil
		default:
			return GoTypeBinding{}, fmt.Errorf("unexpected binding for %T", request.Attribute.Type)
		}
	}

	plan, err := PlanGoType(attribute, GoTypePlanOptions{
		Owner:  rootOwner,
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
		Bind:   binder,
	})
	require.NoError(t, err)
	choice := plan.Fields()[0]
	require.Equal(t, GoUnion, choice.Kind())
	require.Equal(t, unionOwner, choice.Owner())
	require.Same(t, unionDeclaration, choice.UnionDeclaration())
	require.Len(t, choice.Branches(), 1)
	require.Equal(t, unionOwner, choice.Branches()[0].Owner())
	require.Same(t, branchDeclaration, choice.Branches()[0].TypeDeclaration())
	require.Equal(t, []GoTypeImport{{Path: unionOwner}}, plan.ImportPreferences())

	require.NoError(t, generation.Freeze())
	formatter := plan.Link(rootOwner, goTypeTestQualifier)
	require.Equal(t, "struct {\n\tChoice unions.Choice\n}", formatter.Def())
	require.Equal(t, "unions", formatter.Enter(choice).Package())
}

// TestGoTypePlanUnionReferenceOwnsOnlyItsDeclarationImport verifies that a
// file referring to a named union does not import packages used only by the
// separate file that defines the union branches.
func TestGoTypePlanUnionReferenceOwnsOnlyItsDeclarationImport(t *testing.T) {
	const (
		outputOwner = "generated.local/gen/service"
		unionOwner  = "generated.local/gen/unions"
		branchOwner = "example.com/branch"
	)
	generation, err := NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	union := &expr.Union{
		TypeName: "Choice",
		Values: []*expr.NamedAttributeExpr{
			{Name: "value", Attribute: &expr.AttributeExpr{
				Type: expr.String,
				Meta: expr.MetaExpr{
					"struct:field:type": {"branch.Value", branchOwner, "branch"},
				},
			}},
		},
	}
	declaration := declareGoTypeTestUnion(t, generation, unionOwner, union)
	plan, err := PlanGoType(&expr.AttributeExpr{Type: union}, GoTypePlanOptions{
		Owner:  outputOwner,
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
		Bind: goTypeTestBinder(map[expr.DataType]GoTypeBinding{
			union: {Owner: unionOwner, Union: declaration},
		}),
	})
	require.NoError(t, err)
	require.Equal(t, []GoTypeImport{{Path: unionOwner}}, plan.ImportPreferences())

	require.NoError(t, generation.Freeze())
	linked := plan.Link(outputOwner, func(importPath string) string {
		require.Equal(t, unionOwner, importPath)
		return "unions"
	})
	require.Equal(t, "unions.Choice", linked.Name())
	require.Equal(t, []GoTypeImport{{Name: "unions", Path: unionOwner}}, linked.Imports())
}

// TestGoTypePlanRetainsFieldMetadata verifies field names, comments, tags, and
// custom primitive import identity are copied during planning.
func TestGoTypePlanRetainsFieldMetadata(t *testing.T) {
	field := &expr.AttributeExpr{
		Type:        expr.String,
		Description: "stored payload bytes",
		Meta: expr.MetaExpr{
			"struct:field:name":    {"PayloadID"},
			"struct:field:type":    {"json.RawMessage", "encoding/json", "json"},
			"struct:tag:json:name": {"payload_id"},
			"struct:tag:xml":       {"payload"},
		},
	}
	attribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "payload", Attribute: field},
	}}

	plan, err := PlanGoType(attribute, GoTypePlanOptions{
		Owner:  "generated.local/gen/service",
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
	})
	require.NoError(t, err)
	plannedField := plan.Fields()[0]
	require.Equal(t, "PayloadID", plannedField.FieldName(true))
	require.Equal(t, "payloadID", plannedField.FieldName(false))
	require.Equal(t, "stored payload bytes", plannedField.Description())
	require.Equal(t, " `json:\"payload_id,omitempty\" xml:\"payload\"`", plannedField.Tag())
	goImport, ok := plannedField.Import()
	require.True(t, ok)
	require.Equal(t, GoTypeImport{Name: "json", Path: "encoding/json"}, goImport)
	require.Equal(t, []GoTypeImport{{Name: "json", Path: "encoding/json"}}, plan.ImportPreferences())

	formatter := plan.Link("generated.local/gen/service", func(importPath string) string {
		require.Equal(t, "encoding/json", importPath)
		return "json2"
	})
	require.Equal(t, "PayloadID", formatter.Enter(plannedField).Field(true))
	require.Equal(t, "struct {\n\t// stored payload bytes\n\tPayloadID *json2.RawMessage `json:\"payload_id,omitempty\" xml:\"payload\"`\n}", formatter.Def())
}

// TestGoTypePlanRebindsCustomTypeQualifier verifies that linking changes only
// the imported package identifier and preserves the complete authored Go type.
func TestGoTypePlanRebindsCustomTypeQualifier(t *testing.T) {
	const importPath = "example.com/wire"
	tests := []struct {
		name   string
		custom string
		want   string
	}{
		{name: "pointer", custom: "*wire.Value", want: "*wire2.Value"},
		{name: "slice", custom: "[]wire.Value", want: "[]wire2.Value"},
		{name: "nested pointer slice", custom: "[]*wire.Value", want: "[]*wire2.Value"},
		{name: "map", custom: "map[wire.Key]wire.Value", want: "map[wire2.Key]wire2.Value"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			attribute := &expr.AttributeExpr{
				Type: expr.String,
				Meta: expr.MetaExpr{
					"struct:field:type": {test.custom, importPath, "wire"},
				},
			}
			plan, err := PlanGoType(attribute, GoTypePlanOptions{
				Owner:  "generated.local/gen/service",
				Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
			})
			require.NoError(t, err)

			linked := plan.Link("generated.local/gen/service", func(path string) string {
				require.Equal(t, importPath, path)
				return "wire2"
			})
			require.Equal(t, test.want, linked.Name())
			require.Equal(t, "wire2", linked.Package())
		})
	}
}

func TestLinkedGoTypePackageIgnoresInheritedOwnerForBuiltInType(t *testing.T) {
	plan, err := PlanGoType(&expr.AttributeExpr{Type: expr.String}, GoTypePlanOptions{
		Owner:  "generated.local/gen/http",
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
	})
	require.NoError(t, err)
	linked := plan.Link("generated.local/gen/service", func(string) string {
		panic("built-in type must not request a package name")
	})

	require.Empty(t, linked.Package())
}

// TestGoTypePlanRetainsServiceErrorImport verifies that the built-in service
// error type uses the frozen alias selected for Goa's runtime package.
func TestGoTypePlanRetainsServiceErrorImport(t *testing.T) {
	const (
		owner   = "generated.local/gen/service"
		goaPath = "goa.design/goa/v3/pkg"
	)
	plan, err := PlanGoType(&expr.AttributeExpr{Type: expr.ErrorResult}, GoTypePlanOptions{
		Owner:  owner,
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
	})
	require.NoError(t, err)
	require.Equal(t, []GoTypeImport{{Name: "goa", Path: goaPath}}, plan.ImportPreferences())

	generation, err := NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	pkg, err := generation.ClaimPackage(owner)
	require.NoError(t, err)
	require.NoError(t, pkg.RequireImport(NewImport("goa", "example.com/fixed/goa")))
	for _, preference := range plan.ImportPreferences() {
		require.NoError(t, pkg.DeclareImport(NewImport(preference.Name, preference.Path)))
	}
	require.NoError(t, generation.Freeze())
	require.Equal(t, "goa2", pkg.ImportName(goaPath))

	linked := plan.Link(owner, pkg.ImportName)
	require.Equal(t, "goa2.ServiceError", linked.Name())
	require.Equal(t, "*goa2.ServiceError", linked.Ref())
	require.Equal(t, "goa2", linked.Package())
	require.Equal(t, []GoTypeImport{{Name: "goa2", Path: goaPath}}, linked.Imports())
}

// TestGoTypePlanRetainsPointerAndDefaultPolicy verifies field indirection is a
// planning decision rather than a formatting-time expression query.
func TestGoTypePlanRetainsPointerAndDefaultPolicy(t *testing.T) {
	withDefault := &expr.AttributeExpr{Type: expr.String, DefaultValue: "ready"}
	attribute := &expr.AttributeExpr{
		Type: &expr.Object{
			{Name: "required", Attribute: &expr.AttributeExpr{Type: expr.String}},
			{Name: "optional", Attribute: &expr.AttributeExpr{Type: expr.Int}},
			{Name: "defaulted", Attribute: withDefault},
			{Name: "bytes", Attribute: &expr.AttributeExpr{Type: expr.Bytes}},
			{Name: "nested", Attribute: &expr.AttributeExpr{Type: &expr.Object{}}},
		},
		Validation: &expr.ValidationExpr{Required: []string{"required"}},
	}

	tests := []struct {
		name    string
		pointer bool
		want    []bool
		def     string
	}{
		{
			name: "Goa service policy",
			want: []bool{false, true, false, false, true},
			def:  "struct {\n\tRequired string\n\tOptional *int\n\tDefaulted string\n\tBytes []byte\n\tNested *struct {\n}\n}",
		},
		{
			name:    "forced primitive pointers",
			pointer: true,
			want:    []bool{true, true, true, false, true},
			def:     "struct {\n\tRequired *string\n\tOptional *int\n\tDefaulted *string\n\tBytes []byte\n\tNested *struct {\n}\n}",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy := GoLayoutPolicy{
				Pointer:        test.pointer,
				IgnoreRequired: true,
				UseDefault:     true,
				UnionPointer:   true,
				SumType:        true,
			}
			plan, err := PlanGoType(attribute, GoTypePlanOptions{
				Owner:  "generated.local/gen/service",
				Policy: policy,
			})
			require.NoError(t, err)
			require.Equal(t, policy, plan.Policy())
			fields := plan.Fields()
			for index, want := range test.want {
				require.Equal(t, want, fields[index].IsPointer(), fields[index].FieldName(true))
			}
			require.Equal(t, test.def, plan.Link(plan.Owner(), goTypeTestQualifier).Def())
		})
	}
}

// TestGoTypePlanReportsReferencePointers verifies that callers can use the
// planned pointer choice without parsing a formatted Go type.
func TestGoTypePlanReportsReferencePointers(t *testing.T) {
	const owner = "example.com/gen/service"
	generation, err := NewGeneration("example.com/gen", nil)
	require.NoError(t, err)
	object := goTypeTestUserType("Message", &expr.Object{})
	alias := goTypeTestUserType("Label", expr.String)
	union := &expr.Union{
		TypeName: "Choice",
		Values: []*expr.NamedAttributeExpr{
			{Name: "label", Attribute: &expr.AttributeExpr{Type: expr.String}},
		},
	}
	binder := goTypeTestBinder(map[expr.DataType]GoTypeBinding{
		object: {Owner: owner, Type: declareGoTypeTestUserType(t, generation, owner, object)},
		alias:  {Owner: owner, Type: declareGoTypeTestUserType(t, generation, owner, alias)},
		union:  {Owner: owner, Union: declareGoTypeTestUnion(t, generation, owner, union)},
	})
	tests := []struct {
		name      string
		attribute *expr.AttributeExpr
		pointer   bool
	}{
		{
			name:      "object",
			attribute: &expr.AttributeExpr{Type: object},
			pointer:   true,
		},
		{
			name:      "anonymous object",
			attribute: &expr.AttributeExpr{Type: &expr.Object{}},
			pointer:   false,
		},
		{
			name:      "union",
			attribute: &expr.AttributeExpr{Type: union},
			pointer:   true,
		},
		{
			name:      "primitive alias",
			attribute: &expr.AttributeExpr{Type: alias},
			pointer:   false,
		},
		{
			name:      "array",
			attribute: &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}},
			pointer:   false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan, err := PlanGoType(test.attribute, GoTypePlanOptions{
				Owner: owner,
				Bind:  binder,
			})
			require.NoError(t, err)
			require.Equal(t, test.pointer, plan.ReferenceIsPointer())
		})
	}
}

// TestGoTypePlanRetainsRequiredArrayElementPointers verifies that only JSON
// input layouts add pointers to primitive elements that must reject null.
func TestGoTypePlanRetainsRequiredArrayElementPointers(t *testing.T) {
	const owner = "generated.local/gen/types"
	generation, err := NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	alias := goTypeTestUserType("Alias", expr.String)
	bytesAlias := goTypeTestUserType("BytesAlias", expr.Bytes)
	binder := goTypeTestBinder(map[expr.DataType]GoTypeBinding{
		alias: {
			Owner: owner,
			Type:  declareGoTypeTestUserType(t, generation, owner, alias),
		},
		bytesAlias: {
			Owner: owner,
			Type:  declareGoTypeTestUserType(t, generation, owner, bytesAlias),
		},
	})
	require.NoError(t, generation.Freeze())

	tests := []struct {
		name     string
		array    *expr.Array
		jsonBody bool
		want     string
	}{
		{
			name:     "built-in string in JSON input",
			array:    &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}, NonNullableElems: true},
			jsonBody: true,
			want:     "[]*string",
		},
		{
			name:     "string alias in JSON input",
			array:    &expr.Array{ElemType: &expr.AttributeExpr{Type: alias}, NonNullableElems: true},
			jsonBody: true,
			want:     "[]*Alias",
		},
		{
			name:     "ordinary string alias array",
			array:    &expr.Array{ElemType: &expr.AttributeExpr{Type: alias}},
			jsonBody: true,
			want:     "[]Alias",
		},
		{
			name:  "service string alias array",
			array: &expr.Array{ElemType: &expr.AttributeExpr{Type: alias}, NonNullableElems: true},
			want:  "[]Alias",
		},
		{
			name:     "bytes alias already represents null",
			array:    &expr.Array{ElemType: &expr.AttributeExpr{Type: bytesAlias}, NonNullableElems: true},
			jsonBody: true,
			want:     "[]BytesAlias",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan, err := PlanGoType(&expr.AttributeExpr{Type: test.array}, GoTypePlanOptions{
				Owner: owner,
				Policy: GoLayoutPolicy{
					UseDefault:          true,
					SumType:             true,
					ArrayElementPointer: test.jsonBody,
				},
				Bind: binder,
			})
			require.NoError(t, err)
			linked := plan.Link(owner, goTypeTestQualifier)
			require.Equal(t, test.want, linked.Name())
			require.Equal(t, test.want, linked.Def())
			require.Equal(t, test.want, linked.Ref())
		})
	}
}

// TestGoTypePlanFormatsContainersAndUnions verifies array, map, raw struct,
// named object, and union layouts use their retained child and declaration
// policies after linking.
func TestGoTypePlanFormatsContainersAndUnions(t *testing.T) {
	const owner = "generated.local/gen/types"
	generation, err := NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	item := goTypeTestUserType("Item", &expr.Object{})
	choice := &expr.Union{TypeName: "Choice"}
	itemDeclaration := declareGoTypeTestUserType(t, generation, owner, item)
	choiceDeclaration := declareGoTypeTestUnion(t, generation, owner, choice)
	binder := goTypeTestBinder(map[expr.DataType]GoTypeBinding{
		item:   {Owner: owner, Type: itemDeclaration},
		choice: {Owner: owner, Union: choiceDeclaration},
	})
	tests := []struct {
		name     string
		att      *expr.AttributeExpr
		kind     GoTypeKind
		wantName string
		wantDef  string
		wantRef  string
	}{
		{
			name:     "array of named objects",
			att:      &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: item}}},
			kind:     GoArray,
			wantName: "[]*Item",
			wantDef:  "[]*Item",
			wantRef:  "[]*Item",
		},
		{
			name: "map of unions",
			att: &expr.AttributeExpr{Type: &expr.Map{
				KeyType:  &expr.AttributeExpr{Type: expr.String},
				ElemType: &expr.AttributeExpr{Type: choice},
			}},
			kind:     GoMap,
			wantName: "map[string]*Choice",
			wantDef:  "map[string]Choice",
			wantRef:  "map[string]*Choice",
		},
		{
			name:     "array of raw structs",
			att:      &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: &expr.Object{}}}},
			kind:     GoArray,
			wantName: "[]struct {\n}",
			wantDef:  "[]*struct {\n}",
			wantRef:  "[]struct {\n}",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan, err := PlanGoType(test.att, GoTypePlanOptions{
				Owner:  owner,
				Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
				Bind:   binder,
			})
			require.NoError(t, err)
			require.Equal(t, test.kind, plan.Kind())
			require.NoError(t, generation.Freeze())
			formatter := plan.Link(owner, goTypeTestQualifier)
			require.Equal(t, test.wantName, formatter.Name())
			require.Equal(t, test.wantDef, formatter.Def())
			require.Equal(t, test.wantRef, formatter.Ref())
		})
	}
}

// TestGoTypePlanIgnoresExpressionMutationAfterPlanning verifies formatting
// never revisits type, metadata, descriptions, tags, or required/default state.
func TestGoTypePlanIgnoresExpressionMutationAfterPlanning(t *testing.T) {
	const owner = "generated.local/gen/service"
	generation, err := NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	record := goTypeTestUserType("Record", &expr.Object{})
	declaration := declareGoTypeTestUserType(t, generation, owner, record)
	field := &expr.AttributeExpr{
		Type:        record,
		Description: "the original record",
		Meta: expr.MetaExpr{
			"struct:field:name":    {"Original"},
			"struct:tag:json:name": {"original"},
		},
	}
	attribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "record", Attribute: field},
	}}
	plan, err := PlanGoType(attribute, GoTypePlanOptions{
		Owner:  owner,
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
		Bind: goTypeTestBinder(map[expr.DataType]GoTypeBinding{
			record: {Owner: owner, Type: declaration},
		}),
	})
	require.NoError(t, err)

	field.Type = expr.Int
	field.Description = "mutated"
	field.DefaultValue = 42
	field.Meta = expr.MetaExpr{
		"struct:field:name":    {"Mutated"},
		"struct:field:type":    {"time.Time", "time", "time"},
		"struct:tag:json:name": {"mutated"},
	}
	attribute.Type = expr.String

	require.NoError(t, generation.Freeze())
	formatter := plan.Link(owner, goTypeTestQualifier)
	require.Equal(t, "struct {\n\t// the original record\n\tOriginal *Record `json:\"original,omitempty\"`\n}", formatter.Def())
	require.Equal(t, "Original", formatter.Enter(plan.Fields()[0]).Field(true))
}

// TestGoTypePlanSeparatesImportPreferencesFromLinkedImports verifies planning
// retains every authored alias request while linked files import each path once.
func TestGoTypePlanSeparatesImportPreferencesFromLinkedImports(t *testing.T) {
	const importPath = "example.com/shared"
	attribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "first", Attribute: &expr.AttributeExpr{
			Type: expr.String,
			Meta: expr.MetaExpr{"struct:field:type": {"alpha.Value", importPath, "alpha"}},
		}},
		{Name: "second", Attribute: &expr.AttributeExpr{
			Type: expr.String,
			Meta: expr.MetaExpr{"struct:field:type": {"beta.Value", importPath, "beta"}},
		}},
	}}
	plan, err := PlanGoType(attribute, GoTypePlanOptions{
		Owner:  "generated.local/gen/service",
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
	})
	require.NoError(t, err)
	require.Equal(t, []GoTypeImport{
		{Name: "alpha", Path: importPath},
		{Name: "beta", Path: importPath},
	}, plan.ImportPreferences())

	linked := plan.Link("generated.local/gen/service", func(path string) string {
		require.Equal(t, importPath, path)
		return "shared2"
	})
	require.Equal(t, []GoTypeImport{{Name: "shared2", Path: importPath}}, linked.Imports())
	require.Equal(t, "struct {\n\tFirst *shared2.Value\n\tSecond *shared2.Value\n}", linked.Def())
}

// TestGoTypePlanSeparatesNamedReferencesFromCompleteImports verifies ordinary
// files import the named types they mention while conversion files can request
// every package used below those named types.
func TestGoTypePlanSeparatesNamedReferencesFromCompleteImports(t *testing.T) {
	const (
		owner           = "generated.local/gen/service"
		childOwner      = "generated.local/gen/child"
		grandchildOwner = "generated.local/gen/grandchild"
	)
	grandchild := goTypeTestUserType("Grandchild", &expr.Object{
		{Name: "value", Attribute: &expr.AttributeExpr{Type: expr.String}},
	})
	child := goTypeTestUserType("Child", &expr.Object{
		{Name: "grandchild", Attribute: &expr.AttributeExpr{Type: grandchild}},
	})
	generation, err := NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	childDeclaration := declareGoTypeTestUserType(t, generation, childOwner, child)
	grandchildDeclaration := declareGoTypeTestUserType(t, generation, grandchildOwner, grandchild)
	attribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "child", Attribute: &expr.AttributeExpr{Type: child}},
	}}
	plan, err := PlanGoType(attribute, GoTypePlanOptions{
		Owner:            owner,
		RetainNamedValue: true,
		Bind: goTypeTestBinder(map[expr.DataType]GoTypeBinding{
			child:      {Owner: childOwner, Type: childDeclaration},
			grandchild: {Owner: grandchildOwner, Type: grandchildDeclaration},
		}),
	})
	require.NoError(t, err)

	require.Equal(t, []GoTypeImport{{Path: childOwner}}, plan.ImportPreferences())
	require.Equal(t, []GoTypeImport{
		{Path: childOwner},
		{Path: grandchildOwner},
	}, plan.CompleteImportPreferences())
}

// TestGoTypePlanEquivalence compares symbolic layouts without relying on the
// expression pointers from which independently retained copies were planned.
func TestGoTypePlanEquivalence(t *testing.T) {
	firstAttribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "value", Attribute: &expr.AttributeExpr{
			Type:        expr.String,
			Description: "the retained value",
			Meta: expr.MetaExpr{
				"struct:field:name":    {"ValueID"},
				"struct:tag:json:name": {"value_id"},
			},
		}},
	}}
	secondAttribute := expr.DupAtt(firstAttribute)
	options := GoTypePlanOptions{
		Owner:  "generated.local/gen/service",
		Policy: GoLayoutPolicy{UseDefault: true, SumType: true},
	}
	first, err := PlanGoType(firstAttribute, options)
	require.NoError(t, err)
	second, err := PlanGoType(secondAttribute, options)
	require.NoError(t, err)
	require.True(t, first.Equivalent(second))
	require.True(t, second.Equivalent(first))

	secondField := (*expr.AsObject(secondAttribute.Type))[0].Attribute
	secondField.Meta["struct:field:name"] = []string{"OtherID"}
	different, err := PlanGoType(secondAttribute, options)
	require.NoError(t, err)
	require.False(t, first.Equivalent(different))
	require.False(t, different.Equivalent(first))
}

func TestGoTypePlanFindsOccurrenceInsideNamedValue(t *testing.T) {
	field := &expr.AttributeExpr{Type: expr.String}
	named := goTypeTestUserType("Record", &expr.Object{
		{Name: "value", Attribute: field},
	})
	plan, err := PlanGoType(&expr.AttributeExpr{Type: named}, GoTypePlanOptions{
		Owner:            "generated.local/gen/service",
		RetainNamedValue: true,
		Bind: func(GoTypeBindingRequest) (GoTypeBinding, error) {
			return GoTypeBinding{
				Owner: "generated.local/gen/service",
				name:  "Record",
			}, nil
		},
	})
	require.NoError(t, err)

	matches := plan.PlansForOccurrence(field)
	require.Len(t, matches, 1)
	require.Equal(t, "Value", matches[0].FieldName(true))
}

func TestGoTypePlanSharesNamedValueWithinItsOwner(t *testing.T) {
	const (
		firstOwner  = "example.test/gen/first"
		secondOwner = "example.test/gen/second"
	)
	field := &expr.AttributeExpr{Type: &expr.UserTypeExpr{
		TypeName:      "Spectrum",
		AttributeExpr: &expr.AttributeExpr{Type: expr.String},
	}}
	record := goTypeTestUserType("Observation", &expr.Object{
		{Name: "value", Attribute: field},
	})
	first := &expr.AttributeExpr{Type: record, Meta: expr.MetaExpr{"struct:tag:json:name": {"first_reading"}}}
	second := &expr.AttributeExpr{Type: record, Meta: expr.MetaExpr{"struct:tag:json:name": {"second_reading"}}}
	other := &expr.AttributeExpr{Type: record}
	root := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "first", Attribute: &expr.AttributeExpr{Type: &expr.Object{
			{Name: "firstReading", Attribute: first},
		}}},
		{Name: "second", Attribute: &expr.AttributeExpr{Type: &expr.Object{
			{Name: "secondReading", Attribute: second},
		}}},
		{Name: "other", Attribute: other},
	}}
	fieldBindings := make(map[string]int)
	plan, err := PlanGoType(root, GoTypePlanOptions{
		Owner:            firstOwner,
		RetainNamedValue: true,
		Bind: func(request GoTypeBindingRequest) (GoTypeBinding, error) {
			owner := request.InheritedOwner
			if request.Attribute == other {
				owner = secondOwner
			}
			if request.Attribute == field {
				fieldBindings[owner]++
			}
			return GoTypeBinding{Owner: owner, name: request.Attribute.Type.Name()}, nil
		},
	})
	require.NoError(t, err)

	firstUse := plan.fields[0].fields[0]
	secondUse := plan.fields[1].fields[0]
	require.NotSame(t, firstUse, secondUse)
	require.Equal(t, "FirstReading", firstUse.FieldName(true))
	require.Equal(t, "SecondReading", secondUse.FieldName(true))
	require.Contains(t, firstUse.Tag(), "first_reading")
	require.Contains(t, secondUse.Tag(), "second_reading")
	require.Equal(t, map[string]int{firstOwner: 1, secondOwner: 1}, fieldBindings)
	matches := plan.PlansForOccurrence(field)
	require.Len(t, matches, 2)
	require.Equal(t, firstOwner, matches[0].owner)
	require.Equal(t, secondOwner, matches[1].owner)
}

// TestGoTypePlanFindsOccurrencesInsideCopiedNamedValues verifies that separate
// copies of one named type retain the fields that belong to each copy.
func TestGoTypePlanFindsOccurrencesInsideCopiedNamedValues(t *testing.T) {
	source := goTypeTestUserType("Record", &expr.Object{
		{Name: "value", Attribute: &expr.AttributeExpr{Type: expr.String}},
	})
	first := expr.DupAtt(&expr.AttributeExpr{Type: source})
	second := expr.DupAtt(&expr.AttributeExpr{Type: source})
	attribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "first", Attribute: first},
		{Name: "second", Attribute: second},
	}}
	plan, err := PlanGoType(attribute, GoTypePlanOptions{
		Owner:            "generated.local/gen/service",
		RetainNamedValue: true,
		Bind: func(GoTypeBindingRequest) (GoTypeBinding, error) {
			return GoTypeBinding{
				Owner: "generated.local/gen/service",
				name:  "Record",
			}, nil
		},
	})
	require.NoError(t, err)

	firstField := (*expr.AsObject(first.Type.(expr.UserType).Attribute().Type))[0].Attribute
	secondField := (*expr.AsObject(second.Type.(expr.UserType).Attribute().Type))[0].Attribute
	require.Len(t, plan.PlansForOccurrence(firstField), 1)
	require.Len(t, plan.PlansForOccurrence(secondField), 1)
}

// TestGoTypePlanSeparatesNestedCopiesWithOneOrigin verifies that a nested copy
// is not mistaken for a recursive reference to the copy that contains it.
func TestGoTypePlanSeparatesNestedCopiesWithOneOrigin(t *testing.T) {
	source := goTypeTestUserType("Record", &expr.Object{
		{Name: "value", Attribute: &expr.AttributeExpr{Type: expr.String}},
	})
	outer := expr.DupAtt(&expr.AttributeExpr{Type: source}).Type.(expr.UserType)
	nested := expr.DupAtt(&expr.AttributeExpr{Type: source}).Type.(expr.UserType)
	nestedField := (*expr.AsObject(nested.Attribute().Type))[0].Attribute
	outer.SetAttribute(&expr.AttributeExpr{Type: &expr.Object{
		{Name: "nested", Attribute: &expr.AttributeExpr{Type: nested}},
	}})
	plan, err := PlanGoType(&expr.AttributeExpr{Type: outer}, GoTypePlanOptions{
		Owner:            "generated.local/gen/service",
		RetainNamedValue: true,
		Bind: func(GoTypeBindingRequest) (GoTypeBinding, error) {
			return GoTypeBinding{
				Owner: "generated.local/gen/service",
				name:  "Record",
			}, nil
		},
	})
	require.NoError(t, err)
	require.Len(t, plan.PlansForOccurrence(nestedField), 1)
}

// TestGoTypePlanRetainsRecursiveNamedValue verifies that retaining a named
// value stops when the type refers back to itself.
func TestGoTypePlanRetainsRecursiveNamedValue(t *testing.T) {
	record := &expr.UserTypeExpr{TypeName: "Record"}
	record.AttributeExpr = &expr.AttributeExpr{Type: &expr.Object{
		{Name: "next", Attribute: &expr.AttributeExpr{Type: record}},
	}}
	plan, err := PlanGoType(&expr.AttributeExpr{Type: record}, GoTypePlanOptions{
		Owner:            "generated.local/gen/service",
		RetainNamedValue: true,
		Bind: func(GoTypeBindingRequest) (GoTypeBinding, error) {
			return GoTypeBinding{
				Owner: "generated.local/gen/service",
				name:  "Record",
			}, nil
		},
	})
	require.NoError(t, err)
	require.Len(t, plan.value.fields, 1)
	require.Same(t, plan.value, plan.value.fields[0].value)
}

// TestGoTypePlanMappedFields keeps wire names separate from the logical keys
// that determine field pointers and required-dependent tags.
func TestGoTypePlanMappedFields(t *testing.T) {
	tests := []struct {
		name        string
		mapped      bool
		required    string
		force       bool
		useDefault  bool
		defaulted   bool
		override    string
		wantName    string
		wantPointer bool
	}{
		{name: "mapped required", mapped: true, required: "detail", wantName: "Message"},
		{name: "mapped optional", mapped: true, wantName: "Message", wantPointer: true},
		{name: "mapped default", mapped: true, defaulted: true, useDefault: true, wantName: "Message"},
		{name: "mapped default pointer", mapped: true, defaulted: true, wantName: "Message", wantPointer: true},
		{name: "mapped required decoder", mapped: true, required: "detail", force: true, wantName: "Message", wantPointer: true},
		{name: "mapped Go name override", mapped: true, required: "detail", override: "DisplayText", wantName: "DisplayText"},
		{name: "ordinary colon required", required: "detail:message", wantName: "Detail"},
		{name: "ordinary colon optional", wantName: "Detail", wantPointer: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			field := &expr.AttributeExpr{
				Type: expr.String, Description: "visible detail",
				Meta: expr.MetaExpr{"struct:tag:json:name": {"visible"}},
			}
			if test.defaulted {
				field.DefaultValue = "ready"
			}
			if test.override != "" {
				field.Meta["struct:field:name"] = []string{test.override}
			}
			attribute := &expr.AttributeExpr{Type: &expr.Object{{Name: "detail:message", Attribute: field}}}
			if test.required != "" {
				attribute.Validation = &expr.ValidationExpr{Required: []string{test.required}}
			}
			plan, err := PlanGoType(attribute, GoTypePlanOptions{
				Owner: "generated.local/gen/service", MappedFields: test.mapped,
				Policy: GoLayoutPolicy{Pointer: test.force, UseDefault: test.useDefault, SumType: true},
			})
			require.NoError(t, err)
			require.Len(t, plan.Fields(), 1)
			planned := plan.Fields()[0]
			require.True(t, planned.MatchesOccurrence(field))
			require.Equal(t, test.wantName, planned.FieldName(true))
			require.Equal(t, test.wantPointer, planned.IsPointer())
			require.Equal(t, "visible detail", planned.Description())
			wantTag := " `json:\"visible\"`"
			if test.required == "" {
				wantTag = " `json:\"visible,omitempty\"`"
			}
			require.Equal(t, wantTag, planned.Tag())
			require.Equal(t, "detail:message", (*expr.AsObject(attribute.Type))[0].Name)
			require.Same(t, field, (*expr.AsObject(attribute.Type))[0].Attribute)
			if test.required != "" {
				require.Equal(t, []string{test.required}, attribute.AllRequired())
			}
			if !test.mapped {
				require.Equal(t, NewNameScope().GoTypeDef(attribute, test.force, test.useDefault), plan.Link(plan.Owner(), goTypeTestQualifier).Def())
			}
			field.Meta["struct:field:name"] = []string{"Changed"}
			require.Equal(t, test.wantName, planned.FieldName(true))
		})
	}
}

// TestGoTypePlanMappedFieldsPreserveSharedChildren retains each field use when
// two differently mapped keys share one original child attribute.
func TestGoTypePlanMappedFieldsPreserveSharedChildren(t *testing.T) {
	field := &expr.AttributeExpr{Type: expr.String}
	attribute := &expr.AttributeExpr{
		Type: &expr.Object{
			{Name: "first:first_value", Attribute: field},
			{Name: "second:second_value", Attribute: field},
		},
		Validation: &expr.ValidationExpr{Required: []string{"first"}},
	}
	plan, err := PlanGoType(attribute, GoTypePlanOptions{
		Owner: "generated.local/gen/service", MappedFields: true, Policy: GoLayoutPolicy{SumType: true},
	})
	require.NoError(t, err)
	fields := plan.PlansForOccurrence(field)
	require.Len(t, fields, 2)
	require.Equal(t, "FirstValue", fields[0].FieldName(true))
	require.Equal(t, "firstValue", fields[0].FieldName(false))
	require.False(t, fields[0].IsPointer())
	require.Equal(t, "SecondValue", fields[1].FieldName(true))
	require.Equal(t, "secondValue", fields[1].FieldName(false))
	require.True(t, fields[1].IsPointer())
	require.Nil(t, field.Meta)
}

// TestGoTypePlanMappedFieldsRetainRecursiveContainers preserves the original
// named value through direct, array, and map references while mapping its fields.
func TestGoTypePlanMappedFieldsRetainRecursiveContainers(t *testing.T) {
	const owner = "generated.local/gen/service"
	detail := &expr.AttributeExpr{Type: expr.String}
	record := &expr.UserTypeExpr{TypeName: "Record"}
	record.AttributeExpr = &expr.AttributeExpr{
		Type: &expr.Object{
			{Name: "detail:message", Attribute: detail},
			{Name: "next:following", Attribute: &expr.AttributeExpr{Type: record}},
			{Name: "items:children", Attribute: &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: record}}}},
			{Name: "index:by_key", Attribute: &expr.AttributeExpr{Type: &expr.Map{
				KeyType: &expr.AttributeExpr{Type: expr.String}, ElemType: &expr.AttributeExpr{Type: record},
			}}},
		},
		Validation: &expr.ValidationExpr{Required: []string{"detail"}},
	}
	plan, err := PlanGoType(&expr.AttributeExpr{Type: record}, GoTypePlanOptions{
		Owner: owner, MappedFields: true, RetainNamedValue: true, Policy: GoLayoutPolicy{SumType: true},
		Bind: func(request GoTypeBindingRequest) (GoTypeBinding, error) {
			require.Same(t, record, request.Attribute.Type)
			return GoTypeBinding{Owner: owner, name: "Record"}, nil
		},
	})
	require.NoError(t, err)
	fields := plan.value.Fields()
	require.Len(t, fields, 4)
	require.Equal(t, "Message", fields[0].FieldName(true))
	require.True(t, fields[0].MatchesOccurrence(detail))
	require.False(t, fields[0].IsPointer())
	require.Equal(t, "Following", fields[1].FieldName(true))
	require.Same(t, plan.value, fields[1].value)
	require.Equal(t, "Children", fields[2].FieldName(true))
	require.Same(t, plan.value, fields[2].Elem().value)
	require.Equal(t, "ByKey", fields[3].FieldName(true))
	require.Same(t, plan.value, fields[3].Elem().value)
	require.Len(t, plan.PlansForOccurrence(detail), 1)
}

// goTypeTestUserType constructs one named type without running the DSL.
func goTypeTestUserType(name string, dataType expr.DataType) expr.UserType {
	return &expr.UserTypeExpr{
		TypeName:      name,
		AttributeExpr: &expr.AttributeExpr{Type: dataType},
	}
}

// declareGoTypeTestUserType adds one exact user type to a generated package.
func declareGoTypeTestUserType(t *testing.T, generation *Generation, owner string, userType expr.UserType) *TypeDeclaration {
	t.Helper()
	generatedPackage, err := generation.ClaimPackage(owner)
	require.NoError(t, err)
	declaration, err := generatedPackage.DeclareUserType(userType)
	require.NoError(t, err)
	return declaration
}

// declareGoTypeTestUnion adds one exact union to a generated package.
func declareGoTypeTestUnion(t *testing.T, generation *Generation, owner string, union *expr.Union) *UnionDeclaration {
	t.Helper()
	generatedPackage, err := generation.ClaimPackage(owner)
	require.NoError(t, err)
	declaration, err := generatedPackage.DeclareUnion(&expr.AttributeExpr{Type: union})
	require.NoError(t, err)
	return declaration
}

// goTypeTestBinder resolves exact test data types to predeclared package records.
func goTypeTestBinder(bindings map[expr.DataType]GoTypeBinding) GoTypeBinder {
	return func(request GoTypeBindingRequest) (GoTypeBinding, error) {
		binding, ok := bindings[request.Attribute.Type]
		if !ok {
			return GoTypeBinding{}, fmt.Errorf("no binding for %T %q", request.Attribute.Type, request.Attribute.Type.Name())
		}
		return binding, nil
	}
}

// goTypeTestQualifier supplies stable aliases for focused type-plan tests.
func goTypeTestQualifier(importPath string) string {
	switch importPath {
	case "generated.local/gen/unions":
		return "unions"
	case "generated.local/gen/types":
		return "types"
	default:
		return ""
	}
}
