package codegen

import (
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

func TestClientCLIReservedFlagCollision(t *testing.T) {
	for _, tc := range []struct {
		name, query           string
		jsonrpc, raw, reserve bool
		want                  []string
	}{
		{name: "body", query: "body", want: []string{"body", "query-body"}},
		{name: "reserved alternative", query: "body", reserve: true, want: []string{"body", "query-body2", "query-body"}},
		{name: "request id", query: "request_id", jsonrpc: true, want: []string{"query-request-id", "request-id"}},
		{name: "stream", query: "stream", raw: true, want: []string{"query-stream", "stream"}},
		{name: "ordinary query", query: "value", raw: true, want: []string{"value", "stream"}},
		{name: "no automatic body", query: "body", raw: true, want: []string{"body", "stream"}},
		{name: "no automatic stream", query: "stream", want: []string{"body", "stream"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := expr.RunDSL(t, func() {
				dsl.Service("Collision", func() {
					if tc.jsonrpc {
						dsl.JSONRPC(func() { dsl.POST("/rpc") })
					}
					dsl.Method("send", func() {
						dsl.Payload(func() {
							dsl.Attribute(tc.query, dsl.String)
							dsl.Required(tc.query)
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
								dsl.POST("/send")
							}
							dsl.Param(tc.query)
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
			command := buildSubcommandData(service, service.Endpoint("send"))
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
