// This file checks that generated HTTP clients and servers compile when they
// write cookies whose values are not plain strings.
package codegen

import (
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestHTTPTypedCookiesCompile checks request and response cookies that hold
// non-string values, primitive payloads and results, a result type default and
// names that clash with identifiers in the generated encoders.
func TestHTTPTypedCookiesCompile(t *testing.T) {
	root := expr.RunDSL(t, func() {
		theme := dsl.Type("Theme", dsl.String)
		prefs := dsl.Type("Prefs", func() {
			dsl.Attribute("page_size", dsl.Int)
			dsl.Attribute("visits", dsl.Int)
			dsl.Attribute("theme", theme)
			dsl.Attribute("lang", theme)
			dsl.Attribute("enabled", dsl.Boolean)
			dsl.Attribute("ratio", dsl.Float64)
			dsl.Attribute("token", dsl.Bytes)
			dsl.Attribute("w", dsl.Int)
			dsl.Required("visits", "lang", "w")
		})
		page := dsl.ResultType("application/vnd.page", func() {
			dsl.Attribute("page_size", dsl.Int, func() {
				dsl.Default(20)
			})
		})
		cookies := func() {
			dsl.Cookie("page_size")
			dsl.Cookie("visits")
			dsl.Cookie("theme")
			dsl.Cookie("lang")
			dsl.Cookie("enabled")
			dsl.Cookie("ratio")
			dsl.Cookie("token")
			dsl.Cookie("w")
		}
		dsl.Service("prefs", func() {
			dsl.Method("save", func() {
				dsl.Payload(prefs)
				dsl.Result(prefs)
				dsl.HTTP(func() {
					dsl.POST("/prefs")
					cookies()
					dsl.Response(dsl.StatusOK, cookies)
				})
			})
			dsl.Method("page", func() {
				dsl.Result(page)
				dsl.HTTP(func() {
					dsl.GET("/page")
					dsl.Response(dsl.StatusOK, func() {
						dsl.Cookie("page_size")
					})
				})
			})
			dsl.Method("count", func() {
				dsl.Payload(dsl.Int)
				dsl.Result(dsl.Bytes)
				dsl.HTTP(func() {
					dsl.GET("/count")
					dsl.Cookie("count")
					dsl.Response(dsl.StatusOK, func() {
						dsl.Cookie("token")
					})
				})
			})
		})
	})
	plan := linkedHTTPPlanForRoot(t, root)
	files, err := service.Files(plan.servicePlan)
	require.NoError(t, err)
	files = append(files, plan.ClientFiles()...)
	files = append(files, plan.ClientTypeFiles()...)
	files = append(files, plan.ServerFiles()...)
	files = append(files, plan.ServerTypeFiles()...)
	files = append(files, plan.PathFiles()...)
	runGeneratedMixedSSECompile(t, files, "./gen/...")
}
