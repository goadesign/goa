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
		{
			name: "explicit tag on a referenced field redefined as an object",
			design: func() {
				base := dsl.Type("Base", func() {
					dsl.Attribute("cost", dsl.Any, custom)
				})
				currency := dsl.Type("Currency", func() {
					dsl.Attribute("code", dsl.String)
				})
				dsl.Type("Product", func() {
					dsl.Reference(base)
					dsl.Attribute("cost", currency, custom)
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

func TestInheritedFieldTypeOverride(t *testing.T) {
	for _, test := range []struct {
		name            string
		inherit         func(expr.DataType)
		finalCostObject bool
	}{
		{"reference", dsl.Reference, true},
		{"extend", dsl.Extend, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := expr.RunDSL(t, func() {
				base := dsl.Type("Base", func() {
					dsl.Attribute("cost", dsl.Any, func() {
						dsl.Meta("struct:field:type", "currency.Amount", "example.com/currency")
					})
					dsl.Attribute("label", dsl.String, func() {
						dsl.Meta("struct:field:type", "model.Label", "example.com/model")
					})
				})
				currency := dsl.Type("Currency", func() {
					dsl.Attribute("code", dsl.String)
				})
				dsl.Service("Products", func() {
					dsl.Method("create", func() {
						dsl.Payload(func() {
							test.inherit(base)
							dsl.Attribute("cost", currency)
							dsl.Attribute("label", dsl.String)
						})
					})
				})
			})
			payload := root.Service("Products").Method("create").Payload
			cost := payload.Find("cost")
			require.Equal(t, test.finalCostObject, expr.IsObject(cost.Type))
			if test.finalCostObject {
				require.NotContains(t, cost.Meta, "struct:field:type")
			} else {
				require.Equal(t, []string{"currency.Amount", "example.com/currency"}, cost.Meta["struct:field:type"])
			}
			require.Equal(t, []string{"model.Label", "example.com/model"}, payload.Find("label").Meta["struct:field:type"])
			require.Equal(t, []string{"currency.Amount", "example.com/currency"}, root.UserType("Base").Attribute().Find("cost").Meta["struct:field:type"])
		})
	}
}
