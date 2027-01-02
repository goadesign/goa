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
	namedExtra := d.Type("Extra", d.Any)
	namedDigest := d.Type("Digest", d.Bytes)
	customDigest := d.Type("CustomDigest", d.Bytes, func() {
		d.Meta("struct:field:type", "string")
	})
	payloadFields := func() {
		d.Field(1, "extra", d.Any)
		d.Field(2, "digest", d.Bytes)
		d.Field(3, "note", d.Any)
		d.Field(4, "token", d.Bytes)
		d.Field(5, "namedExtra", namedExtra)
		d.Field(6, "namedDigest", namedDigest)
		d.Field(7, "customExtra", d.Bytes, func() {
			d.Meta("struct:field:type", "string")
		})
		d.Field(8, "customDigest", customDigest)
		d.Required("note", "token")
	}
	resultFields := func() {
		d.Field(1, "headerExtra", d.Any)
		d.Field(2, "headerDigest", d.Bytes)
		d.Field(3, "headerNote", d.Any)
		d.Field(4, "headerToken", d.Bytes)
		d.Field(5, "trailerExtra", d.Any)
		d.Field(6, "trailerDigest", d.Bytes)
		d.Field(7, "trailerNote", d.Any)
		d.Field(8, "trailerToken", d.Bytes)
		d.Field(9, "headerNamedExtra", namedExtra)
		d.Field(10, "headerNamedDigest", namedDigest)
		d.Field(11, "trailerNamedExtra", namedExtra)
		d.Field(12, "trailerNamedDigest", namedDigest)
		d.Required("headerNote", "headerToken", "trailerNote", "trailerToken")
	}
	d.Service("jobs", func() {
		d.Method("show", func() {
			d.Payload(payloadFields)
			d.Result(resultFields)
			d.GRPC(func() {
				d.Metadata(func() {
					d.Attribute("extra")
					d.Attribute("digest")
					d.Attribute("namedExtra")
					d.Attribute("namedDigest")
					d.Attribute("customExtra")
					d.Attribute("customDigest")
					d.Attribute("note")
					d.Attribute("token")
				})
				d.Response(d.CodeOK, func() {
					d.Headers(func() {
						d.Attribute("headerExtra")
						d.Attribute("headerDigest")
						d.Attribute("headerNamedExtra")
						d.Attribute("headerNamedDigest")
						d.Attribute("headerNote")
						d.Attribute("headerToken")
					})
					d.Trailers(func() {
						d.Attribute("trailerExtra")
						d.Attribute("trailerDigest")
						d.Attribute("trailerNamedExtra")
						d.Attribute("trailerNamedDigest")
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
			CustomExtra:  "custom",
			CustomDigest: "custom-digest",
			Note:         "keep",
			Token:        []byte("keep"),
		}, &md)
		require.NoError(t, err)
		require.Empty(t, md.Get("extra"))
		require.Empty(t, md.Get("digest"))
		require.Empty(t, md.Get("namedExtra"))
		require.Empty(t, md.Get("namedDigest"))
		require.Equal(t, []string{"custom"}, md.Get("customExtra"))
		require.Equal(t, []string{"custom-digest"}, md.Get("customDigest"))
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
		require.Empty(t, headers.Get("headerExtra"))
		require.Empty(t, headers.Get("headerDigest"))
		require.Empty(t, headers.Get("headerNamedExtra"))
		require.Empty(t, headers.Get("headerNamedDigest"))
		require.Equal(t, []string{"keep"}, headers.Get("headerNote"))
		require.Equal(t, []string{"keep"}, headers.Get("headerToken"))
		require.Empty(t, trailers.Get("trailerExtra"))
		require.Empty(t, trailers.Get("trailerDigest"))
		require.Empty(t, trailers.Get("trailerNamedExtra"))
		require.Empty(t, trailers.Get("trailerNamedDigest"))
		require.Equal(t, []string{"keep"}, trailers.Get("trailerNote"))
		require.Equal(t, []string{"keep"}, trailers.Get("trailerToken"))
	})
}
`
