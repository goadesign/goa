// This file renders an HTTP client and server whose response headers are
// arrays. The generated test checks that the client receives the elements
// that the service returned.
package codegen

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	goacodegen "goa.design/goa/v3/codegen"
	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

// TestGeneratedResponseHeaderArrayRoundTrip checks arrays with several
// elements, an empty array, and a default used in place of a nil array.
func TestGeneratedResponseHeaderArrayRoundTrip(t *testing.T) {
	root := expr.RunDSL(t, responseHeaderArrayRoundTripDSL)
	generation, err := goacodegen.NewGeneration("generated.local/gen", []eval.Root{root})
	require.NoError(t, err)
	servicePlan, err := service.NewPlan(root, generation, expr.NewExampleGenerator(root.API.RandomizerFactory))
	require.NoError(t, err)
	httpPlans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlan})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlan.Link())
	require.NoError(t, httpPlans[0].Link())

	serviceFiles, err := service.Files(servicePlan)
	require.NoError(t, err)
	files := slices.Clone(serviceFiles)
	files = append(files, httpPlans[0].ServerFiles()...)
	files = append(files, httpPlans[0].ServerTypeFiles()...)
	files = append(files, httpPlans[0].ClientFiles()...)
	files = append(files, httpPlans[0].ClientTypeFiles()...)
	files = append(files, httpPlans[0].PathFiles()...)

	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	testPath := filepath.Join(directory, "gen", "http", "response_header_array", "roundtrip_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedResponseHeaderArrayTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/response_header_array")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated response header array test:\n%s", output)
}

// responseHeaderArrayRoundTripDSL defines response headers holding text,
// numbers and a default value.
func responseHeaderArrayRoundTripDSL() {
	fields := func() {
		dsl.Attribute("names", dsl.ArrayOf(dsl.String))
		dsl.Attribute("sizes", dsl.ArrayOf(dsl.Int))
		dsl.Attribute("roles", dsl.ArrayOf(dsl.String), func() {
			dsl.Default([]string{"reader", "writer"})
		})
		dsl.Required("names")
	}
	dsl.Service("response_header_array", func() {
		dsl.Method("echo", func() {
			dsl.Payload(fields)
			dsl.Result(fields)
			dsl.HTTP(func() {
				dsl.POST("/echo")
				dsl.Response(dsl.StatusNoContent, func() {
					dsl.Header("names:X-Names")
					dsl.Header("sizes:X-Sizes")
					dsl.Header("roles:X-Roles")
				})
			})
		})
	})
}

const generatedResponseHeaderArrayTest = `package response_header_array

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	client "generated.local/gen/http/response_header_array/client"
	server "generated.local/gen/http/response_header_array/server"
	headerarray "generated.local/gen/response_header_array"
	goahttp "goa.design/goa/v3/http"
)

func TestResponseHeaderArray(t *testing.T) {
	var result *headerarray.EchoResult
	endpoints := &headerarray.Endpoints{Echo: func(context.Context, any) (any, error) {
		return result, nil
	}}
	mux := goahttp.NewMuxer()
	server.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
	backend := httptest.NewServer(mux)
	defer backend.Close()
	c := client.NewClient("http", strings.TrimPrefix(backend.URL, "http://"), http.DefaultClient,
		goahttp.RequestEncoder, goahttp.ResponseDecoder, false)

	defaults := []string{"reader", "writer"}
	cases := []struct {
		name   string
		result headerarray.EchoResult
		want   headerarray.EchoResult
	}{
		{
			name:   "several elements",
			result: headerarray.EchoResult{Names: []string{"a", "b, c"}, Sizes: []int{1, 2, 3}, Roles: []string{"x", "y"}},
			want:   headerarray.EchoResult{Names: []string{"a", "b, c"}, Sizes: []int{1, 2, 3}, Roles: []string{"x", "y"}},
		},
		{
			name:   "default",
			result: headerarray.EchoResult{Names: []string{"a"}},
			want:   headerarray.EchoResult{Names: []string{"a"}, Roles: defaults},
		},
		{
			// An empty required array still sends the header, which tells the
			// client that the value is present.
			name:   "empty",
			result: headerarray.EchoResult{Names: []string{}},
			want:   headerarray.EchoResult{Names: []string{""}, Roles: defaults},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result = &tc.result
			got, err := c.Echo()(context.Background(), &headerarray.EchoPayload{Names: []string{}})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, &tc.want) {
				t.Fatalf("got %+v, want %+v", got, &tc.want)
			}
		})
	}
}
`
