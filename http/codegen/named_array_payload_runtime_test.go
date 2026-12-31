// This file renders an HTTP service, server, client, and CLI whose non-body
// payloads are arrays or maps read from query parameters, path parameters, and
// headers. The generated test compiles every package and checks end-to-end
// client-to-server round trips and CLI payload builders.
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

func TestGeneratedNamedCollectionPayloadsRuntime(t *testing.T) {
	root := expr.RunDSL(t, namedCollectionPayloadsDSL)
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
	files = append(files, httpPlans[0].ClientCLIFiles()...)

	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	testPath := filepath.Join(directory, "gen", "http", "items", "roundtrip_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedNamedCollectionPayloadsTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "-count=1", "./...")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated named collection payload test:\n%s", output)
}

func namedCollectionPayloadsDSL() {
	label := dsl.Type("Label", dsl.String)
	count := dsl.Type("Count", dsl.Int)
	dsl.Service("items", func() {
		dsl.Method("query_labels", func() {
			dsl.Payload(dsl.ArrayOf(label))
			dsl.Result(dsl.ArrayOf(label))
			dsl.HTTP(func() {
				dsl.GET("/query-labels")
				dsl.Param("labels")
			})
		})
		dsl.Method("path_labels", func() {
			dsl.Payload(dsl.ArrayOf(label))
			dsl.Result(dsl.ArrayOf(label))
			dsl.HTTP(func() {
				dsl.GET("/path-labels/{labels}")
			})
		})
		dsl.Method("header_labels", func() {
			dsl.Payload(dsl.ArrayOf(label))
			dsl.Result(dsl.ArrayOf(label))
			dsl.HTTP(func() {
				dsl.GET("/header-labels")
				dsl.Header("labels:X-Labels")
			})
		})
		dsl.Method("header_strings", func() {
			dsl.Payload(dsl.ArrayOf(dsl.String))
			dsl.Result(dsl.ArrayOf(dsl.String))
			dsl.HTTP(func() {
				dsl.GET("/header-strings")
				dsl.Header("labels:X-Labels")
			})
		})
		dsl.Method("header_ints", func() {
			dsl.Payload(dsl.ArrayOf(dsl.Int))
			dsl.Result(dsl.ArrayOf(dsl.Int))
			dsl.HTTP(func() {
				dsl.GET("/header-ints")
				dsl.Header("counts:X-Counts")
			})
		})
		dsl.Method("query_counts", func() {
			dsl.Payload(dsl.ArrayOf(count))
			dsl.Result(dsl.ArrayOf(count))
			dsl.HTTP(func() {
				dsl.GET("/query-counts")
				dsl.Param("counts")
			})
		})
		dsl.Method("path_counts", func() {
			dsl.Payload(dsl.ArrayOf(count))
			dsl.Result(dsl.ArrayOf(count))
			dsl.HTTP(func() {
				dsl.GET("/path-counts/{counts}")
			})
		})
		dsl.Method("header_counts", func() {
			dsl.Payload(dsl.ArrayOf(count))
			dsl.Result(dsl.ArrayOf(count))
			dsl.HTTP(func() {
				dsl.GET("/header-counts")
				dsl.Header("counts:X-Counts")
			})
		})
		dsl.Method("query_string_label_map", func() {
			dsl.Payload(dsl.MapOf(dsl.String, label))
			dsl.Result(dsl.MapOf(dsl.String, label))
			dsl.HTTP(func() {
				dsl.GET("/query-string-label-map")
				dsl.Param("labels")
			})
		})
		dsl.Method("query_map", func() {
			dsl.Payload(dsl.MapOf(label, count))
			dsl.Result(dsl.MapOf(label, count))
			dsl.HTTP(func() {
				dsl.GET("/query-map")
				dsl.Param("filters")
			})
		})
	})
}

