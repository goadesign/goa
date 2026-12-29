// This file runs generated gRPC code that sends attributes of a result type with
// views as response headers and trailers.
package codegen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestViewedResultMetadata sends one result through the generated response
// encoder and decoder with each view. The test compiles one module because the
// encoder, the decoder, and the views package must agree on the Go type of every
// header and trailer.
func TestViewedResultMetadata(t *testing.T) {
	root := expr.RunDSL(t, viewedMetadataDSL)
	generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
	plans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlans[0].Link())
	require.NoError(t, plans[0].Link())
	directory := renderProtobufMethodServer(t, plans[0], servicePlans)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "views_test.go"), []byte(viewedMetadataRuntimeTest), 0o600))
	compileProtobufDescriptorModule(t, directory)
}

// viewedMetadataDSL returns required attributes, attributes with default values,
// and named types as headers and trailers. The tiny view includes none of them.
func viewedMetadataDSL() {
	label := d.Type("Label", d.String)
	job := d.ResultType("application/vnd.job", func() {
		d.TypeName("Job")
		d.Attributes(func() {
			d.Field(1, "state", d.String)
			d.Attribute("attempts", d.Int, func() {
				d.Minimum(1)
				d.Default(2)
			})
			d.Attribute("label", label)
			d.Attribute("codes", d.ArrayOf(d.Int), func() {
				d.MinLength(1)
			})
			d.Attribute("tags", d.ArrayOf(label), func() {
				d.Default([]string{"none"})
			})
			d.Attribute("retries", d.Int, func() {
				d.Minimum(1)
				d.Default(3)
			})
			d.Attribute("digest", d.Bytes, func() {
				d.MinLength(1)
			})
			d.Attribute("mode", d.Any, func() {
				d.Enum("fast", "slow")
				d.Default("slow")
			})
			d.Required("state", "attempts", "label", "codes", "digest")
		})
		d.View("default", func() {
			for _, name := range []string{"state", "attempts", "label", "codes", "tags", "retries", "digest", "mode"} {
				d.Attribute(name)
			}
		})
		d.View("tiny", func() {
			d.Attribute("state")
		})
	})
	d.Service("jobs", func() {
		d.Method("show", func() {
			d.Result(job)
			d.GRPC(func() {
				d.Response(d.CodeOK, func() {
					d.Headers(func() {
						d.Attribute("attempts")
						d.Attribute("label")
						d.Attribute("codes")
						d.Attribute("digest")
					})
					d.Trailers(func() {
						d.Attribute("tags")
						d.Attribute("retries")
						d.Attribute("mode")
					})
				})
			})
		})
	})
}

const viewedMetadataRuntimeTest = `package views_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	genclient "generated.local/gen/grpc/jobs/client"
	genserver "generated.local/gen/grpc/jobs/server"
	genjobs "generated.local/gen/jobs"
)

// show returns what a client decodes when a server sends result with view. The
// edit function can change the headers and trailers in between.
func show(t *testing.T, result *genjobs.Job, view string, edit func(headers, trailers metadata.MD)) (any, error) {
	t.Helper()
	headers, trailers := metadata.MD{}, metadata.MD{}
	message, err := genserver.EncodeShowResponse(context.Background(), genjobs.NewViewedJob(result, view), &headers, &trailers)
	require.NoError(t, err)
	edit(headers, trailers)
	return genclient.DecodeShowResponse(context.Background(), message, headers, trailers)
}

func TestViews(t *testing.T) {
	job := func() *genjobs.Job {
		return &genjobs.Job{
			State:    "running",
			Attempts: 7,
			Label:    "blue",
			Codes:    []int{1, 2},
			Tags:     []genjobs.Label{"a", "b"},
			Retries:  5,
			Digest:   []byte("abc"),
			Mode:     "fast",
		}
	}
	keep := func(headers, trailers metadata.MD) {}

	t.Run("every attribute", func(t *testing.T) {
		decoded, err := show(t, job(), "default", keep)
		require.NoError(t, err)
		require.Equal(t, job(), decoded)
	})
	t.Run("view without the attributes", func(t *testing.T) {
		decoded, err := show(t, job(), "tiny", func(headers, trailers metadata.MD) {
			require.Equal(t, metadata.MD{"goa-view": {"tiny"}}, headers)
			require.Empty(t, trailers)
		})
		require.NoError(t, err)
		require.Equal(t, &genjobs.Job{State: "running"}, decoded)
	})
	t.Run("trailers with default values are absent", func(t *testing.T) {
		decoded, err := show(t, job(), "default", func(_, trailers metadata.MD) {
			trailers.Delete("tags")
			trailers.Delete("retries")
			trailers.Delete("mode")
		})
		require.NoError(t, err)
		want := job()
		want.Tags, want.Retries, want.Mode = []genjobs.Label{"none"}, 3, "slow"
		require.Equal(t, want, decoded)
	})
	for _, name := range []string{"attempts", "label", "codes", "digest"} {
		t.Run("required header is absent/"+name, func(t *testing.T) {
			_, err := show(t, job(), "default", func(headers, _ metadata.MD) {
				headers.Delete(name)
			})
			require.ErrorContains(t, err, "\""+name+"\" is missing from")
		})
	}
	t.Run("invalid values", func(t *testing.T) {
		_, err := show(t, job(), "default", func(headers, trailers metadata.MD) {
			headers.Set("attempts", "0")
			headers.Set("digest", "")
			trailers.Set("retries", "many")
			trailers.Set("mode", "idle")
		})
		require.ErrorContains(t, err, "length of digest must be at least 1")
		require.ErrorContains(t, err, "value of mode must be one of")
		require.ErrorContains(t, err, "attempts must be greater or equal than 1")
		require.ErrorContains(t, err, "invalid value \"many\" for \"retries\"")
	})
}
`
