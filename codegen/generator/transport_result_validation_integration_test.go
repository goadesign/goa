package generator

import (
	"testing"

	d "goa.design/goa/v3/dsl"
)

// TestPlainResultTransportValidation checks that a plain result validates the
// fields it sends, including nested result types inside collection wrappers.
func TestPlainResultTransportValidation(t *testing.T) {
	dir := generateViewedTransportModule(t, func() {
		d.API("transport-validation", func() {})
		detail := d.ResultType("application/vnd.transport-detail", func() {
			d.TypeName("Detail")
			d.Attributes(func() {
				d.Field(1, "code", d.String, func() { d.MinLength(2) })
				d.Field(2, "label", d.String)
			})
			d.View("compact", func() { d.Attribute("label") })
		})
		compact := func() { d.View("compact") }
		d.Service("details", func() {
			d.Method("show", func() {
				d.Result(func() {
					d.Field(1, "item", detail, compact)
					d.Field(2, "groups", d.ArrayOf(d.ArrayOf(detail, compact)))
					d.Field(3, "batches", d.ArrayOf(d.ArrayOf(d.ArrayOf(detail, compact)), func() {
						d.MinLength(1)
					}))
					d.Field(4, "items", d.ArrayOf(detail, compact))
				})
				d.HTTP(func() {
					d.GET("/details")
					d.Response(d.StatusOK)
				})
				d.GRPC(func() {})
			})
		})
	})
	writeGeneratedContractTest(t, dir, "wirechecks", plainResultTransportValidationTest)
	runGeneratedPackageTests(t, dir, "./wirechecks")
}

const plainResultTransportValidationTest = `package wirechecks_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	genclient "generated.local/gen/grpc/details/client"
	genpb "generated.local/gen/grpc/details/pb"
	httpclient "generated.local/gen/http/details/client"
	goahttp "goa.design/goa/v3/http"
)

func TestPlainResultChecksSentFields(t *testing.T) {
	invalid := "x"
	item := &genpb.Detail{Code: &invalid}
	group := &genpb.ArrayOfDetail{Field: []*genpb.Detail{item}}
	decodeHTTP := func(body string) (any, error) {
		response := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		return httpclient.DecodeShowResponse(goahttp.ResponseDecoder, false)(response)
	}
	for _, test := range []struct {
		name  string
		json  string
		proto *genpb.ShowResponse
	}{
		{"field", "{\"item\":{\"code\":\"x\"}}", &genpb.ShowResponse{Item: item}},
		{"items", "{\"items\":[{\"code\":\"x\"}]}", &genpb.ShowResponse{Items: []*genpb.Detail{item}}},
		{"groups", "{\"groups\":[[{\"code\":\"x\"}]]}", &genpb.ShowResponse{Groups: []*genpb.ArrayOfDetail{group}}},
		{"batches", "{\"batches\":[[[{\"code\":\"x\"}]]]}", &genpb.ShowResponse{
			Batches: []*genpb.ArrayOfArrayOfDetail{{Field: []*genpb.ArrayOfDetail{group}}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeHTTP(test.json)
			require.ErrorContains(t, err, "must be at least 2")
			_, err = genclient.DecodeShowResponse(context.Background(), test.proto, nil, nil)
			require.ErrorContains(t, err, "must be at least 2")
		})
	}
	_, err := decodeHTTP("{\"item\":{\"code\":\"ok\"}}")
	require.NoError(t, err)
	valid := "ok"
	_, err = genclient.DecodeShowResponse(context.Background(), &genpb.ShowResponse{Item: &genpb.Detail{Code: &valid}}, nil, nil)
	require.NoError(t, err)
}
`
