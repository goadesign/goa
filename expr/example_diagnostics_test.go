// These tests exercise source locations and typed errors through the evaluated DSL.
package expr_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	. "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

func TestExampleCallLocation(t *testing.T) {
	var expectedFile string
	var literalLine, blockLine int
	root := expr.RunDSL(t, func() {
		Type("Filter", func() {
			Attribute("Name", String)

			_, file, line, ok := runtime.Caller(0)
			Example(Val{"Name": "literal"})
			require.True(t, ok)
			expectedFile, literalLine = file, line+1
			if filepath.IsAbs(file) {
				expectedFile = filepath.Base(file)
			}

			_, _, line, ok = runtime.Caller(0)
			Example("block", func() {
				Value(Val{"Name": "block"})
			})
			require.True(t, ok)
			blockLine = line + 1
		})
	})

	examples := root.UserType("Filter").Attribute().UserExamples
	require.Len(t, examples, 2)
	for index, line := range []int{literalLine, blockLine} {
		require.Equal(t, expectedFile, examples[index].File)
		require.Equal(t, line, examples[index].Line)
	}
}

func TestUnknownExampleFieldDetails(t *testing.T) {
	for _, test := range []struct {
		name   string
		define func()
		path   string
		field  string
	}{
		{
			name: "nested object",
			define: func() {
				Attribute("Items", ArrayOf("Item"))
				Example("nested", Val{"Items": []Val{{"item_id": "a"}}})
			},
			path:  `payload - example value field "Items" element 0`,
			field: "item_id",
		},
		{
			name: "tagged union wrapper",
			define: func() {
				OneOf("Target", func() { Attribute("ByID", String) })
				Example("tagged", Val{"Target": Val{"type": "ByID", "value": "a", "typo": true}})
			},
			path:  `payload - example value field "Target"`,
			field: "typo",
		},
		{
			name: "untagged union example",
			define: func() {
				OneOf("Target", func() {
					Meta("oneof:json:untagged")
					Attribute("ByID", func() { Attribute("ID", String) })
					Attribute("Text", String)
					Example("untagged", Val{"unknown": "a"})
				})
			},
			path:  `field Target - example value OneOf branch "ByID"`,
			field: "unknown",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := expr.RunInvalidDSL(t, func() {
				Type("Item", func() { Attribute("ID", String) })
				Service("Catalog", func() {
					Method("List", func() {
						Payload(test.define)
					})
				})
			})

			var validation *eval.ValidationErrors
			require.ErrorAs(t, err, &validation)
			require.Len(t, validation.Errors, 1)
			var unknown *expr.UnknownExampleFieldError
			require.ErrorAs(t, err, &unknown)
			require.Equal(t, test.path, unknown.AttributePath)
			require.Equal(t, test.field, unknown.Field)
			require.Equal(t, `service "Catalog" method "List"`, validation.Expressions[0].EvalName())
			require.Equal(t, test.path+` contains unknown field "`+test.field+`"`, unknown.Error())

			method := expr.Root.Service("Catalog").Method("List")
			attribute := method.Payload
			if test.name == "untagged union example" {
				attribute = attribute.Find("Target")
			}
			require.Same(t, attribute.UserExamples[0], unknown.Example)
		})
	}
}
