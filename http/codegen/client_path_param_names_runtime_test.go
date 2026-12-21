// This file renders HTTP clients whose path parameters share their names with
// the identifiers the request builder declares or uses. The generated test
// checks that each builder compiles and still puts every value in the URL.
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

// TestGeneratedRequestBuilderPathParamNames checks plain, raw body and
// WebSocket request builders whose path parameters are named after the
// builder's receiver, parameters, locals and imported packages.
func TestGeneratedRequestBuilderPathParamNames(t *testing.T) {
	root := expr.RunDSL(t, pathParamNamesDSL)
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
	files = append(files, httpPlans[0].ClientFiles()...)
	files = append(files, httpPlans[0].ClientTypeFiles()...)
	files = append(files, httpPlans[0].PathFiles()...)
	runPathParamNamesRuntimeTest(t, files)
}

// pathParamNamesDSL defines one method per request builder shape, each with
// path parameters named like the identifiers that shape's builder uses.
func pathParamNamesDSL() {
	dsl.Service("path_names", func() {
		dsl.Method("lookup", func() {
			dsl.Payload(func() {
				dsl.Attribute("ctx", dsl.String)
				dsl.Attribute("p", dsl.String)
				dsl.Attribute("ok", dsl.String)
				dsl.Attribute("u", dsl.String)
				dsl.Attribute("req", dsl.String)
				dsl.Attribute("err", dsl.String)
				dsl.Required("ctx", "p", "ok", "u", "req", "err")
			})
			dsl.HTTP(func() {
				dsl.GET("/lookup/{ctx}/{p}/{ok}/{u}/{req}/{err}")
			})
		})
		dsl.Method("upload", func() {
			dsl.Payload(func() {
				dsl.Attribute("rd", dsl.String)
				dsl.Attribute("body", dsl.String)
				dsl.Attribute("io", dsl.String)
				dsl.Required("rd", "body", "io")
			})
			dsl.HTTP(func() {
				dsl.POST("/upload/{rd}/{body}/{io}")
				dsl.SkipRequestBodyEncodeDecode()
			})
		})
		dsl.Method("watch", func() {
			dsl.Payload(func() {
				dsl.Attribute("scheme", dsl.String)
				dsl.Required("scheme")
			})
			dsl.StreamingResult(dsl.String)
			dsl.HTTP(func() {
				dsl.GET("/watch/{scheme}")
			})
		})
	})
}

// runPathParamNamesRuntimeTest writes the generated client and runs its test in
// an isolated module that uses this Goa checkout.
func runPathParamNamesRuntimeTest(t *testing.T, files []*goacodegen.File) {
	t.Helper()
	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	testPath := filepath.Join(directory, "gen", "http", "path_names", "client", "path_names_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedPathParamNamesTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/path_names/client")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated path parameter names test:\n%s", output)
}

const generatedPathParamNamesTest = `package client

import (
	"context"
	"io"
	"strings"
	"testing"

	pathnames "generated.local/gen/path_names"
)

func TestPathParamsNamedLikeBuilderLocals(t *testing.T) {
	client := NewClient("http", "example.com", nil, nil, nil, false, nil, nil)
	ctx := context.Background()

	request, err := client.BuildLookupRequest(ctx, &pathnames.LookupPayload{Ctx: "a", P: "b", OK: "c", U: "d", Req: "e", Err: "f"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := request.URL.Path, "/lookup/a/b/c/d/e/f"; got != want {
		t.Errorf("lookup path = %q, want %q", got, want)
	}
	if request.Context() != ctx {
		t.Error("lookup request does not carry the caller context")
	}

	request, err = client.BuildUploadRequest(ctx, &pathnames.UploadRequestData{
		Payload: &pathnames.UploadPayload{Rd: "a", Body: "b", Io: "c"},
		Body:    io.NopCloser(strings.NewReader("content")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := request.URL.Path, "/upload/a/b/c"; got != want {
		t.Errorf("upload path = %q, want %q", got, want)
	}
	content, err := io.ReadAll(request.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(content), "content"; got != want {
		t.Errorf("upload body = %q, want %q", got, want)
	}

	request, err = client.BuildWatchRequest(ctx, &pathnames.WatchPayload{Scheme: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := request.URL.Scheme, "ws"; got != want {
		t.Errorf("watch scheme = %q, want %q", got, want)
	}
	if got, want := request.URL.Path, "/watch/a"; got != want {
		t.Errorf("watch path = %q, want %q", got, want)
	}
}
`
