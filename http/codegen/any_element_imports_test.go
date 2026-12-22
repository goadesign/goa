// These tests check that HTTP codecs import fmt when they write a value of
// type Any, whose text form has no strconv function.
package codegen

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestHTTPAnyElementImports checks the planned imports of both codecs and
// compiles each design on its own, so another endpoint cannot supply the
// missing import.
func TestHTTPAnyElementImports(t *testing.T) {
	values := func() {
		dsl.Attribute("value", dsl.Any)
	}
	custom := func() {
		dsl.Attribute("value", dsl.Any, func() {
			dsl.Meta("struct:field:type", "string")
		})
	}
	lists := func() {
		dsl.Attribute("value", dsl.ArrayOf(dsl.Any))
	}
	tests := []struct {
		name   string
		fields func()
		http   func()
		client bool
		server bool
	}{
		{name: "query", fields: values, client: true, http: func() {
			dsl.Param("value")
		}},
		{name: "query_array", fields: lists, client: true, http: func() {
			dsl.Param("value")
		}},
		{name: "request_header", fields: values, client: true, http: func() {
			dsl.Header("value")
		}},
		{name: "request_header_array", fields: lists, client: true, http: func() {
			dsl.Header("value")
		}},
		{name: "request_cookie", fields: values, client: true, http: func() {
			dsl.Cookie("value")
		}},
		{name: "query_custom_type", fields: custom, client: true, http: func() {
			dsl.Param("value")
		}},
		{name: "request_header_custom_type", fields: custom, client: true, http: func() {
			dsl.Header("value")
		}},
		{name: "request_cookie_custom_type", fields: custom, client: true, http: func() {
			dsl.Cookie("value")
		}},
		{name: "response_header", fields: values, server: true, http: func() {
			dsl.Response(dsl.StatusOK, func() {
				dsl.Header("value")
			})
		}},
		{name: "response_header_array", fields: lists, server: true, http: func() {
			dsl.Response(dsl.StatusOK, func() {
				dsl.Header("value")
			})
		}},
		{name: "response_cookie", fields: values, server: true, http: func() {
			dsl.Response(dsl.StatusOK, func() {
				dsl.Cookie("value")
			})
		}},
		{name: "body", fields: values, http: func() {}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := expr.RunDSL(t, func() {
				dsl.Service("events", func() {
					dsl.Method("list", func() {
						dsl.Payload(test.fields)
						dsl.Result(test.fields)
						dsl.HTTP(func() {
							dsl.POST("/events")
							test.http()
						})
					})
				})
			})
			plan := linkedHTTPPlanForRoot(t, root)
			clientImports := plannedHTTPFileImports(t, plan.ClientFiles(), "/client/encode_decode.go")
			require.Equal(t, test.client, slices.Contains(clientImports, "fmt"))
			serverImports := plannedHTTPFileImports(t, plan.ServerFiles(), "/server/encode_decode.go")
			require.Equal(t, test.server, slices.Contains(serverImports, "fmt"))

			files, err := service.Files(plan.servicePlan)
			require.NoError(t, err)
			files = append(files, plan.ClientFiles()...)
			files = append(files, plan.ClientTypeFiles()...)
			files = append(files, plan.ServerFiles()...)
			files = append(files, plan.ServerTypeFiles()...)
			files = append(files, plan.PathFiles()...)
			runGeneratedMixedSSECompile(t, files, "./gen/...")
		})
	}
}
