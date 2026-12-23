// This file generates HTTP clients and servers and checks that string resource
// names survive normal and catch-all routes without changing their contents,
// including when the client prepends a base path.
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

// TestGeneratedPathIdentityRequestBuilder exercises generated requests over
// HTTP and WebSocket connections while preserving the public path helpers.
func TestGeneratedPathIdentityRequestBuilder(t *testing.T) {
	root := expr.RunDSL(t, pathIdentityDSL)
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
	files = append(files, httpPlans[0].ServerFiles()...)
	files = append(files, httpPlans[0].ServerTypeFiles()...)
	runPathIdentityRuntimeTest(t, files)
}

// pathIdentityDSL gives ordinary and catch-all string routes the same service
// behavior so the runtime test can compare transport handling directly. The
// second service mounts the same routes under a base path so a client with a
// matching BasePath can call its server.
func pathIdentityDSL() {
	dsl.Service("path_identity", func() {
		pathIdentityMethods()
		dsl.Method("array", func() {
			dsl.Payload(dsl.ArrayOf(dsl.String))
			dsl.Result(dsl.ArrayOf(dsl.String))
			dsl.HTTP(func() {
				dsl.GET("/array/{names}")
				dsl.Param("names")
			})
		})
		dsl.Method("socket", func() {
			dsl.Payload(dsl.String)
			dsl.StreamingResult(dsl.String)
			dsl.HTTP(func() {
				dsl.GET("/socket/{name}")
				dsl.Param("name")
			})
		})
	})
	dsl.Service("path_identity_prefixed", func() {
		dsl.HTTP(func() {
			dsl.Path("/api/v1")
		})
		pathIdentityMethods()
	})
}

// pathIdentityMethods defines the routes shared by both services. The static
// and root routes have no path parameters and so build no raw path. The file
// route names its parameter after the path package used by request builders.
func pathIdentityMethods() {
	dsl.Method("static", func() {
		dsl.Result(dsl.String)
		dsl.HTTP(func() {
			dsl.GET("/static")
		})
	})
	dsl.Method("root", func() {
		dsl.Result(dsl.String)
		dsl.HTTP(func() {
			dsl.GET("/")
		})
	})
	for _, method := range []string{"single", "catch_all", "file"} {
		dsl.Method(method, func() {
			dsl.Payload(dsl.String)
			dsl.Result(dsl.String)
			dsl.HTTP(func() {
				switch method {
				case "catch_all":
					dsl.GET("/catch/{*name}")
					dsl.Param("name")
				case "file":
					dsl.GET("/files/{*path}")
					dsl.Param("path")
				default:
					dsl.GET("/single/{name}")
					dsl.Param("name")
				}
			})
		})
	}
}

// runPathIdentityRuntimeTest writes the generated client and runs its test in
// an isolated module that uses this Goa checkout.
func runPathIdentityRuntimeTest(t *testing.T, files []*goacodegen.File) {
	t.Helper()
	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	testPath := filepath.Join(directory, "gen", "http", "path_identity", "client", "path_identity_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedPathIdentityTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/path_identity/client")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated path identity test:\n%s", output)
}

