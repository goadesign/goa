package expr

import "testing"

func TestPrimitiveHash(t *testing.T) {
	cases := map[string]Primitive{
		"boolean": Boolean,
		"int":     Int,
		"int32":   Int32,
		"int64":   Int64,
		"uint":    UInt,
		"uint32":  UInt32,
		"uint64":  UInt64,
		"float32": Float32,
		"float64": Float64,
		"string":  String,
		"bytes":   Bytes,
		"any":     Any,
	}
	for k, p := range cases {
		if actual := Hash(p, true, false, false); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
		if actual := Hash(p, true, false, true); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
		if actual := Hash(p, true, true, false); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
		if actual := Hash(p, true, true, true); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
		if actual := Hash(p, false, false, false); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
		if actual := Hash(p, false, false, true); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
		if actual := Hash(p, false, true, false); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
		if actual := Hash(p, false, true, true); k != actual {
			t.Errorf("%s: got %#v, expected %#v", k, actual, k)
		}
	}
}

func TestObjectHash(t *testing.T) {
	var (
		attributeInt            = &AttributeExpr{Type: Int}
		attributeString         = &AttributeExpr{Type: String}
		attributeArray          = &AttributeExpr{Type: &Array{ElemType: attributeString}}
		attributeMap            = &AttributeExpr{Type: &Map{KeyType: attributeInt, ElemType: attributeString}}
		userType                = &UserTypeExpr{AttributeExpr: attributeString, TypeName: "ut"}
		namedAttributePrimitive = &NamedAttributeExpr{Name: "foo", Attribute: attributeInt}
		namedAttributeArray     = &NamedAttributeExpr{Name: "bar", Attribute: attributeArray}
		namedAttributeMap       = &NamedAttributeExpr{Name: "baz", Attribute: attributeMap}
		namedAttributeUserType  = &NamedAttributeExpr{Name: "quux", Attribute: &AttributeExpr{Type: userType}}
		attributeUnion          = &AttributeExpr{Type: &Union{TypeName: "quuuux", Values: []*NamedAttributeExpr{namedAttributePrimitive}}}
		namedAttributeUnion     = &NamedAttributeExpr{Name: "qux", Attribute: attributeUnion}
	)
	cases := map[string]struct {
		object   Object
		expected string
	}{
		"nil": {
			object:   nil,
			expected: "_o_",
		},
		"single attribute": {
			object:   Object{namedAttributePrimitive},
			expected: "_o_-foo/int",
		},
		"multiple attributes": {
			object: Object{
				namedAttributePrimitive,
				namedAttributeArray,
				namedAttributeMap,
				namedAttributeUnion,
				namedAttributeUserType,
			},
			expected: "_o_-bar/_a_string-baz/_m_int:string-foo/int-quux/_t_ut-qux/_u_quuuux_*_foo_|_int",
		},
	}

	for k, tc := range cases {
		t.Run(k, func(t *testing.T) {
			if actual := Hash(&tc.object, true, false, true); actual != tc.expected {
				t.Errorf("got %#v, expected %#v", actual, tc.expected)
			}
		})
	}
}

// TestHashFieldTagsRepeats checks that hashing one type many times gives one
// result when a field and its type carry several "struct:field" settings.
func TestHashFieldTagsRepeats(t *testing.T) {
	meta := MetaExpr{
		"struct:field:type": {"pkg.Name", "pkg"},
		"struct:field:name": {"Name"},
		"struct:tag:json":   {"name"},
	}
	named := &UserTypeExpr{AttributeExpr: &AttributeExpr{Type: String, Meta: meta}, TypeName: "ut"}
	object := &Object{{Name: "foo", Attribute: &AttributeExpr{Type: named, Meta: meta}}}
	const tags = "+struct:field:name[Name]+struct:field:type[pkg.Name pkg]"
	expected := "_o_-foo/_t_ut" + tags + "!string" + tags
	for range 100 {
		if actual := Hash(object, false, false, false); actual != expected {
			t.Fatalf("got %#v, expected %#v", actual, expected)
		}
	}
}
