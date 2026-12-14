// These benchmarks measure retaining named values and looking up their fields.
package codegen

import (
	"fmt"
	"testing"

	"goa.design/goa/v3/expr"
)

func BenchmarkGoTypeLayoutLookups(b *testing.B) {
	for _, size := range []int{64, 512} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			object := make(expr.Object, 0, size)
			for index := range size {
				object = append(object, &expr.NamedAttributeExpr{Name: fmt.Sprintf("field%d", index), Attribute: &expr.AttributeExpr{Type: expr.String}})
			}
			plan, err := PlanGoType(&expr.AttributeExpr{Type: &object}, GoTypePlanOptions{Owner: "example.test/service"})
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				resolver := &goTypeLayoutAttributor{
					walk:   &goTypeLayoutWalk{visited: make(map[*GoTypePlan]struct{})},
					layout: plan.Link("example.test/service", nil),
				}
				for _, field := range object {
					for range 4 {
						if len(resolver.findAll(field.Attribute)) != 1 {
							b.Fatal("field occurrence missing")
						}
					}
				}
			}
		})
	}
}

func BenchmarkPlanGoTypeSharedNamedValues(b *testing.B) {
	const owner = "example.test/service"
	for _, depth := range []int{4, 12} {
		b.Run(fmt.Sprint(depth), func(b *testing.B) {
			value := &expr.AttributeExpr{Type: expr.String}
			for level := range depth {
				named := &expr.UserTypeExpr{
					TypeName: fmt.Sprintf("Observation%d", level),
					AttributeExpr: &expr.AttributeExpr{Type: &expr.Object{
						{Name: "first", Attribute: &expr.AttributeExpr{Type: value.Type}},
						{Name: "second", Attribute: &expr.AttributeExpr{Type: value.Type}},
					}},
				}
				value = &expr.AttributeExpr{Type: named}
			}
			options := GoTypePlanOptions{
				Owner:            owner,
				RetainNamedValue: true,
				Bind: func(request GoTypeBindingRequest) (GoTypeBinding, error) {
					return GoTypeBinding{Owner: owner, name: request.Attribute.Type.Name()}, nil
				},
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := PlanGoType(value, options); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
