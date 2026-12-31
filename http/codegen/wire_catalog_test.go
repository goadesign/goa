// This file verifies copied HTTP request and response types receive the right
// Go names when their source types, field rules, or generated functions differ.
package codegen

import (
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// samePrintedText is a design value whose String method hides its contents.
type samePrintedText string

func (samePrintedText) String() string {
	return "same"
}

func TestWireTypeCatalogIdentity(t *testing.T) {
	request := wireTypePolicy{request: true, pointer: true}
	response := wireTypePolicy{useDefault: true}
	first := wireCatalogType("Shared", "same", "first", true)
	second := wireCatalogType("Shared", "same", "second", false)

	catalog, generation := testWireTypeCatalog(t)
	firstBody := WireAttribute(&expr.AttributeExpr{Type: first})
	catalog.collect(firstBody, wireRequestBody, request)
	catalog.collect(WireAttribute(&expr.AttributeExpr{Type: first}), wireRequestBody, request)
	catalog.collect(WireAttribute(&expr.AttributeExpr{Type: second}), wireRequestBody, request)
	catalog.collect(WireAttribute(&expr.AttributeExpr{Type: first}), wireResponseBody, response)
	linkTestWireTypeCatalog(t, generation, catalog)
	firstRecord := catalog.lookupUser(firstBody, wireRequestBody, request, wireUnionUse{role: wireRequestBody})
	reusedRecord := catalog.lookupUser(WireAttribute(&expr.AttributeExpr{Type: first}), wireRequestBody, request, wireUnionUse{role: wireRequestBody})
	secondRecord := catalog.lookupUser(WireAttribute(&expr.AttributeExpr{Type: second}), wireRequestBody, request, wireUnionUse{role: wireRequestBody})
	responseRecord := catalog.lookupUser(WireAttribute(&expr.AttributeExpr{Type: first}), wireResponseBody, response, wireUnionUse{role: wireResponseBody})

	require.Same(t, firstRecord, reusedRecord)
	require.Len(t, map[string]struct{}{
		firstRecord.name: {}, secondRecord.name: {}, responseRecord.name: {},
	}, 3)
}

func TestWireTypeCatalogRecursiveIdentityTerminates(t *testing.T) {
	recursive := &expr.UserTypeExpr{TypeName: "Node", UID: "node"}
	object := &expr.Object{}
	recursive.AttributeExpr = &expr.AttributeExpr{Type: object}
	object.Set("next", &expr.AttributeExpr{Type: recursive})

	catalog, generation := testWireTypeCatalog(t)
	body := WireAttribute(&expr.AttributeExpr{Type: recursive})
	policy := wireTypePolicy{request: true, pointer: true}
	catalog.collect(body, wireRequestBody, policy)
	linkTestWireTypeCatalog(t, generation, catalog)
	record := catalog.lookupUser(body, wireRequestBody, policy, wireUnionUse{role: wireRequestBody})

	require.Equal(t, "Node", record.name)
	require.Len(t, catalog.records, 1)
}

func TestOptionalWireTypeRefUsesLinkedLayout(t *testing.T) {
	catalog, generation := testWireTypeCatalog(t)
	linkTestWireTypeCatalog(t, generation, catalog)
	resolver := catalog.resolverForUse(catalog.scope, wireTypePolicy{}, wireUnionUse{role: wireAttribute}).(*wireAttributeScope)

	tests := []struct {
		name        string
		attribute   *expr.AttributeExpr
		want        string
		preserve    bool
		dereference bool
	}{
		{
			name:      "anonymous object",
			attribute: &expr.AttributeExpr{Type: &expr.Object{}},
			want:      "*struct {\n}",
			preserve:  true,
		},
		{
			name:        "primitive",
			attribute:   &expr.AttributeExpr{Type: expr.String},
			want:        "*string",
			preserve:    true,
			dereference: true,
		},
		{
			name:      "array already preserves absence",
			attribute: &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}},
			want:      "[]string",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			layout, err := resolver.GoTypeLayout(test.attribute, wireGoLayoutPolicy(wireTypePolicy{}))
			require.NoError(t, err)
			ref, preserve, dereference := optionalWireTypeRef(layout, true)
			require.Equal(t, test.want, ref)
			require.Equal(t, test.preserve, preserve)
			require.Equal(t, test.dereference, dereference)
		})
	}
}

