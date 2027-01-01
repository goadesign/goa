// These tests compile generated HTTP commands and execute them with map-query
// flags and custom field types. They check the imports used by the final Go
// source, including aliases chosen when a custom type shares an import name.
package codegen

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
	"time"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/http/codegen/testdata"
)

// TestGeneratedMapQueryCLI sends MapParams values and defaulted payloads from
// the generated command through the generated client and server. Each method
// has its own service and API server, so no other method supplies the imports
// or declarations it needs.
func TestGeneratedMapQueryCLI(t *testing.T) {
	values := func(args ...any) func() {
		return func() {
			dsl.Payload(func() {
				dsl.Attribute("values", args...)
			})
			dsl.HTTP(func() {
				dsl.GET("/")
				dsl.MapParams("values")
			})
		}
	}
	whole := func(payload any) func() {
		return func() {
			dsl.Payload(payload)
			dsl.HTTP(func() {
				dsl.GET("/")
				dsl.MapParams()
			})
		}
	}
	// Elem changes the map it applies to, so each method builds its own.
	text := func() *expr.Map {
		return dsl.MapOf(dsl.String, dsl.String)
	}
	var filters expr.UserType
	methods := []struct {
		service string
		design  func()
	}{
		{"optional", values(text())},
		{"required", func() {
			dsl.Payload(func() {
				dsl.Attribute("values", text())
				dsl.Required("values")
			})
			dsl.HTTP(func() {
				dsl.GET("/")
				dsl.MapParams("values")
			})
		}},
		{"defaulted", values(text(), func() {
			dsl.Default(map[string]string{"preset": "ok"})
		})},
		{"validated", values(text(), func() {
			dsl.Elem(func() {
				dsl.MinLength(2)
			})
		})},
		{"integers", values(dsl.MapOf(dsl.String, dsl.Int))},
		{"anything", values(dsl.MapOf(dsl.String, dsl.Any))},
		{"named", values("Filters")},
		{"inline", whole(text())},
		{"inlinenamed", func() {
			whole(filters)()
		}},
		{"pathdefault", func() {
			dsl.Payload(dsl.String, func() {
				dsl.Default("preset")
			})
			dsl.HTTP(func() {
				dsl.GET("/{id}")
			})
		}},
		{"bodydefault", func() {
			dsl.Payload(dsl.String, func() {
				dsl.Default("preset")
			})
			dsl.HTTP(func() {
				dsl.POST("/")
			})
		}},
		{"bodylist", func() {
			dsl.Payload(dsl.ArrayOf("Label"), func() {
				dsl.Default([]string{"preset"})
			})
			dsl.HTTP(func() {
				dsl.POST("/")
			})
		}},
	}
	services := make([]string, len(methods))
	root := expr.RunDSL(t, func() {
		dsl.API("query", func() {
			for _, method := range methods {
				dsl.Server(method.service, func() {
					dsl.Services(method.service)
				})
			}
		})
		label := dsl.Type("Label", dsl.String)
		filters = dsl.Type("Filters", dsl.MapOf(dsl.String, label), func() {
			dsl.Default(map[string]string{"preset": "ok"})
		})
		for i, method := range methods {
			services[i] = method.service
			dsl.Service(method.service, func() {
				dsl.Method("show", method.design)
			})
		}
	})
	var source strings.Builder
	require.NoError(t, template.Must(template.New("test").Parse(generatedMapQueryCLITest)).Execute(&source, services))
	runGeneratedCLIImportTest(t, root, source.String())
}

func TestGeneratedCLICustomTypeAlias(t *testing.T) {
	root := expr.RunDSL(t, func() {
		dsl.Service("reports", func() {
			dsl.Method("create", func() {
				dsl.Payload(func() {
					dsl.Attribute("at", dsl.String, func() {
						dsl.Meta("struct:field:type", "json.Time", "time", "json")
					})
					dsl.Required("at")
				})
				dsl.HTTP(func() {
					dsl.POST("/reports")
					dsl.Body("at")
				})
			})
		})
	})
	runGeneratedCLIImportTest(t, root, generatedCustomTypeCLITest)
}

