// This file verifies HTTP union records preserve the nilability of every
// branch when rendering a value that holds one selected branch.
package codegen

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/expr"
)

func TestBuildHTTPUnionTypeDataMarksNilableBranches(t *testing.T) {
	catalog, generation := testWireTypeCatalog(t)
	catalog.collect(&expr.AttributeExpr{Type: unionWithBranchTypes()}, wireRequestBody, wireTypePolicy{})
	linkTestWireTypeCatalog(t, generation, catalog)
	unions := catalog.unionTypes()
	require.Len(t, unions, 1)
	data := unions[0]

	nilable := make(map[string]bool, len(data.Fields))
	for _, field := range data.Fields {
		nilable[field.Name] = field.Nilable
	}
	assert.Equal(t, map[string]bool{
		"array":  true,
		"bool":   false,
		"bytes":  true,
		"map":    true,
		"object": true,
		"string": false,
	}, nilable)

	storageNames := make(map[string]string, len(data.Fields))
	for _, field := range data.Fields {
		storageNames[field.Name] = field.StorageName
	}
	assert.Equal(t, map[string]string{
		"array":  "array",
		"bool":   "bool_",
		"bytes":  "bytes",
		"map":    "map_",
		"object": "object",
		"string": "string_",
	}, storageNames)
}

func unionWithBranchTypes() *expr.Union {
	return &expr.Union{
		TypeName: "value",
		Values: []*expr.NamedAttributeExpr{
			{Name: "array", Attribute: &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}}},
			{Name: "bool", Attribute: &expr.AttributeExpr{Type: expr.Boolean}},
			{Name: "bytes", Attribute: &expr.AttributeExpr{Type: expr.Bytes}},
			{Name: "map", Attribute: &expr.AttributeExpr{Type: &expr.Map{
				KeyType:  &expr.AttributeExpr{Type: expr.String},
				ElemType: &expr.AttributeExpr{Type: expr.String},
			}}},
			{Name: "object", Attribute: &expr.AttributeExpr{Type: &expr.Object{}}},
			{Name: "string", Attribute: &expr.AttributeExpr{Type: expr.String}},
		},
	}
}