// TestWireAttributeScopeUsesFinalImportAliases verifies that HTTP type names
// use the package names selected before the generated files are written.
func TestWireAttributeScopeUsesFinalImportAliases(t *testing.T) {
	catalog, generation := testWireTypeCatalog(t)
	const (
		customPath    = "example.com/custom/wire"
		generatedPath = "generated.local/gen/types"
	)
	require.NoError(t, catalog.pkg.DeclareImport(codegen.NewImport("wire", customPath)))
	require.NoError(t, catalog.pkg.RequireImport(codegen.NewImport("wire", "example.com/fixed/wire")))
	require.NoError(t, catalog.pkg.ReserveGeneratedImport(codegen.NewImport("types", generatedPath)))
	require.NoError(t, catalog.pkg.RequireImport(codegen.NewImport("types", "example.com/fixed/types")))
	linkTestWireTypeCatalog(t, generation, catalog)
	resolver := catalog.resolverForUse(catalog.scope, wireTypePolicy{}, wireUnionUse{role: wireAttribute}).(*wireAttributeScope)

	custom := &expr.AttributeExpr{
		Type: expr.String,
		Meta: expr.MetaExpr{
			"struct:field:type": {"map[wire.Key]wire.Value", customPath, "wire"},
		},
	}
	relocated := &expr.UserTypeExpr{
		TypeName: "Record",
		AttributeExpr: &expr.AttributeExpr{
			Type: expr.String,
			Meta: expr.MetaExpr{"struct:pkg:path": {"types"}},
		},
	}
	relocatedAttribute := &expr.AttributeExpr{Type: relocated}

	require.Equal(t, "map[wire2.Key]wire2.Value", resolver.Name(custom, "", false, true))
	require.Equal(t, "types2", resolver.Package(relocatedAttribute))
	require.Equal(t, "types2", resolver.Enter(relocatedAttribute).(*wireAttributeScope).pkg)
}

func TestWireTypeCatalogPreservesReleasedNestedNames(t *testing.T) {
	cases := []struct {
		name string
		role wireTypeRole
		body *expr.AttributeExpr
		want string
	}{
		{
			name: "request body",
			role: wireRequestBody,
			body: wireCatalogContainer(wireCatalogType("Child", "request-child", "value", true)),
			want: "ChildRequestBody",
		},
		{
			name: "streaming body",
			role: wireStreamPayload,
			body: wireCatalogContainer(wireCatalogType("Child", "stream-child", "value", true)),
			want: "ChildStreamingBody",
		},
		{
			name: "object response body",
			role: wireResponseBody,
			body: wireCatalogContainer(wireCatalogType("Child", "response-child", "value", true)),
			want: "ChildResponseBody",
		},
		{
			name: "collection response body",
			role: wireResponseBody,
			body: &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{
				Type: wireCatalogType("Child", "response-element", "value", true),
			}}},
			want: "ChildResponse",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			catalog, generation := testWireTypeCatalog(t)
			catalog.collect(test.body, test.role, wireTypePolicy{})
			linkTestWireTypeCatalog(t, generation, catalog)

			child := firstWireUserType(test.body)
			record := catalog.lookupUser(child, wireAttribute, wireTypePolicy{}, wireUnionUse{role: wireAttribute})
			require.Equal(t, test.want, record.name)
		})
	}
}

func TestWireTypeCatalogKeepsCurrentNameForSharedReleasedDeclarations(t *testing.T) {
	child := wireCatalogType("Shared", "shared", "value", true)
	request := wireCatalogContainer(child)
	stream := wireCatalogContainer(child)
	catalog, generation := testWireTypeCatalog(t)

	catalog.collect(request, wireRequestBody, wireTypePolicy{})
	catalog.collect(stream, wireStreamPayload, wireTypePolicy{})
	linkTestWireTypeCatalog(t, generation, catalog)

	record := catalog.lookupUser(firstWireUserType(request), wireAttribute, wireTypePolicy{}, wireUnionUse{role: wireAttribute})
	require.Equal(t, "Shared", record.name)
}

