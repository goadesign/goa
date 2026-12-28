package expr_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

func TestObjectFieldTypeOverride(t *testing.T) {
	custom := func() {
		dsl.Meta("struct:field:type", "currency.Amount", "example.com/currency")
	}
	for _, test := range []struct {
		name   string
		design func()
	}{
		{
			name: "named object field in an unused type",
			design: func() {
				currency := dsl.Type("Currency", func() {
					dsl.Attribute("code", dsl.String)
				})
				dsl.Type("Product", func() {
					dsl.Attribute("cost", currency, custom)
				})
			},
		},
		{
			name: "inline object field",
			design: func() {
				dsl.Service("Products", func() {
					dsl.Method("create", func() {
						dsl.Payload(func() {
							dsl.Attribute("cost", func() {
								custom()
								dsl.Attribute("code", dsl.String)
							})
						})
					})
				})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := expr.RunInvalidDSL(t, test.design)
			require.ErrorContains(t, err, "cost")
			require.ErrorContains(t, err, "struct:field:type cannot override an object type")
		})
	}

	t.Run("non-object attributes still validate", func(t *testing.T) {
		expr.RunDSL(t, func() {
			dsl.Type("Product", func() {
				dsl.Attribute("cost", dsl.Any, custom)
				dsl.Attribute("label", dsl.String, func() {
					dsl.Meta("struct:field:type", "string")
				})
				dsl.Attribute("labels", dsl.ArrayOf(dsl.String), func() {
					dsl.Meta("struct:field:type", "[]string")
				})
				dsl.Attribute("counts", dsl.MapOf(dsl.String, dsl.Int), func() {
					dsl.Meta("struct:field:type", "map[string]int")
				})
			})
		})
	})
}