const generatedPathIdentityTest = `package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	genserver "generated.local/gen/http/path_identity/server"
	prefixedserver "generated.local/gen/http/path_identity_prefixed/server"
	genservice "generated.local/gen/path_identity"
	prefixedservice "generated.local/gen/path_identity_prefixed"
	"github.com/gorilla/websocket"
	goahttp "goa.design/goa/v3/http"
)

func TestPathIdentity(t *testing.T) {
	mux := goahttp.NewMuxer()
	echo := func(ctx context.Context, value any) (any, error) {
		return value, nil
	}
	endpoints := &genservice.Endpoints{Single: echo, CatchAll: echo, Array: echo}
	server := genserver.New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil, nil, nil)
	server.Mount(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()
	address, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(address.Scheme, address.Host, ts.Client(), goahttp.RequestEncoder, goahttp.ResponseDecoder, false, nil, nil)
	for _, name := range []string{"ordinary", "équipe", "operations/shift", "literal%2Fpercent", "literal%percent", "what?now", "fragment#name", "a b+c", ".", ".."} {
		t.Run(name, func(t *testing.T) {
			for _, call := range []func(context.Context, any) (any, error){client.Single(), client.CatchAll()} {
				got, err := call(context.Background(), name)
				if err != nil || got != name {
					t.Errorf("got=%q err=%v want=%q", got, err, name)
				}
			}
			values := []string{name, "other"}
			got, err := client.Array()(context.Background(), values)
			if err != nil || !reflect.DeepEqual(got, values) {
				t.Errorf("array got=%q err=%v want=%q", got, err, values)
			}
			// Each element is path escaped, then the whole segment is escaped again.
			wantURL := &url.URL{Scheme: address.Scheme, Host: address.Host, Path: "/array/" + url.PathEscape(name) + ",other"}
			request, err := client.BuildArrayRequest(context.Background(), values)
			if err != nil {
				t.Fatal(err)
			}
			if request.URL.String() != wantURL.String() {
				t.Errorf("array wire changed: %q want %q", request.URL.String(), wantURL.String())
			}
			if got := ArrayPathIdentityPath(values); got != "/array/"+strings.Join([]string{url.PathEscape(name), "other"}, ",") {
				t.Errorf("array helper changed: %q", got)
			}
			if got := SinglePathIdentityPath(name); got != "/single/"+name {
				t.Errorf("public helper changed: %q", got)
			}
		})
	}
}

func TestBasePath(t *testing.T) {
	echo := func(ctx context.Context, value any) (any, error) {
		return value, nil
	}
	ok := func(ctx context.Context, value any) (any, error) {
		return "ok", nil
	}
	plain := goahttp.NewMuxer()
	genserver.New(&genservice.Endpoints{Static: ok, Root: ok, Single: echo, CatchAll: echo, File: echo}, plain, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil, nil, nil).Mount(plain)
	prefixed := goahttp.NewMuxer()
	prefixedserver.New(&prefixedservice.Endpoints{Static: ok, Root: ok, Single: echo, CatchAll: echo, File: echo}, prefixed, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(prefixed)
	// Each target serves the routes the way a deployment might: without a
	// prefix, under a Goa service Path, or behind http.StripPrefix.
	targets := map[string]http.Handler{
		"plain":        plain,
		"goa path":     prefixed,
		"strip prefix": http.StripPrefix("/api/v1", plain),
	}
	var (
		target http.Handler
		got    string
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// RequestURI keeps the escaping sent by the client; URL.Path does not.
		got = r.RequestURI
		target.ServeHTTP(w, r)
	}))
	defer ts.Close()
	address, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	type method struct {
		build func(*Client) (*http.Request, error)
		call  func(*Client) (any, error)
		want  any
	}
	methods := map[string]method{
		"static": {
			build: func(c *Client) (*http.Request, error) { return c.BuildStaticRequest(context.Background(), nil) },
			call:  func(c *Client) (any, error) { return c.Static()(context.Background(), nil) },
			want:  "ok",
		},
		"root": {
			build: func(c *Client) (*http.Request, error) { return c.BuildRootRequest(context.Background(), nil) },
			call:  func(c *Client) (any, error) { return c.Root()(context.Background(), nil) },
			want:  "ok",
		},
		"single": {
			build: func(c *Client) (*http.Request, error) { return c.BuildSingleRequest(context.Background(), "a/b") },
			call:  func(c *Client) (any, error) { return c.Single()(context.Background(), "a/b") },
			want:  "a/b",
		},
		"catch all": {
			build: func(c *Client) (*http.Request, error) { return c.BuildCatchAllRequest(context.Background(), "x/y") },
			call:  func(c *Client) (any, error) { return c.CatchAll()(context.Background(), "x/y") },
			want:  "x/y",
		},
		"file": {
			build: func(c *Client) (*http.Request, error) { return c.BuildFileRequest(context.Background(), "dir/a b") },
			call:  func(c *Client) (any, error) { return c.File()(context.Background(), "dir/a b") },
			want:  "dir/a b",
		},
		"escaped single": {
			build: func(c *Client) (*http.Request, error) { return c.BuildSingleRequest(context.Background(), "a b/c") },
		},
	}
	cases := []struct {
		target   string
		basePath string
		method   string
		want     string
	}{
		{"plain", "", "static", "/static"},
		{"plain", "", "root", "/"},
		{"plain", "", "single", "/single/a%2Fb"},
		{"plain", "", "file", "/files/dir/a%20b"},
		{"plain", "/", "static", "/static"},
		{"plain", "/", "root", "/"},
		{"plain", "/", "single", "/single/a%2Fb"},
		{"goa path", "/api/v1", "static", "/api/v1/static"},
		{"goa path", "/api/v1", "root", "/api/v1"},
		{"goa path", "/api/v1", "single", "/api/v1/single/a%2Fb"},
		{"goa path", "/api/v1", "catch all", "/api/v1/catch/x/y"},
		{"goa path", "/api/v1", "file", "/api/v1/files/dir/a%20b"},
		{"goa path", "api/v1", "root", "/api/v1"},
		{"goa path", "api/v1", "single", "/api/v1/single/a%2Fb"},
		{"goa path", "/api/v1/", "static", "/api/v1/static"},
		{"goa path", "/api/v1/", "single", "/api/v1/single/a%2Fb"},
		{"goa path", "/api//v1", "single", "/api/v1/single/a%2Fb"},
		{"strip prefix", "/api/v1/", "root", "/api/v1/"},
		{"strip prefix", "/api/v1/", "static", "/api/v1/static"},
		{"strip prefix", "/api/v1", "catch all", "/api/v1/catch/x/y"},
		// No server is needed to check how an escaped prefix is sent.
		{"", "/base path/é", "static", "/base%20path/%C3%A9/static"},
		{"", "/base path/é/", "root", "/base%20path/%C3%A9/"},
		{"", "/base path/é", "escaped single", "/base%20path/%C3%A9/single/a%20b%2Fc"},
	}
	for _, tc := range cases {
		t.Run(tc.target+" "+tc.basePath+" "+tc.method, func(t *testing.T) {
			m := methods[tc.method]
			client := NewClient(address.Scheme, address.Host, ts.Client(), goahttp.RequestEncoder, goahttp.ResponseDecoder, false, nil, nil)
			client.BasePath = tc.basePath
			request, err := m.build(client)
			if err != nil {
				t.Fatal(err)
			}
			if uri := request.URL.RequestURI(); uri != tc.want {
				t.Errorf("request URI: got %q want %q", uri, tc.want)
			}
			if tc.target == "" {
				return
			}
			target = targets[tc.target]
			got = ""
			result, err := m.call(client)
			if err != nil {
				t.Fatalf("call: %v (server request URI %q)", err, got)
			}
			if result != m.want {
				t.Errorf("result: got %v want %v", result, m.want)
			}
			if got != tc.want {
				t.Errorf("server request URI: got %q want %q", got, tc.want)
			}
		})
	}
}

func TestSocketPathIdentity(t *testing.T) {
	mux := goahttp.NewMuxer()
	upgrader := websocket.Upgrader{}
	mux.Handle("GET", "/socket/{name}", func(w http.ResponseWriter, r *http.Request) {
		connection, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		if err := connection.WriteMessage(websocket.TextMessage, []byte(mux.Vars(r)["name"])); err != nil {
			t.Error(err)
		}
		if err := connection.Close(); err != nil {
			t.Error(err)
		}
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()
	address, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(address.Scheme, address.Host, ts.Client(), nil, nil, false, nil, nil)
	for _, name := range []string{"équipe", "operations/shift", "literal%2Fpercent"} {
		t.Run(name, func(t *testing.T) {
			request, err := client.BuildSocketRequest(context.Background(), name)
			if err != nil {
				t.Fatal(err)
			}
			connection, response, err := websocket.DefaultDialer.Dial(request.URL.String(), nil)
			if response != nil && response.Body != nil {
				if err := response.Body.Close(); err != nil {
					t.Error(err)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			_, got, err := connection.ReadMessage()
			if err != nil || string(got) != name {
				t.Errorf("got=%q err=%v want=%q", got, err, name)
			}
			if err := connection.Close(); err != nil {
				t.Error(err)
			}
		})
	}
}
`
