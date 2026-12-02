// These tests render a native JSON-RPC client and server on the default route
// and check that the client BasePath reaches a server mounted under a prefix.
package codegen_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGeneratedJSONRPCBasePath(t *testing.T) {
	dir := renderParamsRuntimeModule(t)
	source := filepath.Join(dir, "jsonrpc", "param_shapes", "client", "base_path_runtime_test.go")
	require.NoError(t, os.WriteFile(source, []byte(basePathRuntimeTest), 0o600))
	runParamsRuntimeTests(t, dir)
}

const basePathRuntimeTest = `package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	genservice "generated.local/gen/base_path"
	genclient "generated.local/gen/jsonrpc/base_path/client"
	genserver "generated.local/gen/jsonrpc/base_path/server"
	goahttp "goa.design/goa/v3/http"
)

func TestBasePathReachesDefaultRoute(t *testing.T) {
	endpoints := &genservice.Endpoints{Echo: func(_ context.Context, value any) (any, error) {
		return value, nil
	}}
	mux := goahttp.NewMuxer()
	genserver.Mount(mux, genserver.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil))
	var got string
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.RequestURI
		http.StripPrefix("/api/v1", mux).ServeHTTP(w, r)
	}))
	defer peer.Close()
	address, err := url.Parse(peer.URL)
	require.NoError(t, err)
	for _, tc := range []struct {
		basePath string
		want     string
	}{
		{basePath: "/api/v1", want: "/api/v1"},
		{basePath: "api/v1", want: "/api/v1"},
		{basePath: "/api/v1/", want: "/api/v1/"},
	} {
		t.Run(tc.basePath, func(t *testing.T) {
			client := genclient.NewClient(address.Scheme, address.Host, peer.Client(), goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
			client.BasePath = tc.basePath
			got = ""
			result, err := client.Echo()(t.Context(), "hello")
			require.NoError(t, err)
			require.Equal(t, "hello", result)
			require.Equal(t, tc.want, got)
		})
	}
}
`
