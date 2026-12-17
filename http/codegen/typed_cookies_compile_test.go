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

// TestHTTPTypedCookiesCompile checks request and response cookies that hold an
// integer or a named string type.
func TestHTTPTypedCookiesCompile(t *testing.T) {
	root := expr.RunDSL(t, func() {
		theme := dsl.Type("Theme", dsl.String)
		prefs := dsl.Type("Prefs", func() {
			dsl.Attribute("page_size", dsl.Int)
			dsl.Attribute("visits", dsl.Int)
			dsl.Attribute("theme", theme)
			dsl.Required("visits")
		})
		cookies := func() {
			dsl.Cookie("page_size")
			dsl.Cookie("visits")
			dsl.Cookie("theme")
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
