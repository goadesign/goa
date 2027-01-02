// This fixture runs a generated HTTP client whose request elements have the
// type Any and passes its requests to the generated server.
package codegen

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestGeneratedClientOmitsNilAny checks that a request leaves out an Any value
// that is not set, instead of sending the text "<nil>".
func TestGeneratedClientOmitsNilAny(t *testing.T) {
	root := expr.RunDSL(t, func() {
		dsl.Service("events", func() {
			dsl.Method("list", func() {
				dsl.Payload(func() {
					dsl.Attribute("query", dsl.Any)
					dsl.Attribute("header", dsl.Any)
					dsl.Attribute("cookie", dsl.Any)
					dsl.Attribute("fallback", dsl.Any, func() {
						dsl.Default("default")
					})
				})
				dsl.HTTP(func() {
					dsl.GET("/events")
					dsl.Param("query")
					dsl.Header("header:X-Value")
					dsl.Cookie("cookie")
					dsl.Param("fallback")
				})
			})
			dsl.Method("find", func() {
				dsl.Payload(func() {
					dsl.Attribute("query", dsl.Any)
					dsl.Required("query")
				})
				dsl.HTTP(func() {
					dsl.GET("/find")
					dsl.Param("query")
				})
			})
			dsl.Method("override", func() {
				dsl.Payload(func() {
					dsl.Attribute("transport", dsl.Any)
					dsl.Attribute("payload", dsl.Any, func() {
						dsl.Meta("struct:field:type", "string")
					})
				})
				dsl.HTTP(func() {
					dsl.GET("/override")
					// The payload field stays an interface.
					dsl.Param("transport", func() {
						dsl.Meta("struct:field:type", "string")
					})
					dsl.Param("payload")
				})
			})
		})
	})
	plan := linkedHTTPPlanForRoot(t, root)
	files, err := service.Files(plan.servicePlan)
	require.NoError(t, err)
	files = append(files, plan.ClientFiles()...)
	files = append(files, plan.ClientTypeFiles()...)
	files = append(files, plan.ServerFiles()...)
	files = append(files, plan.ServerTypeFiles()...)
	files = append(files, plan.PathFiles()...)

	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	testPath := filepath.Join(directory, "gen", "http", "events", "client", "nil_any_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedNilAnyTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "-count=1", "./gen/http/events/client")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated nil Any test:\n%s", output)
}

const generatedNilAnyTest = `package client

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	genevents "generated.local/gen/events"
	genserver "generated.local/gen/http/events/server"
	goahttp "goa.design/goa/v3/http"
)

func roundTrip(t *testing.T, payload *genevents.ListPayload) (*http.Request, *genevents.ListPayload) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/events", nil)
	require.NoError(t, EncodeListRequest(nil)(request, payload))
	received, err := genserver.DecodeListRequest(goahttp.NewMuxer(), goahttp.RequestDecoder)(request)
	require.NoError(t, err)
	return request, received
}

func TestNilAny(t *testing.T) {
	request, received := roundTrip(t, &genevents.ListPayload{})
	require.Empty(t, request.URL.RawQuery)
	require.Empty(t, request.Header)
	require.Equal(t, &genevents.ListPayload{Fallback: "default"}, received)
}

func TestNilRequiredAny(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/find", nil)
	require.NoError(t, EncodeFindRequest(nil)(request, &genevents.FindPayload{}))
	_, err := genserver.DecodeFindRequest(goahttp.NewMuxer(), goahttp.RequestDecoder)(request)
	require.ErrorContains(t, err, "\"query\" is missing")
}

func TestOverriddenAny(t *testing.T) {
	for name, test := range map[string]struct {
		payload *genevents.OverridePayload
		want    string
	}{
		"nil":    {&genevents.OverridePayload{Payload: "two"}, "payload=two"},
		"values": {&genevents.OverridePayload{Transport: 1, Payload: "two"}, "payload=two&transport=1"},
	} {
		request := httptest.NewRequest(http.MethodGet, "/override", nil)
		require.NoError(t, EncodeOverrideRequest(nil)(request, test.payload), name)
		require.Equal(t, test.want, request.URL.RawQuery, name)
	}
}

func TestAnyValues(t *testing.T) {
	_, received := roundTrip(t, &genevents.ListPayload{Query: 1, Header: "two", Cookie: true, Fallback: 4.5})
	require.Equal(t, &genevents.ListPayload{Query: "1", Header: "two", Cookie: "true", Fallback: "4.5"}, received)
}
`
