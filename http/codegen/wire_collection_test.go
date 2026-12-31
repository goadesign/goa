// This file verifies that collecting shared HTTP definitions once preserves
// separate copied shapes, union declarations, and per-call transport policies.
package codegen

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/expr"
)

func TestWireCollectionSharedDefinition(t *testing.T) {
	choice := &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice", Values: []*expr.NamedAttributeExpr{
		{Name: "text", Attribute: &expr.AttributeExpr{Type: expr.String}},
	}}}
	leaf := &expr.UserTypeExpr{TypeName: "Leaf", UID: "leaf", AttributeExpr: &expr.AttributeExpr{Type: &expr.Object{
		{Name: "choice", Attribute: choice},
		{Name: "note", Attribute: &expr.AttributeExpr{Type: wireCatalogType("Note", "note", "value", false)}},
	}}}
	body := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "first", Attribute: &expr.AttributeExpr{Type: leaf}},
		{Name: "second", Attribute: &expr.AttributeExpr{Type: leaf}},
	}}
	catalog := newWireTypeCatalog()
	catalog.collect(body, wireResponseBody, wireTypePolicy{})
	require.Len(t, catalog.records, 2)
	require.Len(t, catalog.unionOccurrences, 1)
	require.Equal(t, []string{"LeafResponseBody"}, catalog.records[0].releasedNames)

	// A separate request collection must still add its spelling and validator,
	// even when the same definition was already collected for a response. Leaf
	// needs a second definition because each body role names its OneOf.
	catalog.collect(body, wireRequestBody, wireTypePolicy{validate: true})
	require.Len(t, catalog.records, 3)
	require.True(t, catalog.records[1].needsValidator)
	require.Equal(t, []string{"NoteRequestBody", "NoteResponseBody"}, catalog.records[1].releasedNames)
	require.False(t, catalog.records[0].needsValidator)
	require.Equal(t, []string{"LeafRequestBody"}, catalog.records[2].releasedNames)
	require.Len(t, catalog.unionOccurrences, 2)
	require.Equal(t, wireRequestBody, catalog.unionOccurrences[1].use.role)
}

func TestWireCollectionSeparateCopiesWithSharedOrigin(t *testing.T) {
	for _, changedShape := range []bool{false, true} {
		name := "equal shapes with distinct unions"
		if changedShape {
			name = "different descendant shapes"
		}
		t.Run(name, func(t *testing.T) {
			original := wireCatalogType("Parent", "parent", "value", false)
			first := expr.DupAtt(&expr.AttributeExpr{Type: original}).Type.(expr.UserType)
			second := expr.DupAtt(&expr.AttributeExpr{Type: original}).Type.(expr.UserType)
			require.Same(t, first.Origin(), second.Origin())
			sharedChild := wireCatalogType("Child", "child", "value", false)
			for index, copied := range []expr.UserType{first, second} {
				child := sharedChild
				if changedShape && index == 1 {
					child = wireCatalogType("OtherChild", "other-child", "value", false)
				}
				copied.SetAttribute(&expr.AttributeExpr{Type: &expr.Object{
					{Name: "choice", Attribute: &expr.AttributeExpr{Type: &expr.Union{TypeName: "Choice", Values: []*expr.NamedAttributeExpr{
						{Name: "child", Attribute: &expr.AttributeExpr{Type: child}},
					}}}},
				}})
			}
			body := &expr.AttributeExpr{Type: &expr.Object{
				{Name: "first", Attribute: &expr.AttributeExpr{Type: first}},
				{Name: "second", Attribute: &expr.AttributeExpr{Type: second}},
			}}
			catalog := newWireTypeCatalog()
			catalog.collect(body, wireResponseBody, wireTypePolicy{})
			require.Len(t, catalog.unionOccurrences, 2)
			firstUnion := catalog.unionOccurrences[0].attribute.AuthoredAttribute()
			secondUnion := catalog.unionOccurrences[1].attribute.AuthoredAttribute()
			require.NotSame(t, firstUnion, secondUnion)
			firstRecord := catalog.find(newWireTypeIdentity(&expr.AttributeExpr{Type: first}, wireAttribute, wireTypePolicy{}, wireUnionUse{role: wireResponseBody}, "Parent"))
			secondRecord := catalog.find(newWireTypeIdentity(&expr.AttributeExpr{Type: second}, wireAttribute, wireTypePolicy{}, wireUnionUse{role: wireResponseBody}, "Parent"))
			require.NotNil(t, firstRecord)
			require.NotNil(t, secondRecord)
			if !changedShape {
				require.Same(t, firstRecord, secondRecord)
			}
			if changedShape {
				names := make(map[string]bool)
				for _, record := range catalog.records {
					names[record.identity.preferred] = true
				}
				require.True(t, names["Child"])
				require.True(t, names["OtherChild"])
			}
		})
	}
}

