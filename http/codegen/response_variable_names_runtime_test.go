// This file renders an HTTP client for responses whose headers and cookies
// are named like the variables of the generated decoder. The generated test
// compiles the client and decodes every value.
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

// TestGeneratedResponseVariableNames checks results and errors, because they
// are decoded by different parts of the generated client.
func TestGeneratedResponseVariableNames(t *testing.T) {
	root := expr.RunDSL(t, responseVariableNamesDSL)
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
	testPath := filepath.Join(directory, "gen", "http", "response_names", "roundtrip_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedResponseVariableNamesTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/response_names")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated response names test:\n%s", output)
}

// responseVariableNamesDSL maps every name to a header of one method and to
// a cookie of another, with a remaining attribute in the response body.
func responseVariableNamesDSL() {
	names := []string{
		"body", "c", "cookies", "decoder", "err", "err2", "i", "p", "pv", "res", "resp", "rv", "tmp", "v",
		"v2", "view", "vres", "goa", "goahttp", "http", "strconv",
	}
	fields := func() {
		for _, name := range names {
			dsl.Attribute(name, dsl.Int)
		}
		dsl.Attribute("rest", dsl.String)
		dsl.Required("c", "v", "err", "rest")
	}
	headers := func() {
		for _, name := range names {
			dsl.Header(name + ":X-" + name)
		}
	}
	cookies := func() {
		for _, name := range names {
			dsl.Cookie(name)
		}
	}
	failure := dsl.Type("Failure", fields)
	view := dsl.ResultType("application/vnd.item", func() {
		dsl.Attributes(fields)
	})
	dsl.Service("response_names", func() {
		dsl.Method("header", func() {
			dsl.Result(fields)
			dsl.Error("failed", failure)
			dsl.HTTP(func() {
				dsl.GET("/header")
				dsl.Response(dsl.StatusOK, headers)
				dsl.Response("failed", dsl.StatusBadRequest, headers)
			})
		})
		dsl.Method("cookie", func() {
			dsl.Result(fields)
			dsl.HTTP(func() {
				dsl.GET("/cookie")
				dsl.Response(dsl.StatusOK, cookies)
			})
		})
		dsl.Method("viewed", func() {
			dsl.Result(view)
			dsl.HTTP(func() {
				dsl.GET("/viewed")
				dsl.Response(dsl.StatusOK, headers)
			})
		})
	})
}

const generatedResponseVariableNamesTest = `package response_names

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	client "generated.local/gen/http/response_names/client"
	server "generated.local/gen/http/response_names/server"
	names "generated.local/gen/response_names"
	goahttp "goa.design/goa/v3/http"
)

func TestResponseNames(t *testing.T) {
	number := func(n int) *int { return &n }
	result := &names.HeaderResult{
		Body: number(1),
		C: 2,
		Cookies: number(3),
		Decoder: number(4),
		Err: 5,
		Err2: number(6),
		I: number(7),
		P: number(8),
		Pv: number(9),
		Res: number(10),
		Resp: number(11),
		Rv: number(12),
		Tmp: number(13),
		V: 14,
		V2: number(15),
		View: number(16),
		Vres: number(17),
		Goa: number(18),
		Goahttp: number(19),
		HTTP: number(20),
		Strconv: number(21),
		Rest: "rest",
	}
	cookie := names.CookieResult(*result)
	viewed := names.Item(*result)
	failure := names.Failure(*result)
	fail := false
	endpoints := &names.Endpoints{
		Header: func(context.Context, any) (any, error) {
			if fail {
				return nil, &failure
			}
			return result, nil
		},
		Cookie: func(context.Context, any) (any, error) { return &cookie, nil },
		Viewed: func(context.Context, any) (any, error) { return names.NewViewedItem(&viewed, "default"), nil },
	}
	mux := goahttp.NewMuxer()
	server.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
	backend := httptest.NewServer(mux)
	defer backend.Close()
	c := client.NewClient("http", strings.TrimPrefix(backend.URL, "http://"), http.DefaultClient,
		goahttp.RequestEncoder, goahttp.ResponseDecoder, false)

	if got, err := c.Header()(context.Background(), nil); err != nil || !reflect.DeepEqual(got, result) {
		t.Errorf("header: got %+v, want %+v (error: %v)", got, result, err)
	}
	if got, err := c.Cookie()(context.Background(), nil); err != nil || !reflect.DeepEqual(got, &cookie) {
		t.Errorf("cookie: got %+v, want %+v (error: %v)", got, &cookie, err)
	}
	if got, err := c.Viewed()(context.Background(), nil); err != nil || !reflect.DeepEqual(got, &viewed) {
		t.Errorf("viewed: got %+v, want %+v (error: %v)", got, &viewed, err)
	}

	fail = true
	_, err := c.Header()(context.Background(), nil)
	var got *names.Failure
	if !errors.As(err, &got) || !reflect.DeepEqual(got, &failure) {
		t.Errorf("error: got %+v, want %+v", err, &failure)
	}
}
`