// TestWireTypeCatalogSharesSelectedResponseBodyType checks that a type sent as a
// complete response body and as a field of another body has one definition.
func TestWireTypeCatalogSharesSelectedResponseBodyType(t *testing.T) {
	root := expr.RunDSL(t, func() {
		child := dsl.Type("Child", func() {
			dsl.Attribute("leaf", dsl.String)
		})
		dsl.Service("things", func() {
			dsl.Method("selected", func() {
				dsl.Result(func() {
					dsl.Attribute("child", child)
					dsl.Attribute("etag", dsl.String)
				})
				dsl.HTTP(func() {
					dsl.GET("/selected")
					dsl.Response(dsl.StatusOK, func() {
						dsl.Header("etag")
						dsl.Body("child")
					})
				})
			})
			dsl.Method("nested", func() {
				dsl.Result(func() {
					dsl.Attribute("child", child)
				})
				dsl.HTTP(func() {
					dsl.GET("/nested")
				})
			})
		})
	})

	data := linkedHTTPPlanForRoot(t, root).services.Get("things")
	for _, catalog := range []*wireTypeCatalog{data.serverWireTypes, data.clientWireTypes} {
		names := make([]string, len(catalog.records))
		for index, record := range catalog.records {
			names[index] = record.name
		}
		require.ElementsMatch(t, []string{"SelectedResponseBody", "NestedResponseBody", "ChildResponseBody"}, names)
	}
}

// TestWireTypeCatalogNamesVariantsOfOneType checks that HTTP copies of one type
// with different required fields get the same names in any method order.
func TestWireTypeCatalogNamesVariantsOfOneType(t *testing.T) {
	want := map[string][]string{
		"ChildResponseBody":  nil,
		"ChildResponseBody2": {"leaf"},
		"ChildResponseBody3": {"other"},
	}
	for _, methods := range [][]string{{"", "leaf", "other"}, {"other", "leaf", ""}} {
		root := expr.RunDSL(t, func() {
			child := dsl.Type("Child", func() {
				dsl.Attribute("leaf", dsl.String, func() {
					dsl.Meta("struct:field:name", "LeafName")
					dsl.Meta("struct:field:type", "string")
				})
				dsl.Attribute("other", dsl.String)
			})
			dsl.Service("things", func() {
				for _, required := range methods {
					dsl.Method("show_"+required, func() {
						dsl.Result(func() {
							dsl.Attribute("child", child)
							dsl.Attribute("etag", dsl.String)
						})
						dsl.HTTP(func() {
							dsl.GET("/" + required)
							dsl.Response(dsl.StatusOK, func() {
								dsl.Header("etag")
								if required != "" {
									dsl.Body("child", func() {
										dsl.Required(required)
									})
								}
							})
						})
					})
				}
			})
		})

		data := linkedHTTPPlanForRoot(t, root).services.Get("things")
		for _, catalog := range []*wireTypeCatalog{data.serverWireTypes, data.clientWireTypes} {
			got := make(map[string][]string)
			for _, record := range catalog.records {
				if record.identity.sourceID != "Child" {
					continue
				}
				got[record.name] = nil
				if validation := record.identity.attribute.Type.(expr.UserType).Attribute().Validation; validation != nil {
					got[record.name] = validation.Required
				}
			}
			require.Equal(t, want, got)
		}
	}
}

// TestWireTypeCatalogSeparatesEqualUIDOrigins checks that two copies of one type
// stay separate when a field uses different declarations that share an ID and
// fields. Their names must not depend on which copy is collected first.
func TestWireTypeCatalogSeparatesEqualUIDOrigins(t *testing.T) {
	holding := func(child expr.UserType) *expr.AttributeExpr {
		return &expr.AttributeExpr{Type: &expr.UserTypeExpr{
			AttributeExpr: wireCatalogContainer(child),
			TypeName:      "Holder",
			UID:           "holder",
		}}
	}
	first := holding(wireCatalogType("First", "shared", "value", true))
	second := holding(wireCatalogType("Second", "shared", "value", true))
	for _, bodies := range [][]*expr.AttributeExpr{{first, second}, {second, first}} {
		catalog, generation := testWireTypeCatalog(t)
		for _, body := range bodies {
			catalog.collect(WireAttribute(body), wireRequestBody, wireTypePolicy{})
		}
		linkTestWireTypeCatalog(t, generation, catalog)

		fields := make(map[string]string)
		for _, record := range catalog.records {
			if record.identity.sourceID == "holder" {
				fields[record.name] = firstWireUserType(&expr.AttributeExpr{
					Type: expr.AsObject(record.identity.attribute.Type),
				}).Type.Name()
			}
		}
		require.Equal(t, map[string]string{"Holder": "First", "Holder2": "Second"}, fields)
	}

	// Two declarations with one ID and one name cannot be ordered.
	catalog, _ := testWireTypeCatalog(t)
	catalog.collect(WireAttribute(first), wireRequestBody, wireTypePolicy{})
	catalog.collect(WireAttribute(holding(wireCatalogType("First", "shared", "value", true))), wireRequestBody, wireTypePolicy{})
	require.ErrorContains(t, catalog.Declare(), "cannot deterministically order")
}

