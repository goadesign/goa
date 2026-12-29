// This file runs generated gRPC code that sends optional Any and Bytes
// attributes as request metadata, response headers, and response trailers.
package codegen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestOptionalNilMetadataIsNotSent checks that an unset Any or Bytes attribute
// is left out of the metadata. Both can be nil without being pointers, so the
// encoder used to send them as "<nil>" and an empty string.
func TestOptionalNilMetadataIsNotSent(t *testing.T) {
	root := expr.RunDSL(t, nilMetadataDSL)
	generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
	plans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlans[0].Link())
	require.NoError(t, plans[0].Link())
	directory := renderProtobufMethodServer(t, plans[0], servicePlans)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "nil_test.go"), []byte(nilMetadataRuntimeTest), 0o600))
	compileProtobufDescriptorModule(t, directory)
}

// nilMetadataDSL puts one optional and one required attribute of each type in
// the request metadata. The response uses different attributes for headers and
// trailers, because one attribute cannot be both.
func nilMetadataDSL() {
	fields := func() {
		d.Field(1, "extra", d.Any)
		d.Field(2, "digest", d.Bytes)
		d.Field(3, "note", d.Any)
		d.Field(4, "token", d.Bytes)
		d.Field(5, "headerExtra", d.Any)
		d.Field(6, "headerDigest", d.Bytes)
		d.Field(7, "headerNote", d.Any)
		d.Field(8, "headerToken", d.Bytes)
		d.Field(9, "trailerExtra", d.Any)
		d.Field(10, "trailerDigest", d.Bytes)
		d.Field(11, "trailerNote", d.Any)
		d.Field(12, "trailerToken", d.Bytes)
		d.Required("note", "token", "headerNote", "headerToken", "trailerNote", "trailerToken")
	}
	d.Service("jobs", func() {
		d.Method("show", func() {
			d.Payload(fields)
			d.Result(fields)
			d.GRPC(func() {
				d.Metadata(func() {
					d.Attribute("extra")
					d.Attribute("digest")
					d.Attribute("note")
					d.Attribute("token")
				})
				d.Response(d.CodeOK, func() {
					d.Headers(func() {
						d.Attribute("headerExtra")
						d.Attribute("headerDigest")
						d.Attribute("headerNote")
						d.Attribute("headerToken")
					})
					d.Trailers(func() {
						d.Attribute("trailerExtra")
						d.Attribute("trailerDigest")
						d.Attribute("trailerNote")
						d.Attribute("trailerToken")
					})
				})
			})
		})
	})
}

const nilMetadataRuntimeTest = `package nil_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	genclient "generated.local/gen/grpc/jobs/client"
	genserver "generated.local/gen/grpc/jobs/server"
	genjobs "generated.local/gen/jobs"
)

func TestUnsetValues(t *testing.T) {
	t.Run("request", func(t *testing.T) {
		md := metadata.MD{}
		_, err := genclient.EncodeShowRequest(context.Background(), &genjobs.ShowPayload{
			Note:  "keep",
			Token: []byte("keep"),
		}, &md)
		require.NoError(t, err)
		require.NotContains(t, md, "extra")
		require.NotContains(t, md, "digest")
		require.Equal(t, []string{"keep"}, md.Get("note"))
		require.Equal(t, []string{"keep"}, md.Get("token"))
	})

	t.Run("response", func(t *testing.T) {
		headers, trailers := metadata.MD{}, metadata.MD{}
		_, err := genserver.EncodeShowResponse(context.Background(), &genjobs.ShowResult{
			HeaderNote:    "keep",
			HeaderToken:   []byte("keep"),
			TrailerNote:   "keep",
			TrailerToken:  []byte("keep"),
		}, &headers, &trailers)
		require.NoError(t, err)
		require.NotContains(t, headers, "headerExtra")
		require.NotContains(t, headers, "headerDigest")
		require.Equal(t, []string{"keep"}, headers.Get("headerNote"))
		require.Equal(t, []string{"keep"}, headers.Get("headerToken"))
		require.NotContains(t, trailers, "trailerExtra")
		require.NotContains(t, trailers, "trailerDigest")
		require.Equal(t, []string{"keep"}, trailers.Get("trailerNote"))
		require.Equal(t, []string{"keep"}, trailers.Get("trailerToken"))
	})
}
`
