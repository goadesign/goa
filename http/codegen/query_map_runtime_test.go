// This file renders an HTTP client and server for a service whose only text
// parsing is the decoding of a map query parameter. The generated test
// compiles both packages and sends the map through them.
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

// TestGeneratedMapQueryRoundTrip checks that a map query parameter compiles
// without help from other endpoints and reaches the service unchanged.
func TestGeneratedMapQueryRoundTrip(t *testing.T) {
	root := expr.RunDSL(t, mapQueryRoundTripDSL)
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
	testPath := filepath.Join(directory, "gen", "http", "query_map", "roundtrip_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedMapQueryTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/query_map")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated query map test:\n%s", output)
}

// mapQueryRoundTripDSL defines a single method with a map query parameter,
// so no other endpoint adds the packages used by its decoder.
func mapQueryRoundTripDSL() {
	dsl.Service("query_map", func() {
		dsl.Method("find", func() {
			dsl.Payload(func() {
				dsl.Attribute("filter", dsl.MapOf(dsl.String, dsl.Int))
			})
			dsl.Result(dsl.MapOf(dsl.String, dsl.Int))
			dsl.HTTP(func() {
				dsl.GET("/find")
				dsl.Param("filter")
			})
		})
	})
}

const generatedMapQueryTest = `package query_map

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	client "generated.local/gen/http/query_map/client"
	server "generated.local/gen/http/query_map/server"
	querymap "generated.local/gen/query_map"
	goahttp "goa.design/goa/v3/http"
)

func TestMapQuery(t *testing.T) {
	endpoints := &querymap.Endpoints{Find: func(_ context.Context, v any) (any, error) {
		return v.(*querymap.FindPayload).Filter, nil
	}}
	mux := goahttp.NewMuxer()
	server.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
	backend := httptest.NewServer(mux)
	defer backend.Close()

	c := client.NewClient("http", strings.TrimPrefix(backend.URL, "http://"), http.DefaultClient,
		goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
	want := map[string]int{"min": 1, "max": 9}
	got, err := c.Find()(context.Background(), &querymap.FindPayload{Filter: want})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
`
