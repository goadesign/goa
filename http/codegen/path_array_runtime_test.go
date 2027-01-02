// This file renders an HTTP client and server whose path parameters are
// arrays. The generated test checks that every element survives the round
// trip, including the characters that separate or escape elements.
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

// TestGeneratedArrayPathRoundTrip checks path constructors and complete
// requests for arrays of text and numbers.
func TestGeneratedArrayPathRoundTrip(t *testing.T) {
	root := expr.RunDSL(t, arrayPathRoundTripDSL)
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
	testPath := filepath.Join(directory, "gen", "http", "path_array", "roundtrip_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedArrayPathTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/path_array")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated path array test:\n%s", output)
}

// arrayPathRoundTripDSL defines one method per element type with its own
// rendering of a path element, one for a named array type, and one whose second
// route lists its parameters in another order.
func arrayPathRoundTripDSL() {
	ids := dsl.Type("IDs", dsl.ArrayOf(dsl.Int))
	method := func(name string, items any) {
		dsl.Method(name, func() {
			dsl.Payload(func() {
				dsl.Attribute("items", items)
				dsl.Required("items")
			})
			dsl.Result(items)
			dsl.HTTP(func() {
				dsl.GET("/" + name + "/{items}")
			})
		})
	}
	dsl.Service("path_array", func() {
		method("text", dsl.ArrayOf(dsl.String))
		method("raw", dsl.ArrayOf(dsl.Bytes))
		method("numbers", dsl.ArrayOf(dsl.Float64))
		method("named", ids)
		dsl.Method("reordered", func() {
			dsl.Payload(func() {
				dsl.Attribute("items", ids)
				dsl.Attribute("name", dsl.String)
				dsl.Required("items", "name")
			})
			dsl.HTTP(func() {
				dsl.GET("/reordered/{items}/{name}")
				dsl.GET("/by-name/{name}/{items}")
			})
		})
	})
}

const generatedArrayPathTest = `package path_array

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	client "generated.local/gen/http/path_array/client"
	server "generated.local/gen/http/path_array/server"
	patharray "generated.local/gen/path_array"
	goahttp "goa.design/goa/v3/http"
)

func TestArrayPath(t *testing.T) {
	endpoints := &patharray.Endpoints{
		Text:    func(_ context.Context, v any) (any, error) { return v.(*patharray.TextPayload).Items, nil },
		Raw:     func(_ context.Context, v any) (any, error) { return v.(*patharray.RawPayload).Items, nil },
		Numbers: func(_ context.Context, v any) (any, error) { return v.(*patharray.NumbersPayload).Items, nil },
		Named:   func(_ context.Context, v any) (any, error) { return v.(*patharray.NamedPayload).Items, nil },
	}
	mux := goahttp.NewMuxer()
	server.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
	backend := httptest.NewServer(mux)
	defer backend.Close()
	c := client.NewClient("http", strings.TrimPrefix(backend.URL, "http://"), http.DefaultClient,
		goahttp.RequestEncoder, goahttp.ResponseDecoder, false)

	for _, items := range [][]string{
		{"a", "b"},
		{"a b", "c"},
		{"a,b", "c"},
		{"a+b", "a/b", "a%b", "a%2Cb", "ü?#"},
	} {
		got, err := c.Text()(context.Background(), &patharray.TextPayload{Items: items})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, items) {
			t.Errorf("text: got %q, want %q", got, items)
		}
	}
	raw := [][]byte{[]byte("a b"), []byte("c,d")}
	if got, err := c.Raw()(context.Background(), &patharray.RawPayload{Items: raw}); err != nil || !reflect.DeepEqual(got, raw) {
		t.Errorf("raw: got %q, want %q (error: %v)", got, raw, err)
	}
	numbers := []float64{1.5, -2}
	if got, err := c.Numbers()(context.Background(), &patharray.NumbersPayload{Items: numbers}); err != nil || !reflect.DeepEqual(got, numbers) {
		t.Errorf("numbers: got %v, want %v (error: %v)", got, numbers, err)
	}
	ids := patharray.IDs{1, 2, 3}
	if got, err := c.Named()(context.Background(), &patharray.NamedPayload{Items: ids}); err != nil || !reflect.DeepEqual(got, ids) {
		t.Errorf("named: got %v, want %v (error: %v)", got, ids, err)
	}
	if got, want := client.ReorderedPathArrayPath2("bob", ids), "/by-name/bob/1,2,3"; got != want {
		t.Errorf("reordered: got %q, want %q", got, want)
	}
}

// TestExternalArrayPath sends paths written by a caller that escapes the
// segment once, as a browser or curl user does.
func TestExternalArrayPath(t *testing.T) {
	endpoints := &patharray.Endpoints{
		Text: func(_ context.Context, v any) (any, error) { return v.(*patharray.TextPayload).Items, nil },
	}
	mux := goahttp.NewMuxer()
	server.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
	for target, want := range map[string]string{
		"/text/a,b":        "[\"a\",\"b\"]",
		"/text/a%2Cb":      "[\"a\",\"b\"]",
		"/text/a%20b,c":    "[\"a b\",\"c\"]",
		"/text/100%25,a+b": "[\"100%\",\"a+b\"]",
	} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		body, err := io.ReadAll(recorder.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(body)); got != want {
			t.Errorf("%s: got %s, want %s", target, got, want)
		}
	}
}
`