// TestGeneratedCLIExplicitObjectBodies compiles the named body declarations
// used by command-line builders and checks that body flags become service values.
func TestGeneratedCLIExplicitObjectBodies(t *testing.T) {
	cases := []struct {
		name   string
		design func()
		value  string
	}{
		{"optional", testdata.PayloadBodyInlineObjectDSL, "*payload.A"},
		{"defaulted", testdata.PayloadBodyInlineObjectDefaultDSL, "payload.A"},
	}
	dirs := make([]struct {
		name string
		dir  string
	}, 0, len(cases))
	for _, test := range cases {
		root := expr.RunDSL(t, test.design)
		dirs = append(dirs, struct {
			name string
			dir  string
		}{
			name: test.name,
			dir:  prepareGeneratedCLIImportTestDir(t, root, fmt.Sprintf(generatedExplicitObjectCLITest, test.value)),
		})
	}
	parallelHTTPTest(t)
	for _, tc := range dirs {
		t.Run(tc.name, func(t *testing.T) {
			executeGeneratedCLIImportTestDir(t, tc.dir)
		})
	}
}

// runGeneratedCLIImportTest renders the service, HTTP server and client, and
// command packages together. The separate module compiles the generated imports and
// runs the supplied tests against this checkout's runtime.
func runGeneratedCLIImportTest(t *testing.T, root *expr.RootExpr, testSource string) {
	t.Helper()
	directory := prepareGeneratedCLIImportTestDir(t, root, testSource)
	executeGeneratedCLIImportTestDir(t, directory)
}

func prepareGeneratedCLIImportTestDir(t *testing.T, root *expr.RootExpr, testSource string) string {
	t.Helper()
	plan, generation, servicePlan := plannedHTTPPlan(t, root, false)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlan.Link())
	require.NoError(t, plan.Link())

	files, err := service.Files(servicePlan)
	require.NoError(t, err)
	files = append(files, plan.ServerFiles()...)
	files = append(files, plan.ServerTypeFiles()...)
	files = append(files, plan.ClientFiles()...)
	files = append(files, plan.ClientTypeFiles()...)
	files = append(files, plan.PathFiles()...)
	files = append(files, plan.ClientCLIFiles()...)

	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	require.NoError(t, os.WriteFile(filepath.Join(directory, "cli_test.go"), []byte(testSource), 0o600))
	return directory
}

func executeGeneratedCLIImportTestDir(t *testing.T, directory string) {
	t.Helper()
	parallelHTTPTest(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./...")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated CLI tests:\n%s", output)
}