// TestWireTypesIncludeCopyBelowItsOriginal checks that a copy of a type is
// collected and named when it is used only below the type it was copied from.
func TestWireTypesIncludeCopyBelowItsOriginal(t *testing.T) {
	ancestor := wireCatalogType("Ancestor", "ancestor", "value", false)
	copied := expr.DupAtt(&expr.AttributeExpr{Type: ancestor}).Type.(expr.UserType)
	childType := wireCatalogType("Child", "child", "value", false)
	child := &expr.AttributeExpr{Type: childType}
	copied.SetAttribute(&expr.AttributeExpr{Type: &expr.Object{{Name: "child", Attribute: child}}})
	ancestor.SetAttribute(&expr.AttributeExpr{Type: &expr.Object{
		{Name: "copy", Attribute: &expr.AttributeExpr{Type: copied}},
	}})
	body := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "ancestor", Attribute: &expr.AttributeExpr{Type: ancestor}},
	}}
	catalog, generation := testWireTypeCatalog(t)
	catalog.collect(body, wireResponseBody, wireTypePolicy{})
	linkTestWireTypeCatalog(t, generation, catalog)
	catalog.applyNames(body, wireResponseBody, wireTypePolicy{})
	require.NotNil(t, catalog.bindings[child])
	require.Equal(t, "ChildResponseBody", catalog.bindings[child].name)

	catalog.applyReleasedNames(body, wireTypePolicy{}, wireUnionUse{role: wireResponseBody}, make(map[expr.UserType]struct{}))
	require.Equal(t, []string{"ChildResponseBody"}, childType.Attribute().Meta["struct:type:name"])
}

// TestWireTypesNameRecursiveFieldOfViewedBody checks that a field referring
// back to a body written for one view gets the name of the whole type.
func TestWireTypesNameRecursiveFieldOfViewedBody(t *testing.T) {
	node := wireCatalogType("Node", "node", "value", false)
	next := &expr.AttributeExpr{Type: node}
	expr.AsObject(node).Set("next", next)
	body := &expr.AttributeExpr{Type: node}
	policy := wireTypePolicy{view: "tiny"}
	catalog, generation := testWireTypeCatalog(t)
	catalog.collect(body, wireResponseBody, policy)
	linkTestWireTypeCatalog(t, generation, catalog)
	require.Len(t, catalog.records, 2)
	catalog.applyNames(body, wireResponseBody, policy)
	require.Equal(t, "tiny", catalog.bindings[body].identity.policy.view)
	require.Empty(t, catalog.bindings[next].identity.policy.view)
}

// TestWireTypesEnterEachTypeOnce checks that types referring to each other are
// read once each, not once for every route between them.
func TestWireTypesEnterEachTypeOnce(t *testing.T) {
	const count = 5
	types := make([]*expr.UserTypeExpr, count)
	for index := range types {
		name := fmt.Sprintf("Type%d", index)
		types[index] = wireCatalogType(name, name, "value", false)
		expr.AsObject(types[index]).Set("choice", &expr.AttributeExpr{Type: &expr.Union{
			TypeName: name + "Choice",
			Values:   []*expr.NamedAttributeExpr{{Name: "text", Attribute: &expr.AttributeExpr{Type: expr.String}}},
		}})
	}
	for index, userType := range types {
		for other, field := range types {
			if other != index {
				expr.AsObject(userType).Set(fmt.Sprintf("field%d", other), &expr.AttributeExpr{Type: field})
			}
		}
	}
	body := &expr.AttributeExpr{Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: types[0]}}}
	policy := wireTypePolicy{}
	catalog, generation := testWireTypeCatalog(t)
	catalog.collect(body, wireResponseBody, policy)
	require.Len(t, catalog.unionOccurrences, count)

	linkTestWireTypeCatalog(t, generation, catalog)
	catalog.applyReleasedNames(body, policy, wireUnionUse{role: wireResponseBody}, make(map[expr.UserType]struct{}))
	for index, userType := range types {
		uses := count - 1
		if index == 0 {
			uses++ // the array element
		}
		require.Len(t, userType.Attribute().Meta["struct:type:name"], uses, userType.Name())
	}
}