const generatedNamedCollectionPayloadsTest = `package items

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	client "generated.local/gen/http/items/client"
	server "generated.local/gen/http/items/server"
	svc "generated.local/gen/items"
	goahttp "goa.design/goa/v3/http"
)

func TestNamedCollectionPayloadsRoundTrip(t *testing.T) {
	endpoints := &svc.Endpoints{
		QueryLabels:         func(_ context.Context, v any) (any, error) { return v.([]svc.Label), nil },
		PathLabels:          func(_ context.Context, v any) (any, error) { return v.([]svc.Label), nil },
		HeaderLabels:        func(_ context.Context, v any) (any, error) { return v.([]svc.Label), nil },
		HeaderStrings:       func(_ context.Context, v any) (any, error) { return v.([]string), nil },
		HeaderInts:          func(_ context.Context, v any) (any, error) { return v.([]int), nil },
		QueryCounts:         func(_ context.Context, v any) (any, error) { return v.([]svc.Count), nil },
		PathCounts:          func(_ context.Context, v any) (any, error) { return v.([]svc.Count), nil },
		HeaderCounts:        func(_ context.Context, v any) (any, error) { return v.([]svc.Count), nil },
		QueryStringLabelMap: func(_ context.Context, v any) (any, error) { return v.(map[string]svc.Label), nil },
		QueryMap:            func(_ context.Context, v any) (any, error) { return v.(map[svc.Label]svc.Count), nil },
	}
	mux := goahttp.NewMuxer()
	server.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
	backend := httptest.NewServer(mux)
	defer backend.Close()

	c := client.NewClient("http", strings.TrimPrefix(backend.URL, "http://"), http.DefaultClient,
		goahttp.RequestEncoder, goahttp.ResponseDecoder, false)

	wantLabels := []svc.Label{"alpha", "beta"}
	for name, call := range map[string]func(context.Context, any) (any, error){
		"query_labels":  c.QueryLabels(),
		"path_labels":   c.PathLabels(),
		"header_labels": c.HeaderLabels(),
	} {
		got, err := call(context.Background(), wantLabels)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, wantLabels) {
			t.Errorf("%s: got %#v, want %#v", name, got, wantLabels)
		}
	}

	wantStrings := []string{"alpha", "beta"}
	gotStrings, err := c.HeaderStrings()(context.Background(), wantStrings)
	if err != nil {
		t.Fatalf("header_strings: %v", err)
	}
	if !reflect.DeepEqual(gotStrings, wantStrings) {
		t.Errorf("header_strings: got %#v, want %#v", gotStrings, wantStrings)
	}

	wantInts := []int{1, 42}
	gotInts, err := c.HeaderInts()(context.Background(), wantInts)
	if err != nil {
		t.Fatalf("header_ints: %v", err)
	}
	if !reflect.DeepEqual(gotInts, wantInts) {
		t.Errorf("header_ints: got %#v, want %#v", gotInts, wantInts)
	}

	wantCounts := []svc.Count{1, 42}
	for name, call := range map[string]func(context.Context, any) (any, error){
		"query_counts":  c.QueryCounts(),
		"path_counts":   c.PathCounts(),
		"header_counts": c.HeaderCounts(),
	} {
		got, err := call(context.Background(), wantCounts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, wantCounts) {
			t.Errorf("%s: got %#v, want %#v", name, got, wantCounts)
		}
	}

	wantStringLabelMap := map[string]svc.Label{"a": "alpha", "b": "beta"}
	gotStringLabelMap, err := c.QueryStringLabelMap()(context.Background(), wantStringLabelMap)
	if err != nil {
		t.Fatalf("query_string_label_map: %v", err)
	}
	if !reflect.DeepEqual(gotStringLabelMap, wantStringLabelMap) {
		t.Errorf("query_string_label_map: got %#v, want %#v", gotStringLabelMap, wantStringLabelMap)
	}

	wantMap := map[svc.Label]svc.Count{"alpha": 1, "beta": 2}
	gotMap, err := c.QueryMap()(context.Background(), wantMap)
	if err != nil {
		t.Fatalf("query_map: %v", err)
	}
	if !reflect.DeepEqual(gotMap, wantMap) {
		t.Errorf("query_map: got %#v, want %#v", gotMap, wantMap)
	}

	rawLabels := "[\"alpha\",\"beta\"]"
	for name, build := range map[string]func(*string) ([]svc.Label, error){
		"cli_query_labels":  client.BuildQueryLabelsPayload,
		"cli_path_labels":   client.BuildPathLabelsPayload,
		"cli_header_labels": client.BuildHeaderLabelsPayload,
	} {
		got, err := build(&rawLabels)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, wantLabels) {
			t.Errorf("%s: got %#v, want %#v", name, got, wantLabels)
		}
	}
}
`
