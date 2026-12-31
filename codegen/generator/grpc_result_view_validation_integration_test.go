package generator

import (
	"testing"

	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestGRPCViewedResultSiblingValidation sends two fields with the same wire
// type to the generated protobuf validator. Each field selects its own view.
func TestGRPCViewedResultSiblingValidation(t *testing.T) {
	dir := generateViewedTransportModule(t, func() {
		d.API("viewed-validation", func() {})
		detail := d.ResultType("application/vnd.viewed-detail", func() {
			d.TypeName("Detail")
			d.Attributes(func() {
				d.Field(1, "code", d.String, func() { d.MinLength(2) })
				d.Field(2, "label", d.String, func() { d.MinLength(2) })
			})
			d.View("compact", func() { d.Attribute("label") })
		})
		result := d.ResultType("application/vnd.viewed-siblings", func() {
			d.Attributes(func() {
				groups := func(view string) *expr.Array {
					return d.ArrayOf(d.ArrayOf(detail, func() { d.View(view) }), func() {
						d.MinLength(1)
					})
				}
				d.Field(1, "full", groups(expr.DefaultView))
				d.Field(2, "compact", groups("compact"))
			})
		})
		d.Service("details", func() {
			d.Method("show", func() {
				d.Result(result)
				d.GRPC(func() {})
			})
		})
	})
	writeGeneratedContractTest(t, dir, "wirechecks", grpcResultViewSiblingValidationTest)
	runGeneratedPackageTests(t, dir, "./wirechecks")
}

const grpcResultViewSiblingValidationTest = `package wirechecks_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	genclient "generated.local/gen/grpc/details/client"
	genpb "generated.local/gen/grpc/details/pb"
)

func TestViewedResultChecksEachSibling(t *testing.T) {
	invalid := "x"
	code := []*genpb.ArrayOfDetail{{Field: []*genpb.Detail{{Code: &invalid}}}}
	label := []*genpb.ArrayOfDetail{{Field: []*genpb.Detail{{Label: &invalid}}}}
	err := genclient.ValidateShowResponse(&genpb.ShowResponse{Full: code})
	require.ErrorContains(t, err, "elem.code")
	require.NoError(t, genclient.ValidateShowResponse(&genpb.ShowResponse{Compact: code}))
	err = genclient.ValidateShowResponse(&genpb.ShowResponse{Compact: label})
	require.ErrorContains(t, err, "elem.label")
}
`