// TestWireTypeCatalogOrdersTypeAndResultTypeWithOneID checks that a type and a
// result type with the same ID, name, and fields get the same Go names whatever
// order they are collected in.
func TestWireTypeCatalogOrdersTypeAndResultTypeWithOneID(t *testing.T) {
	plain := wireCatalogType("Shared", "Shared", "value", true)
	result := &expr.ResultTypeExpr{
		UserTypeExpr: wireCatalogType("Shared", "Shared", "value", true),
		Identifier:   "Shared",
	}
	for _, types := range [][]expr.UserType{{plain, result}, {result, plain}} {
		catalog, generation := testWireTypeCatalog(t)
		for _, userType := range types {
			catalog.collect(&expr.AttributeExpr{Type: userType}, wireResponseBody, wireTypePolicy{})
		}
		linkTestWireTypeCatalog(t, generation, catalog)

		names := make(map[string]string)
		for _, record := range catalog.records {
			names[record.name] = record.identity.resultID
		}
		require.Equal(t, map[string]string{"Shared": "", "Shared2": "Shared"}, names)
	}
}

// TestCompareWireValues checks that design values have one order in both
// directions, whatever their addresses are and whatever they print.
func TestCompareWireValues(t *testing.T) {
	text := func(value string) *string {
		return &value
	}
	for _, tc := range []struct {
		name        string
		left, right any
		want        int
	}{
		{"missing value first", nil, "a", -1},
		{"different types", 1, int64(1), -1},
		{"integers", 2, 10, -1},
		{"nested types", []any{1}, []any{1.5}, -1},
		{"shorter list first", []any{"a"}, []any{"a", "b"}, -1},
		{"pointers to equal text", text("a"), text("a"), 0},
		{"named text with a String method", samePrintedText("a"), samePrintedText("b"), -1},
		{"map values", map[string]any{"x": 1, "y": 2}, map[string]any{"x": 1, "y": 3}, -1},
		{"map keys that are pointers", map[*string]string{text("k"): "a"}, map[*string]string{text("k"): "b"}, -1},
		{"equal maps with pointer keys", map[*string]string{text("k"): "a"}, map[*string]string{text("k"): "a"}, 0},
		{"validation", (*expr.ValidationExpr)(nil), &expr.ValidationExpr{Required: []string{"a"}}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, compareWireValues(reflect.ValueOf(tc.left), reflect.ValueOf(tc.right)))
			require.Equal(t, -tc.want, compareWireValues(reflect.ValueOf(tc.right), reflect.ValueOf(tc.left)))
		})
	}
}

// TestCompareWireValuesWithOneTypeName checks that values sort the same way
// from any starting order when different Go types print the same name.
func TestCompareWireValuesWithOneTypeName(t *testing.T) {
	first := func(value string) any {
		type key string
		return key(value)
	}
	second := func(value string) any {
		type key string
		return key(value)
	}
	a := []any{first("a"), "3"}
	b := []any{first("b"), "1"}
	c := []any{second("c"), "2"}
	want := [][]any{a, b, c}
	for _, values := range [][][]any{{a, b, c}, {a, c, b}, {b, a, c}, {b, c, a}, {c, a, b}, {c, b, a}} {
		slices.SortFunc(values, func(left, right []any) int {
			return compareWireValues(reflect.ValueOf(left), reflect.ValueOf(right))
		})
		require.Equal(t, want, values)
	}
	require.Zero(t, compareWireValues(reflect.ValueOf(first("a")), reflect.ValueOf(second("a"))))
}

func TestWireTypeCatalogSuffixesReleasedNameAfterPackageCollision(t *testing.T) {
	body := wireCatalogContainer(wireCatalogType("Child", "child", "value", true))
	catalog, generation := testWireTypeCatalog(t, "ChildRequestBody")
	catalog.collect(body, wireRequestBody, wireTypePolicy{})
	linkTestWireTypeCatalog(t, generation, catalog)

	record := catalog.lookupUser(firstWireUserType(body), wireAttribute, wireTypePolicy{}, wireUnionUse{role: wireAttribute})
	require.Equal(t, "ChildRequestBody2", record.name)
}