// generatedMapQueryCLITest runs each command against the server generated for
// the same service. Its template data is the list of service names.
const generatedMapQueryCLITest = `package cli_test

import (
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	goahttp "goa.design/goa/v3/http"
	goa "goa.design/goa/v3/pkg"
{{- range . }}

	cli{{ . }} "generated.local/gen/http/cli/{{ . }}"
	server{{ . }} "generated.local/gen/http/{{ . }}/server"
	{{ . }} "generated.local/gen/{{ . }}"
{{- end }}
)

// service holds the generated functions of one service.
type service struct {
	mount func(goahttp.Muxer, goa.Endpoint)
	parse func(string, string, goahttp.Doer, func(*http.Request) goahttp.Encoder, func(*http.Response) goahttp.Decoder, bool) (goa.Endpoint, any, error)
}

// services lists the generated services by name.
var services = map[string]service{
{{- range . }}
	"{{ . }}": {
		mount: func(mux goahttp.Muxer, show goa.Endpoint) {
			endpoints := &{{ . }}.Endpoints{Show: show}
			server{{ . }}.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
		},
		parse: cli{{ . }}.ParseEndpoint,
	},
{{- end }}
}

// muxDoer passes each client request to a generated server.
type muxDoer struct {
	mux goahttp.Muxer
	url *url.URL
}

func (d *muxDoer) Do(request *http.Request) (*http.Response, error) {
	d.url = request.URL
	recorder := httptest.NewRecorder()
	d.mux.ServeHTTP(recorder, request)
	return recorder.Result(), nil
}

func TestMapQueryFlags(t *testing.T) {
	tests := []struct {
		name    string
		service string
		args    []string
		// query and payload are what the client sends and the service receives.
		query     url.Values
		payload   string
		wantError string
	}{
		{name: "optional omitted", service: "optional", query: url.Values{}, payload: "{\"Values\":null}"},
		{name: "optional empty", service: "optional", args: []string{"--values", "{}"}, query: url.Values{}, payload: "{\"Values\":null}"},
		{name: "optional supplied", service: "optional", args: []string{"--values", "{\"a\":\"hello world\"}"}, query: url.Values{"a": {"hello world"}}, payload: "{\"Values\":{\"a\":\"hello world\"}}"},
		{name: "malformed JSON", service: "optional", args: []string{"--values", "{"}, wantError: "invalid JSON"},
		{name: "required omitted", service: "required", wantError: "missing required flag"},
		{name: "required empty", service: "required", args: []string{"--values", "{}"}, wantError: "is missing from query string"},
		{name: "required supplied", service: "required", args: []string{"--values", "{\"a\":\"b\"}"}, query: url.Values{"a": {"b"}}, payload: "{\"Values\":{\"a\":\"b\"}}"},
		{name: "default omitted", service: "defaulted", query: url.Values{"preset": {"ok"}}, payload: "{\"Values\":{\"preset\":\"ok\"}}"},
		{name: "default emptied", service: "defaulted", args: []string{"--values", "{}"}, query: url.Values{}, payload: "{\"Values\":{\"preset\":\"ok\"}}"},
		{name: "valid Unicode length", service: "validated", args: []string{"--values", "{\"a\":\"éé\"}"}, query: url.Values{"a": {"éé"}}, payload: "{\"Values\":{\"a\":\"éé\"}}"},
		{name: "invalid Unicode length", service: "validated", args: []string{"--values", "{\"a\":\"é\"}"}, wantError: "length"},
		{name: "integers", service: "integers", args: []string{"--values", "{\"a\":7}"}, query: url.Values{"a": {"7"}}, payload: "{\"Values\":{\"a\":7}}"},
		{name: "any value", service: "anything", args: []string{"--values", "{\"a\":\"b\"}"}, query: url.Values{"a": {"b"}}, payload: "{\"Values\":{\"a\":\"b\"}}"},
		{name: "named map", service: "named", args: []string{"--values", "{\"a\":\"b\"}"}, query: url.Values{"a": {"b"}}, payload: "{\"Values\":{\"a\":\"b\"}}"},
		{name: "named map default", service: "named", query: url.Values{"preset": {"ok"}}, payload: "{\"Values\":{\"preset\":\"ok\"}}"},
		{name: "whole map", service: "inline", args: []string{"--p", "{\"a\":\"b\"}"}, query: url.Values{"a": {"b"}}, payload: "{\"a\":\"b\"}"},
		{name: "whole map empty", service: "inline", args: []string{"--p", "{}"}, wantError: "is missing from query string"},
		{name: "whole named map", service: "inlinenamed", args: []string{"--query", "{\"a\":\"b\"}"}, query: url.Values{"a": {"b"}}, payload: "{\"a\":\"b\"}"},
		{name: "whole named map default", service: "inlinenamed", query: url.Values{"preset": {"ok"}}, payload: "{\"preset\":\"ok\"}"},
		{name: "path default", service: "pathdefault", query: url.Values{}, payload: "\"preset\""},
		{name: "body default", service: "bodydefault", query: url.Values{}, payload: "\"preset\""},
		{name: "body list", service: "bodylist", args: []string{"--body", "[\"a\"]"}, query: url.Values{}, payload: "[\"a\"]"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			savedArgs, savedFlags := os.Args, flag.CommandLine
			t.Cleanup(func() {
				os.Args, flag.CommandLine = savedArgs, savedFlags
			})
			os.Args = append([]string{"query-cli", test.service, "show"}, test.args...)
			flag.CommandLine = flag.NewFlagSet("query-cli", flag.ContinueOnError)

			var received any
			doer := &muxDoer{mux: goahttp.NewMuxer()}
			generated := services[test.service]
			generated.mount(doer.mux, func(_ context.Context, payload any) (any, error) {
				received = payload
				return nil, nil
			})
			endpoint, payload, err := generated.parse(
				"http", "example.com", doer, goahttp.RequestEncoder, goahttp.ResponseDecoder, false,
			)
			if err == nil {
				_, err = endpoint(t.Context(), payload)
			}
			if test.wantError != "" {
				require.ErrorContains(t, err, test.wantError)
				require.Nil(t, received)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.query, doer.url.Query())
			got, err := json.Marshal(received)
			require.NoError(t, err)
			require.Equal(t, test.payload, string(got))
		})
	}
}
`

const generatedCustomTypeCLITest = `package cli_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	genclient "generated.local/gen/http/reports/client"
)

func TestCustomTypeFlag(t *testing.T) {
	text := "\"2026-01-02T03:04:05Z\""
	payload, err := genclient.BuildCreatePayload(&text)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC), payload.At)
}
`

const generatedExplicitObjectCLITest = `package cli_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	genclient "generated.local/gen/http/service_body_inline_object/client"
)

func TestExplicitObjectFlag(t *testing.T) {
	text := "{\"a\":\"hello\"}"
	payload, err := genclient.BuildMethodBodyInlineObjectPayload(&text)
	require.NoError(t, err)
	assert.Equal(t, "hello", %s)
}
`
