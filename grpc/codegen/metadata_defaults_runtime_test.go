// This file runs generated gRPC code that decodes metadata, headers, and
// trailers of attributes with default values.
package codegen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestMetadataDefaultValues runs every generated metadata decoder: requests,
// requests of older stream clients, response headers, and response trailers. The
// test compiles one module because the default values must be valid Go for the
// type of each decoded variable.
func TestMetadataDefaultValues(t *testing.T) {
	root := expr.RunDSL(t, metadataDefaultsDSL)
	generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
	plans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlans[0].Link())
	require.NoError(t, plans[0].Link())
	directory := renderProtobufMethodServer(t, plans[0], servicePlans)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "defaults_test.go"), []byte(metadataDefaultsRuntimeTest), 0o600))
	compileProtobufDescriptorModule(t, directory)
}

// metadataDefaultsDSL uses one type for all values. Its attributes have default
// values, except id, which is required, and note, which has none.
func metadataDefaultsDSL() {
	color := d.Type("Color", d.String, func() {
		d.Default("blue")
	})
	options := d.Type("Options", func() {
		d.Attribute("id", d.Int, func() {
			d.Default(9)
		})
		d.Attribute("limit", d.Int, func() {
			d.Minimum(1)
			d.Default(3)
		})
		d.Attribute("offset", d.Int64, func() {
			d.Default(20)
		})
		d.Attribute("ratio", d.Float64, func() {
			d.Default(1.5)
		})
		d.Attribute("fast", d.Boolean, func() {
			d.Default(true)
		})
		d.Attribute("order", d.String, func() {
			d.Default("by \"name\"")
		})
		d.Attribute("color", color)
		d.Attribute("codes", d.ArrayOf(d.Int), func() {
			d.MinLength(1)
			d.Default([]int{1, 2})
		})
		d.Attribute("tags", d.ArrayOf(color), func() {
			d.Default([]string{"a", "b"})
		})
		d.Attribute("raw", d.Bytes, func() {
			d.Default([]byte("xy"))
		})
		d.Attribute("extra", d.Any, func() {
			d.Default("none")
		})
		d.Attribute("ids", d.ArrayOf(d.UInt32))
		d.Attribute("note", d.String)
		d.Required("id")
	})
	names := []string{"id", "limit", "offset", "ratio", "fast", "order", "color", "codes", "tags", "raw", "extra", "ids", "note"}
	attributes := func(names []string) func() {
		return func() {
			for _, name := range names {
				d.Attribute(name)
			}
		}
	}
	d.Service("jobs", func() {
		d.Method("show", func() {
			d.Payload(options)
			d.Result(options)
			d.GRPC(func() {
				d.Metadata(attributes(names))
				d.Response(d.CodeOK, func() {
					d.Headers(attributes(names[:6]))
					d.Trailers(attributes(names[6:]))
				})
			})
		})
		d.Method("watch", func() {
			d.Meta("grpc:stream:compat", "v1")
			d.Payload(options)
			d.StreamingPayload(d.String)
			d.Result(d.String)
			d.GRPC(func() {
				d.Metadata(attributes(names))
			})
		})
	})
}

const metadataDefaultsRuntimeTest = `package defaults_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	genclient "generated.local/gen/grpc/jobs/client"
	genpb "generated.local/gen/grpc/jobs/pb"
	genserver "generated.local/gen/grpc/jobs/server"
	genjobs "generated.local/gen/jobs"
)

func TestDefaults(t *testing.T) {
	// The older stream client does not announce the current stream protocol in
	// the context, so the server reads its payload from the metadata.
	decoders := map[string]func(metadata.MD) (any, error){
		"request": func(md metadata.MD) (any, error) {
			return genserver.DecodeShowRequest(context.Background(), &genpb.ShowRequest{}, md)
		},
		"older stream client": func(md metadata.MD) (any, error) {
			return genserver.DecodeWatchRequest(context.Background(), nil, md)
		},
		"response": func(md metadata.MD) (any, error) {
			return genclient.DecodeShowResponse(context.Background(), &genpb.ShowResponse{}, md, md)
		},
	}
	for name, decode := range decoders {
		t.Run(name+"/absent", func(t *testing.T) {
			decoded, err := decode(metadata.Pairs("id", "1"))
			require.NoError(t, err)
			require.Equal(t, &genjobs.Options{
				ID:     1,
				Limit:  3,
				Offset: 20,
				Ratio:  1.5,
				Fast:   true,
				Order:  "by \"name\"",
				Color:  "blue",
				Codes:  []int{1, 2},
				Tags:   []genjobs.Color{"a", "b"},
				Raw:    []byte("xy"),
				Extra:  "none",
			}, decoded)
		})
		t.Run(name+"/zero values", func(t *testing.T) {
			decoded, err := decode(metadata.Pairs(
				"id", "0", "limit", "1", "offset", "0", "ratio", "0", "fast", "false", "order", "", "color", "",
				"codes", "0", "tags", "", "raw", "", "extra", "", "ids", "4294967295", "note", "",
			))
			require.NoError(t, err)
			note := ""
			require.Equal(t, &genjobs.Options{
				Limit: 1,
				Codes: []int{0},
				Tags:  []genjobs.Color{""},
				Raw:   []byte{},
				Extra: "",
				IDs:   []uint32{4294967295},
				Note:  &note,
			}, decoded)
		})
		t.Run(name+"/invalid", func(t *testing.T) {
			_, err := decode(metadata.Pairs("limit", "0", "offset", "many", "codes", "x"))
			require.ErrorContains(t, err, "\"id\" is missing from metadata")
			require.ErrorContains(t, err, "limit must be greater or equal than 1 but got value 0")
			require.ErrorContains(t, err, "invalid value \"many\" for \"offset\"")
			require.ErrorContains(t, err, "for \"codes\", must be a array of integers")
		})
	}
}
`