func TestWireTypeCatalogSeparatesDeclarationIdentityFromValidatorPlacement(t *testing.T) {
	typeAttribute := &expr.AttributeExpr{Type: wireCatalogType("Shared", "shared", "value", true)}
	withoutValidator := wireTypePolicy{pointer: true}
	withValidator := wireTypePolicy{pointer: true, validate: true}
	catalog, generation := testWireTypeCatalog(t)

	first := catalog.collect(typeAttribute, wireResponseBody, withoutValidator)
	second := catalog.collect(expr.DupAtt(typeAttribute), wireAttribute, withValidator)
	catalog.addValidationRoot(&expr.AttributeExpr{Type: &expr.Object{
		{Name: "shared", Attribute: expr.DupAtt(typeAttribute)},
	}}, withValidator, wireUnionUse{role: wireAttribute})

	require.Same(t, first, second)
	linkTestWireTypeCatalog(t, generation, catalog)
	catalog.bind(first, &TypeData{Def: "struct { Value string }"})
	catalog.bind(second, &TypeData{
		Def:               "struct { Value string }",
		ValidateDef:       "validate shared from body",
		NestedValidateDef: "validate shared from parent path",
	})
	require.Equal(t, "Shared", first.name)
	require.Equal(t, "validate shared from body", first.data.ValidateDef)
	require.Equal(t, "validate shared from parent path", first.data.NestedValidateDef)
	require.Equal(t, "ValidateShared", first.data.ValidatorName)
	require.Equal(t, "validateShared", first.data.NestedValidatorName)
}

func TestWireTypeCatalogErrorDescriptionUsesAllPlannedErrors(t *testing.T) {
	cases := []struct {
		name string
		uses []wireErrorUse
		want string
	}{
		{
			name: "same endpoint",
			uses: []wireErrorUse{
				{service: "Calc", method: "Add", name: "underflow"},
				{service: "Calc", method: "Add", name: "overflow"},
			},
			want: "Shared is the type of the \"Calc\" service \"Add\" endpoint HTTP response body for the \"overflow\" and \"underflow\" errors.",
		},
		{
			name: "several endpoints",
			uses: []wireErrorUse{
				{service: "Beta", method: "Write", name: "conflict"},
				{service: "Alpha", method: "Read", name: "missing"},
			},
			want: "Shared is the HTTP response body type for these service errors:\n" +
				"- \"Alpha\" service \"Read\" endpoint: \"missing\" error\n" +
				"- \"Beta\" service \"Write\" endpoint: \"conflict\" error",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			attribute := &expr.AttributeExpr{Type: wireCatalogType("Shared", "shared", "value", true)}
			policy := wireTypePolicy{pointer: true}
			catalog, generation := testWireTypeCatalog(t)
			record := catalog.collect(attribute, wireResponseBody, policy)
			for _, use := range test.uses {
				record.addErrorUse(use)
			}
			record.addErrorUse(test.uses[0])

			linkTestWireTypeCatalog(t, generation, catalog)
			catalog.bind(record, &TypeData{
				Description: "Shared is an HTTP response body.",
				Def:         "struct { Value string }",
			})

			require.Equal(t, test.want, record.data.Description)
		})
	}
}

func TestWireTypeCatalogPlansNestedValidatorNameWithPackageNames(t *testing.T) {
	attribute := &expr.AttributeExpr{Type: wireCatalogType("Shared", "shared", "value", true)}
	policy := wireTypePolicy{pointer: true, validate: true}
	catalog, generation := testWireTypeCatalog(t, "validateShared")
	record := catalog.collect(attribute, wireAttribute, policy)
	catalog.addValidationRoot(&expr.AttributeExpr{Type: &expr.Object{
		{Name: "shared", Attribute: expr.DupAtt(attribute)},
	}}, policy, wireUnionUse{role: wireAttribute})

	linkTestWireTypeCatalog(t, generation, catalog)
	catalog.bind(record, &TypeData{
		ValidateDef:       "validate shared from body",
		NestedValidateDef: "validate shared from parent path",
	})

	require.Equal(t, "validateShared2", record.data.NestedValidatorName)
}

func TestWireTypeCatalogDoesNotRewriteValidationCalls(t *testing.T) {
	attribute := &expr.AttributeExpr{Type: wireCatalogType("Shared", "shared", "value", true)}
	policy := wireTypePolicy{pointer: true, validate: true}
	catalog, generation := testWireTypeCatalog(t, "ValidateShared")
	record := catalog.collect(attribute, wireAttribute, policy)
	linkTestWireTypeCatalog(t, generation, catalog)

	catalog.bind(record, &TypeData{
		ValidateDef: "validate shared from body",
		ValidateRef: "err = ValidateSharedCopy(v)",
	})

	require.Equal(t, "ValidateShared2", record.data.ValidatorName)
	require.Equal(t, "err = ValidateSharedCopy(v)", record.data.ValidateRef)
}

