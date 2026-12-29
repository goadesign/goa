package codegen

import (
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

func TestClientCLIReservedFlagCollision(t *testing.T) {
	for _, tc := range []struct {
		name, attribute       string
		source                string
		jsonrpc, raw, reserve bool
		want                  []string
	}{
		{name: "body", attribute: "body", want: []string{"body", "query-body"}},
		{name: "reserved alternative", attribute: "body", reserve: true, want: []string{"body", "query-body2", "query-body"}},
		{name: "request id", attribute: "request_id", jsonrpc: true, want: []string{"query-request-id", "request-id"}},
		{name: "stream", attribute: "stream", raw: true, want: []string{"query-stream", "stream"}},
		{name: "ordinary query", attribute: "value", raw: true, want: []string{"value", "stream"}},
		{name: "no automatic body", attribute: "body", raw: true, want: []string{"body", "stream"}},
		{name: "no automatic stream", attribute: "stream", want: []string{"body", "stream"}},
		{name: "path body", attribute: "body", source: "path", want: []string{"body", "path-body"}},
		{name: "header body", attribute: "body", source: "header", want: []string{"body", "header-body"}},
		{name: "username body", attribute: "body", source: "username", want: []string{"body", "auth-body", "pass"}},
		{name: "username stream", attribute: "stream", source: "username", raw: true, want: []string{"auth-stream", "pass", "stream"}},
		{name: "ordinary username", attribute: "user", source: "username", want: []string{"body", "user", "pass"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := expr.RunDSL(t, func() {
				basic := dsl.BasicAuthSecurity("basic")
				dsl.Service("Collision", func() {
					if tc.jsonrpc {
						dsl.JSONRPC(func() { dsl.POST("/rpc") })
					}
					dsl.Method("send", func() {
						if tc.source == "username" {
							dsl.Security(basic)
						}
						dsl.Payload(func() {
							if tc.source == "username" {
								dsl.Username(tc.attribute, dsl.String)
								dsl.Password("pass", dsl.String)
								dsl.Required("pass")
							} else {
								dsl.Attribute(tc.attribute, dsl.String)
							}
							dsl.Required(tc.attribute)
							if tc.reserve {
								dsl.Attribute("query_body", dsl.String)
								dsl.Required("query_body")
							}
							if tc.jsonrpc {
								dsl.ID("id", dsl.String)
							} else if !tc.raw {
								dsl.Attribute("content", dsl.String)
								dsl.Required("content")
							}
						})
						transport := func() {
							if !tc.jsonrpc {
								path := "/send"
								if tc.source == "path" {
									path += "/{" + tc.attribute + "}"
								}
								dsl.POST(path)
							}
							switch tc.source {
							case "":
								dsl.Param(tc.attribute)
							case "header":
								dsl.Header(tc.attribute + ":X-Value")
							}
							if tc.reserve {
								dsl.Param("query_body")
							}
							if tc.raw {
								dsl.SkipRequestBodyEncodeDecode()
							}
						}
						if tc.jsonrpc {
							dsl.JSONRPC(transport)
						} else {
							dsl.HTTP(transport)
						}
					})
				})
			})
			plan, generation, servicePlan := plannedHTTPPlan(t, root, tc.jsonrpc)
			require.NoError(t, generation.Freeze())
			require.NoError(t, servicePlan.Link())
			require.NotPanics(t, func() { require.NoError(t, plan.Link()) })
			service := plan.services.Get("Collision")
			command := buildSubcommandData(plan.services, service, service.Endpoint("send"))
			names := make([]string, 0, len(command.Flags))
			for _, flag := range command.Flags {
				names = append(names, flag.Name)
			}
			require.Equal(t, tc.want, names)
		})
	}
}

// TestGeneratedCLIReservedFlags exercises the generated command parser, not
// just the planned names. A file and query value must reach separate fields.
func TestGeneratedCLIReservedFlags(t *testing.T) {
	root := expr.RunDSL(t, func() {
		dsl.Service("collision", func() {
			dsl.Method("send", func() {
				dsl.Payload(func() {
					dsl.Attribute("body", dsl.String)
					dsl.Attribute("query_body", dsl.String)
					dsl.Attribute("content", dsl.String)
					dsl.Required("body", "query_body", "content")
				})
				dsl.HTTP(func() {
					dsl.POST("/send")
					dsl.Param("body")
					dsl.Param("query_body")
				})
			})
			dsl.Method("raw", func() {
				dsl.Payload(func() {
					dsl.Attribute("stream", dsl.String)
					dsl.Required("stream")
				})
				dsl.HTTP(func() {
					dsl.POST("/raw")
					dsl.Param("stream")
					dsl.SkipRequestBodyEncodeDecode()
				})
			})
		})
	})
	runGeneratedCLIImportTest(t, root, generatedCLIReservedFlagsTest)
}

const generatedCLIReservedFlagsTest = `package cli_test

import (
    "flag"
    "io"
    "os"
    "path/filepath"
    "testing"

    "github.com/stretchr/testify/require"
    gencli "generated.local/gen/http/cli/test_api"
    svc "generated.local/gen/collision"
    goahttp "goa.design/goa/v3/http"
)

func TestReservedFlags(t *testing.T) {
    savedArgs, savedFlags := os.Args, flag.CommandLine
    t.Cleanup(func() { os.Args, flag.CommandLine = savedArgs, savedFlags })
    os.Args = []string{"collision-cli", "collision", "send", "--body", "{\"content\":\"data\"}", "--query-body2", "first", "--query-body", "second"}
    flag.CommandLine = flag.NewFlagSet("collision-cli", flag.ContinueOnError)
    _, data, err := gencli.ParseEndpoint("http", "example.com", nil, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
    require.NoError(t, err)
    payload := data.(*svc.SendPayload)
    require.Equal(t, "data", payload.Content)
    require.Equal(t, "first", payload.Body)
    require.Equal(t, "second", payload.QueryBody)

    filename := filepath.Join(t.TempDir(), "stream.txt")
    require.NoError(t, os.WriteFile(filename, []byte("file data"), 0600))
    os.Args = []string{"collision-cli", "collision", "raw", "--query-stream", "query value", "--stream", filename}
    flag.CommandLine = flag.NewFlagSet("collision-cli", flag.ContinueOnError)
    _, data, err = gencli.ParseEndpoint("http", "example.com", nil, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
    require.NoError(t, err)
    raw := data.(*svc.RawRequestData)
    require.Equal(t, "query value", raw.Payload.Stream)
    contents, err := io.ReadAll(raw.Body)
    require.NoError(t, err)
    require.NoError(t, raw.Body.Close())
    require.Equal(t, "file data", string(contents))
}
`
