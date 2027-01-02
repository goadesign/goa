package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
)

// TestGeneratedClientMemberNames compiles the service and transport clients
// together and checks that configured values reach their intended requests.
func TestGeneratedClientMemberNames(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		dsl.API("client members", func() {})
		dsl.Service("members", func() {
			dsl.JSONRPC(func() { dsl.POST("/rpc") })
			for _, name := range []string{"base_path", "restore_response_body", "read", "build_read_request"} {
				dsl.Method(name, func() {
					dsl.Result(dsl.String)
					dsl.HTTP(func() { dsl.GET("/" + name) })
					dsl.JSONRPC(func() {})
				})
			}
			for _, name := range []string{"base_path2", "response_error_decoder", "read_doer"} {
				dsl.Method(name, func() {
					dsl.Result(dsl.String)
					dsl.HTTP(func() { dsl.GET("/" + name) })
				})
			}
			dsl.Method("doer", func() {
				dsl.Result(dsl.String)
				dsl.JSONRPC(func() {})
			})
			dsl.Method("watch_rpc", func() {
				dsl.StreamingResult(dsl.String)
				dsl.JSONRPC(func() { dsl.ServerSentEvents() })
			})
			dsl.Method("watch_rpc_doer", func() {
				dsl.Result(dsl.String)
				dsl.JSONRPC(func() {})
			})
		})
		dsl.Service("streams", func() {
			dsl.Method("watch", func() {
				dsl.Result(dsl.String)
				dsl.StreamingResult(dsl.String)
				dsl.HTTP(func() {
					dsl.GET("/watch")
					dsl.ServerSentEvents()
				})
			})
			dsl.Method("watch_stream", func() {
				dsl.Result(dsl.String)
				dsl.HTTP(func() { dsl.GET("/watch_stream") })
			})
		})
		dsl.Service("split", func() {
			dsl.JSONRPC(func() { dsl.POST("/split") })
			dsl.Method("doer", func() {
				dsl.HTTP(func() { dsl.GET("/split") })
			})
			dsl.Method("response_error_decoder", func() {
				dsl.JSONRPC(func() {})
			})
		})
	})
	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planExampleData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	transport, err := testTransportFiles(plan)
	require.NoError(t, err)
	examples, err := assembleExampleFilesForTest(plan)
	require.NoError(t, err)
	files = append(files, transport...)
	files = append(files, examples...)
	files, err = mergeFilesByPath(files)
	require.NoError(t, err)

	directory := t.TempDir()
	writeGeneratedModule(t, directory, "generated.local")
	renderGeneratedFiles(t, directory, files)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "client_members_test.go"), []byte(clientMemberNamesTest), 0o600))
	runGeneratedTests(t, directory)
}

const clientMemberNamesTest = `package clientmembers_test

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net/http"
    "strings"
    "testing"

    "github.com/stretchr/testify/require"
    httpmembers "generated.local/gen/http/members/client"
    httpsplit "generated.local/gen/http/split/client"
    httpstreams "generated.local/gen/http/streams/client"
    rpcmembers "generated.local/gen/jsonrpc/members/client"
    rpcsplit "generated.local/gen/jsonrpc/split/client"
    "generated.local/gen/streams"
    goahttp "goa.design/goa/v3/http"
)

type doerFunc func(*http.Request) (*http.Response, error)

func (do doerFunc) Do(req *http.Request) (*http.Response, error) { return do(req) }

func response(status int, body string) *http.Response {
    return &http.Response{
        StatusCode: status,
        Header: http.Header{"Content-Type": {"application/json"}},
        Body: io.NopCloser(strings.NewReader(body)),
    }
}

func TestHTTPClientMembers(t *testing.T) {
    ctx := t.Context()
    unexpected := errors.New("unexpected status decoded")
    readResponse := response(http.StatusOK, ` + "`" + `"read result"` + "`" + `)
    client := httpmembers.NewClient("http", "example.test", doerFunc(func(req *http.Request) (*http.Response, error) {
        require.Equal(t, "/api/base_path", req.URL.Path)
        return response(http.StatusTeapot, ""), nil
    }), goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
    client.BasePath3 = "/api"
    client.RestoreResponseBody2 = true
    client.ResponseErrorDecoder2 = func(*http.Response) error { return unexpected }
    client.ReadDoer2 = doerFunc(func(req *http.Request) (*http.Response, error) {
        require.Equal(t, "/api/read", req.URL.Path)
        return readResponse, nil
    })

    _, err := client.BasePath()(ctx, nil)
    require.ErrorIs(t, err, unexpected)
    result, err := client.Read()(ctx, nil)
    require.NoError(t, err)
    require.Equal(t, "read result", result)
    restored, err := io.ReadAll(readResponse.Body)
    require.NoError(t, err)
    require.JSONEq(t, ` + "`" + `"read result"` + "`" + `, string(restored))
    require.NoError(t, readResponse.Body.Close())

    request, err := client.BuildReadRequest2(ctx, nil)
    require.NoError(t, err)
    require.Equal(t, "/api/read", request.URL.Path)
    require.NotNil(t, client.BuildReadRequest())
}

func TestMixedResultClientMethods(t *testing.T) {
    unexpected := errors.New("stream endpoint called")
    transport := httpstreams.NewClient("http", "example.test", nil, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
    require.NotNil(t, transport.WatchStream2())
    service := streams.NewClient(transport.Watch(), func(context.Context, any) (any, error) {
        return nil, unexpected
    }, transport.WatchStream())
    _, err := service.WatchStream2(t.Context())
    require.ErrorIs(t, err, unexpected)
}

func TestJSONRPCClientMembers(t *testing.T) {
    client := rpcmembers.NewClient("http", "example.test", nil, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
    client.BasePath2 = "/prefix"
    client.RestoreResponseBody2 = true
    client.Doer2 = doerFunc(func(req *http.Request) (*http.Response, error) {
        require.Equal(t, "/prefix/rpc", req.URL.Path)
        var envelope struct {
            Method string          ` + "`" + `json:"method"` + "`" + `
            ID     json.RawMessage ` + "`" + `json:"id"` + "`" + `
        }
        require.NoError(t, json.NewDecoder(req.Body).Decode(&envelope))
        require.Equal(t, "doer", envelope.Method)
        return response(http.StatusOK, fmt.Sprintf(` + "`" + `{"jsonrpc":"2.0","id":%s,"result":"rpc result"}` + "`" + `, envelope.ID)), nil
    })
    result, err := client.Doer()(t.Context(), nil)
    require.NoError(t, err)
    require.Equal(t, "rpc result", result)

    request, err := client.BuildReadRequest2(t.Context(), nil)
    require.NoError(t, err)
    require.Equal(t, "/prefix/rpc", request.URL.Path)
    require.NotNil(t, client.BuildReadRequest())
}

func TestOtherTransportMethodsDoNotRenameClientFields(t *testing.T) {
    httpClient := httpsplit.Client{ResponseErrorDecoder: func(*http.Response) error { return nil }}
    require.NotNil(t, httpClient.ResponseErrorDecoder)
    rpcClient := rpcsplit.Client{Doer: doerFunc(func(*http.Request) (*http.Response, error) { return nil, nil })}
    require.NotNil(t, rpcClient.Doer)
}
`