func TestWireTypeCatalogCollectsUnionsBeforeFreeze(t *testing.T) {
	union := &expr.Union{
		TypeName: "Choice",
		Values: []*expr.NamedAttributeExpr{
			{Name: "text", Attribute: &expr.AttributeExpr{Type: expr.String}},
			{Name: "count", Attribute: &expr.AttributeExpr{Type: expr.Int}},
		},
	}
	attribute := &expr.AttributeExpr{Type: union}
	catalog, generation := testWireTypeCatalog(t)

	catalog.collect(attribute, wireAttribute, wireTypePolicy{})
	require.Len(t, catalog.unionOccurrences, 1)
	linkTestWireTypeCatalog(t, generation, catalog)
	catalog.applyNames(attribute, wireAttribute, wireTypePolicy{})
	require.Len(t, catalog.unions, 1)
	require.NotNil(t, catalog.unions[0].data)
}

func TestWireTypeCatalogLookupDoesNotDeriveIdentityFromAssignedName(t *testing.T) {
	attribute := &expr.AttributeExpr{Type: wireCatalogType("Shared", "shared", "value", true)}
	policy := wireTypePolicy{pointer: true}
	catalog, generation := testWireTypeCatalog(t, "Shared")
	catalog.collect(attribute, wireAttribute, policy)
	linkTestWireTypeCatalog(t, generation, catalog)

	first := catalog.lookupUser(attribute, wireAttribute, policy, wireUnionUse{role: wireAttribute})
	second := catalog.lookupUser(attribute, wireAttribute, policy, wireUnionUse{role: wireAttribute})

	require.Same(t, first, second)
	require.Equal(t, "Shared2", first.name)
}

func TestWireTypeCatalogBindingUsesCurrentLayoutPolicy(t *testing.T) {
	attribute := &expr.AttributeExpr{Type: wireCatalogType("Shared", "shared", "value", true)}
	valuePolicy := wireTypePolicy{}
	pointerPolicy := wireTypePolicy{pointer: true}
	catalog, generation := testWireTypeCatalog(t)
	catalog.collect(attribute, wireAttribute, valuePolicy)
	catalog.collect(attribute, wireAttribute, pointerPolicy)
	linkTestWireTypeCatalog(t, generation, catalog)

	valueRecord := catalog.lookupUser(attribute, wireAttribute, valuePolicy, wireUnionUse{role: wireAttribute})
	pointerRecord := catalog.lookupUser(attribute, wireAttribute, pointerPolicy, wireUnionUse{role: wireAttribute})
	require.NotSame(t, valueRecord, pointerRecord)

	valueScope := catalog.resolverForUse(catalog.scope, valuePolicy, wireUnionUse{role: wireAttribute})
	pointerScope := catalog.resolverForUse(catalog.scope, pointerPolicy, wireUnionUse{role: wireAttribute})
	require.Equal(t, valueRecord.name, valueScope.Name(attribute, "", false, false))
	require.Equal(t, pointerRecord.name, pointerScope.Name(attribute, "", true, false))
}

func TestWireTypeCatalogDoesNotNameTheSharedEmptySentinel(t *testing.T) {
	originalNil := expr.Empty.Attribute().Meta == nil
	original := expr.Empty.Attribute().Meta.Dup()
	attribute := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "empty", Attribute: &expr.AttributeExpr{Type: expr.Empty}},
	}}
	catalog, generation := testWireTypeCatalog(t)

	catalog.collect(attribute, wireAttribute, wireTypePolicy{})
	linkTestWireTypeCatalog(t, generation, catalog)
	catalog.applyNames(attribute, wireAttribute, wireTypePolicy{})

	if originalNil {
		require.Nil(t, expr.Empty.Attribute().Meta)
	} else {
		require.Equal(t, original, expr.Empty.Attribute().Meta)
	}
}

func TestWireTypeCatalogRejectsLateAndUnknownDeclarations(t *testing.T) {
	typeAttribute := &expr.AttributeExpr{Type: wireCatalogType("Known", "known", "value", true)}
	policy := wireTypePolicy{request: true, pointer: true}
	catalog, generation := testWireTypeCatalog(t)
	catalog.collect(typeAttribute, wireRequestBody, policy)
	linkTestWireTypeCatalog(t, generation, catalog)

	require.Panics(t, func() {
		catalog.collect(&expr.AttributeExpr{Type: wireCatalogType("Late", "late", "value", true)}, wireRequestBody, policy)
	})
	require.Panics(t, func() {
		catalog.lookupUser(&expr.AttributeExpr{Type: wireCatalogType("Unknown", "unknown", "value", true)}, wireRequestBody, policy, wireUnionUse{role: wireRequestBody})
	})
	require.Panics(t, func() {
		catalog.scope.Unique("late")
	})
}

func TestBindCopiedUnionOccurrencesRejectsDifferentGraphs(t *testing.T) {
	tests := []struct {
		name     string
		planned  *expr.AttributeExpr
		rendered *expr.AttributeExpr
		message  string
	}{
		{
			name:     "different type",
			planned:  &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}},
			rendered: &expr.AttributeExpr{Type: &expr.Map{KeyType: &expr.AttributeExpr{Type: expr.String}, ElemType: &expr.AttributeExpr{Type: expr.String}}},
			message:  "planned array does not match rendered map at body",
		},
		{
			name: "missing field",
			planned: &expr.AttributeExpr{Type: &expr.Object{{
				Name:      "value",
				Attribute: &expr.AttributeExpr{Type: expr.String},
			}}},
			rendered: &expr.AttributeExpr{Type: &expr.Object{}},
			message:  `rendered object has no field "value" at body.value`,
		},
		{
			name:     "extra field",
			planned:  &expr.AttributeExpr{Type: &expr.Object{}},
			rendered: &expr.AttributeExpr{Type: &expr.Object{{Name: "value", Attribute: &expr.AttributeExpr{Type: expr.String}}}},
			message:  `planned object has no field "value" at body.value`,
		},
		{
			name: "missing union branch",
			planned: &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice", Values: []*expr.NamedAttributeExpr{{
				Name:      "value",
				Attribute: &expr.AttributeExpr{Type: expr.String},
			}}}},
			rendered: &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice"}},
			message:  `rendered OneOf "Choice" has no branch "value" at body.value`,
		},
		{
			name:     "extra union branch",
			planned:  &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice"}},
			rendered: &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice", Values: []*expr.NamedAttributeExpr{{Name: "value", Attribute: &expr.AttributeExpr{Type: expr.String}}}}},
			message:  `planned OneOf "Choice" has no branch "value" at body.value`,
		},
		{
			name:     "different union envelope",
			planned:  &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice", TypeKey: "type", ValueKey: "value"}},
			rendered: &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice", TypeKey: "kind", ValueKey: "body"}},
			message:  `planned OneOf "Choice" does not match rendered OneOf "Choice" at body`,
		},
		{
			name:     "different primitive",
			planned:  &expr.AttributeExpr{Type: expr.String},
			rendered: &expr.AttributeExpr{Type: expr.Int},
			message:  "planned string does not match rendered int at body",
		},
		{
			name: "different user type",
			planned: &expr.AttributeExpr{Type: &expr.UserTypeExpr{
				TypeName:      "First",
				AttributeExpr: &expr.AttributeExpr{Type: expr.String},
			}},
			rendered: &expr.AttributeExpr{Type: &expr.UserTypeExpr{
				TypeName:      "Second",
				AttributeExpr: &expr.AttributeExpr{Type: expr.String},
			}},
			message: `planned user type "First" does not match rendered user type "Second" at body`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			catalog := newWireTypeCatalog()

			err := catalog.bindCopiedUnionOccurrences(
				test.planned,
				test.rendered,
				wireUnionUse{},
				"body",
				make(map[wireAttributePair]struct{}),
			)

			require.EqualError(t, err, test.message)
		})
	}
}

// TestWireTypeLayoutMappedFields compares the retained field facts with the
// HTTP declaration and exercises strict lookup through the complete context.
func TestWireTypeLayoutMappedFields(t *testing.T) {
	for _, test := range []struct {
		name    string
		request bool
		server  bool
		want    []bool
	}{
		{name: "server request", request: true, server: true, want: []bool{true, true, true}},
		{name: "client request", request: true, want: []bool{false, true, false}},
		{name: "server response", server: true, want: []bool{false, true, false}},
		{name: "client response", want: []bool{true, true, true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			detail := &expr.AttributeExpr{Type: expr.String}
			optional := &expr.AttributeExpr{Type: expr.String}
			defaulted := &expr.AttributeExpr{
				Type: expr.String, DefaultValue: "ready",
				Meta: expr.MetaExpr{"struct:field:name": {"DisplayText"}, "struct:tag:json": {"custom"}},
			}
			body := &expr.AttributeExpr{
				Type: &expr.Object{
					{Name: "detail:message", Attribute: detail},
					{Name: "extra:note", Attribute: optional},
					{Name: "fallback:label", Attribute: defaulted},
				},
				Validation: &expr.ValidationExpr{Required: []string{"detail"}},
			}
			catalog, generation := testWireTypeCatalog(t)
			linkTestWireTypeCatalog(t, generation, catalog)
			context := jsonBodyContext(catalog, catalog.scope, test.request, test.server)
			scope := context.Scope.(*wireAttributeScope)
			plan, err := scope.planGoType(body, context.LayoutPolicy(), false)
			require.NoError(t, err)
			linked, err := httpTransformContext(body, context)
			require.NoError(t, err)
			definition := goTypeDefForContext(body, context)
			fields := plan.Fields()
			require.Len(t, fields, 3)
			for index, field := range []struct {
				attribute *expr.AttributeExpr
				element   string
				name      string
			}{
				{attribute: detail, element: "message", name: "Message"},
				{attribute: optional, element: "note", name: "Note"},
				{attribute: defaulted, element: "label", name: "DisplayText"},
			} {
				require.True(t, fields[index].MatchesOccurrence(field.attribute))
				require.Equal(t, test.want[index], fields[index].IsPointer())
				require.Equal(t, field.name, fields[index].FieldName(true))
				require.Equal(t, field.name, linked.Scope.Field(field.attribute, field.element, true))
				typeName := "string"
				if test.want[index] {
					typeName = "*string"
				}
				require.Contains(t, definition, "\t"+field.name+" "+typeName+" `")
			}
			require.Equal(t, " `json:\"custom\"`", fields[2].Tag())
			require.Contains(t, definition, " `json:\"custom\"`")
			require.Panics(t, func() {
				linked.Scope.Field(detail, "detail", true)
			})
			require.Equal(t, "detail:message", (*expr.AsObject(body.Type))[0].Name)
			require.Equal(t, []string{"detail"}, body.AllRequired())
			require.Equal(t, "ready", defaulted.DefaultValue)
		})
	}
}

// testWireTypeCatalog creates the generated package that assigns names for a test.
// Reserved names simulate declarations contributed by another generator.
func testWireTypeCatalog(t *testing.T, reserved ...string) (*wireTypeCatalog, *codegen.Generation) {
	t.Helper()
	generation, err := codegen.NewGeneration("generated.local/gen", nil)
	require.NoError(t, err)
	pkg, err := generation.ClaimPackage("generated.local/gen/http/test/client")
	require.NoError(t, err)
	for _, name := range reserved {
		require.NoError(t, pkg.DeclareName(codegen.NewExactName(codegen.NameVariable, name)))
	}
	return newWireTypeCatalog(pkg), generation
}

// linkTestWireTypeCatalog submits the collected declarations, asks the
// generation to assign all package names, and makes those names available to
// the test.
func linkTestWireTypeCatalog(t *testing.T, generation *codegen.Generation, catalog *wireTypeCatalog) {
	t.Helper()
	require.NoError(t, catalog.Declare())
	require.NoError(t, generation.Freeze())
	catalog.Link()
}

// wireCatalogType builds an independent declared type. Equal UIDs are
// intentional because the original declared type, not the example ID, selects
// the copied HTTP type.
func wireCatalogType(name, uid, field string, required bool) *expr.UserTypeExpr {
	attribute := &expr.AttributeExpr{Type: expr.String}
	attribute.Validation = &expr.ValidationExpr{Pattern: field}
	object := &expr.Object{{Name: field, Attribute: attribute}}
	if required {
		objectAttribute := &expr.AttributeExpr{Type: object, Validation: &expr.ValidationExpr{Required: []string{field}}}
		return &expr.UserTypeExpr{AttributeExpr: objectAttribute, TypeName: name, UID: uid}
	}
	return &expr.UserTypeExpr{AttributeExpr: &expr.AttributeExpr{Type: object}, TypeName: name, UID: uid}
}

// wireCatalogContainer places a named type inside an object body.
func wireCatalogContainer(child expr.UserType) *expr.AttributeExpr {
	return &expr.AttributeExpr{Type: &expr.Object{{
		Name:      "child",
		Attribute: &expr.AttributeExpr{Type: child},
	}}}
}

// firstWireUserType returns the first named value inside an object or array body.
func firstWireUserType(body *expr.AttributeExpr) *expr.AttributeExpr {
	switch actual := body.Type.(type) {
	case *expr.Object:
		return (*actual)[0].Attribute
	case *expr.Array:
		return actual.ElemType
	default:
		panic("test body does not contain a named type")
	}
}
