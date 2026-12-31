// This file renders an HTTP client into a temporary module and calls its
// generated endpoints and response decoders. The response bodies can fail
// while reading or closing so the tests can check every returned error.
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

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/codegen/testutil"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

// TestGeneratedClientResponseBodyLifecycle checks that generated decoders
// close bodies they consume, preserve bodies requested by callers, and return
// every read, decode, and close error.
func TestGeneratedClientResponseBodyLifecycle(t *testing.T) {
	root := expr.RunDSL(t, responseBodyLifecycleDSL)
	generation, err := codegen.NewGeneration("generated.local/gen", []eval.Root{root})
	require.NoError(t, err)
	servicePlan, err := service.NewPlan(root, generation, expr.NewExampleGenerator(root.API.RandomizerFactory))
	require.NoError(t, err)
	httpPlans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlan})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlan.Link())
	require.NoError(t, httpPlans[0].Link())

	clientFiles := httpPlans[0].ClientFiles()
	endpointCode := codegen.SectionsCode(t, clientFiles[0].Section("client-endpoint-init"))
	testutil.AssertGo(t, "testdata/golden/client_endpoint_response_body_lifecycle.go.golden", endpointCode)

	serviceFiles, err := service.Files(servicePlan)
	require.NoError(t, err)
	files := slices.Clone(serviceFiles)
	files = append(files, clientFiles...)
	files = append(files, httpPlans[0].ClientTypeFiles()...)
	files = append(files, httpPlans[0].PathFiles()...)
	runGeneratedResponseBodyLifecycleTest(t, files)
}

// responseBodyLifecycleDSL defines an ordinary response, a response whose
// bytes are returned to the caller, and a server-sent event stream. A second
// service declares a result and errors whose responses carry no value.
func responseBodyLifecycleDSL() {
	dsl.Service("body_lifecycle", func() {
		dsl.Method("read", func() {
			dsl.Result(func() {
				dsl.Attribute("value", dsl.String)
				dsl.Required("value")
			})
			dsl.HTTP(func() {
				dsl.GET("/read")
			})
		})
		dsl.Method("raw", func() {
			dsl.Error("bad", func() {
				dsl.Attribute("message", dsl.String)
				dsl.Required("message")
			})
			dsl.HTTP(func() {
				dsl.GET("/raw")
				dsl.SkipResponseBodyEncodeDecode()
				dsl.Response(dsl.StatusOK)
				dsl.Response("bad", dsl.StatusBadRequest)
			})
		})
		dsl.Method("watch", func() {
			dsl.StreamingResult(dsl.String)
			dsl.HTTP(func() {
				dsl.GET("/watch")
				dsl.ServerSentEvents()
			})
		})
	})
	labels := dsl.Type("Labels", dsl.ArrayOf(dsl.String))
	dsl.Service("empty_body", func() {
		dsl.Method("find", func() {
			// The result and errors must not be built from the request.
			dsl.Payload(func() {
				dsl.Attribute("query", dsl.ArrayOf(dsl.String))
			})
			dsl.Result(labels)
			dsl.Error("missing", dsl.String)
			dsl.Error("gone", dsl.ArrayOf(dsl.String))
			dsl.HTTP(func() {
				dsl.GET("/find")
				dsl.Param("query")
				dsl.Response(dsl.StatusNoContent, func() {
					dsl.Body(dsl.Empty)
				})
				dsl.Response("missing", dsl.StatusNotFound, func() {
					dsl.Body(dsl.Empty)
				})
				dsl.Response("gone", dsl.StatusGone, func() {
					dsl.Body(dsl.Empty)
				})
			})
		})
	})
}

// runGeneratedResponseBodyLifecycleTest writes generated code and its runtime
// test into an isolated module, then runs only the generated client package.
func runGeneratedResponseBodyLifecycleTest(t *testing.T, files []*codegen.File) {
	t.Helper()
	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}

	testPath := filepath.Join(directory, "gen", "http", "body_lifecycle", "client", "response_body_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedResponseBodyLifecycleTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/body_lifecycle/client")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated response body test:\n%s", output)
}

const generatedResponseBodyLifecycleTest = `package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"generated.local/gen/empty_body"
	emptyclient "generated.local/gen/http/empty_body/client"
	goahttp "goa.design/goa/v3/http"
)

type doerFunc func(*http.Request) (*http.Response, error)

func (doer doerFunc) Do(request *http.Request) (*http.Response, error) {
	return doer(request)
}

type controlledBody struct {
	reader     io.Reader
	readErr    error
	closeErr   error
	closeCalls int
}

func (body *controlledBody) Read(buffer []byte) (int, error) {
	if body.readErr != nil {
		return 0, body.readErr
	}
	return body.reader.Read(buffer)
}

func (body *controlledBody) Close() error {
	body.closeCalls++
	return body.closeErr
}

func TestRestoreBodyReturnsReadFailureAndClosesOriginal(t *testing.T) {
	readErr := errors.New("read failed")
	body := &controlledBody{reader: strings.NewReader("ignored"), readErr: readErr}
	response := response(http.StatusOK, body)

	_, err := DecodeReadResponse(goahttp.ResponseDecoder, true, nil)(response)

	assertDecodingError(t, err)
	require.ErrorIs(t, err, readErr)
	require.Equal(t, 1, body.closeCalls)
}

func TestDecoderReturnsCloseFailureAfterSuccess(t *testing.T) {
	closeErr := errors.New("close failed")
	body := &controlledBody{reader: strings.NewReader(` + "`" + `{"value":"ready"}` + "`" + `), closeErr: closeErr}
	response := response(http.StatusOK, body)

	result, err := DecodeReadResponse(goahttp.ResponseDecoder, false, nil)(response)

	require.NotNil(t, result)
	assertDecodingError(t, err)
	require.ErrorIs(t, err, closeErr)
	require.Equal(t, 1, body.closeCalls)
}

func TestDecoderReturnsDecodeAndCloseFailures(t *testing.T) {
	decodeErr := errors.New("decode failed")
	closeErr := errors.New("close failed")
	body := &controlledBody{reader: strings.NewReader("ignored"), closeErr: closeErr}
	response := response(http.StatusOK, body)
	decoder := func(*http.Response) goahttp.Decoder {
		return goahttp.EncodingFunc(func(any) error {
			return decodeErr
		})
	}

	_, err := DecodeReadResponse(decoder, false, nil)(response)

	assertDecodingError(t, err)
	require.ErrorIs(t, err, decodeErr)
	require.ErrorIs(t, err, closeErr)
	require.Equal(t, 1, body.closeCalls)
}

func TestRestoreBodyLeavesReadableCopyAndClosesOriginal(t *testing.T) {
	const encoded = ` + "`" + `{"value":"ready"}` + "`" + `
	body := &controlledBody{reader: strings.NewReader(encoded)}
	response := response(http.StatusOK, body)

	result, err := DecodeReadResponse(goahttp.ResponseDecoder, true, nil)(response)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 1, body.closeCalls)
	restored, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, encoded, string(restored))
}

func TestUnexpectedStatusReturnsReadFailure(t *testing.T) {
	readErr := errors.New("read failed")
	body := &controlledBody{reader: strings.NewReader("ignored"), readErr: readErr}
	response := response(http.StatusTeapot, body)

	_, err := DecodeReadResponse(goahttp.ResponseDecoder, false, nil)(response)

	assertDecodingError(t, err)
	require.ErrorIs(t, err, readErr)
	require.Equal(t, 1, body.closeCalls)
}

func TestRawBodyRemainsCallerOwned(t *testing.T) {
	for _, restoreBody := range []bool{false, true} {
		t.Run(fmt.Sprintf("restoreBody=%t", restoreBody), func(t *testing.T) {
			body := &controlledBody{reader: strings.NewReader("raw bytes")}
			response := response(http.StatusOK, body)

			_, err := DecodeRawResponse(goahttp.ResponseDecoder, restoreBody, nil)(response)

			require.NoError(t, err)
			require.Same(t, body, response.Body)
			require.Zero(t, body.closeCalls)
			content, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, "raw bytes", string(content))
		})
	}
}

func TestStreamContentTypeReturnsCloseFailure(t *testing.T) {
	closeErr := errors.New("close failed")
	body := &controlledBody{reader: strings.NewReader("ignored"), closeErr: closeErr}
	doer := doerFunc(func(*http.Request) (*http.Response, error) {
		response := response(http.StatusOK, body)
		response.Header.Set("Content-Type", "application/json")
		return response, nil
	})
	client := NewClient("http", "example.test", doer, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)

	_, err := client.Watch()(context.Background(), nil)

	require.ErrorContains(t, err, "unexpected content type")
	require.ErrorIs(t, err, closeErr)
	assertDecodingError(t, err)
	require.Equal(t, 1, body.closeCalls)
}

func TestStreamContentTypeRemainsPlainWhenCloseSucceeds(t *testing.T) {
	body := &controlledBody{reader: strings.NewReader("ignored")}
	doer := doerFunc(func(*http.Request) (*http.Response, error) {
		response := response(http.StatusOK, body)
		response.Header.Set("Content-Type", "application/json")
		return response, nil
	})
	client := NewClient("http", "example.test", doer, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)

	_, err := client.Watch()(context.Background(), nil)

	require.EqualError(t, err, "unexpected content type: application/json (expected text/event-stream)")
	var clientErr *goahttp.ClientError
	require.NotErrorAs(t, err, &clientErr)
	require.Equal(t, 1, body.closeCalls)
}

func TestStreamContentTypeIsExact(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		valid       bool
	}{
		{name: "event stream", contentType: "text/event-stream", valid: true},
		{name: "event stream parameters", contentType: "text/event-stream; charset=utf-8", valid: true},
		{name: "missing"},
		{name: "malformed", contentType: "text/event-stream; charset=\""},
		{name: "prefix lookalike", contentType: "text/event-streaming"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := &controlledBody{reader: strings.NewReader("ignored")}
			doer := doerFunc(func(*http.Request) (*http.Response, error) {
				response := response(http.StatusOK, body)
				if test.contentType != "" {
					response.Header.Set("Content-Type", test.contentType)
				}
				return response, nil
			})
			client := NewClient("http", "example.test", doer, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)

			result, err := client.Watch()(context.Background(), nil)
			if test.valid {
				require.NoError(t, err)
				require.NotNil(t, result)
				require.NoError(t, result.(interface{ Close() error }).Close())
				require.Equal(t, 1, body.closeCalls)
				return
			}
			require.EqualError(t, err, "unexpected content type: "+test.contentType+" (expected text/event-stream)")
			require.Nil(t, result)
			require.Equal(t, 1, body.closeCalls)
		})
	}
}

func TestRawEndpointReturnsDecoderAndCloseFailures(t *testing.T) {
	decodeErr := errors.New("decode failed")
	closeErr := errors.New("close failed")
	body := &controlledBody{reader: strings.NewReader("ignored"), closeErr: closeErr}
	doer := doerFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusBadRequest, body), nil
	})
	decoder := func(*http.Response) goahttp.Decoder {
		return goahttp.EncodingFunc(func(any) error {
			return decodeErr
		})
	}
	client := NewClient("http", "example.test", doer, goahttp.RequestEncoder, decoder, false)

	_, err := client.Raw()(context.Background(), nil)

	require.ErrorIs(t, err, decodeErr)
	require.ErrorIs(t, err, closeErr)
	assertDecodingError(t, err)
	require.Equal(t, 1, body.closeCalls)
}

// TestResponseErrorDecoderReplacesUnexpectedStatus checks the optional hook
// on the generated client. A response the decoder does not recognize goes to
// the hook before the generic invalid response error, and a hook that returns
// nil keeps that fallback. A client without a hook behaves as before.
func TestResponseErrorDecoderReplacesUnexpectedStatus(t *testing.T) {
	decoded := errors.New("decoded validation error")
	doer := doerFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusBadRequest, io.NopCloser(strings.NewReader(` + "`" + `{"message":"missing field"}` + "`" + `))), nil
	})

	client := NewClient("http", "example.test", doer, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
	client.ResponseErrorDecoder = func(*http.Response) error { return decoded }
	_, err := client.Read()(context.Background(), nil)
	require.ErrorIs(t, err, decoded)

	client.ResponseErrorDecoder = func(*http.Response) error { return nil }
	_, err = client.Read()(context.Background(), nil)
	var clientErr *goahttp.ClientError
	require.ErrorAs(t, err, &clientErr)
	require.Equal(t, "invalid_response", clientErr.Name)

	client.ResponseErrorDecoder = nil
	_, err = client.Read()(context.Background(), nil)
	require.ErrorAs(t, err, &clientErr)
	require.Equal(t, "invalid_response", clientErr.Name)
}

func TestResponseWithoutValueReturnsDeclaredType(t *testing.T) {
	decode := func(status int) (any, error) {
		return emptyclient.DecodeFindResponse(goahttp.ResponseDecoder, false, nil)(response(status, http.NoBody))
	}

	result, err := decode(http.StatusNoContent)
	require.NoError(t, err)
	require.Equal(t, emptybody.Labels(nil), result)

	_, err = decode(http.StatusNotFound)
	require.Equal(t, emptybody.Missing(""), err)
	require.Equal(t, "missing", err.(emptybody.Missing).GoaErrorName())

	_, err = decode(http.StatusGone)
	require.Equal(t, emptybody.Gone(nil), err)
}

func response(status int, body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: body}
}

func assertDecodingError(t *testing.T, err error) {
	t.Helper()
	var clientErr *goahttp.ClientError
	require.ErrorAs(t, err, &clientErr)
	require.Equal(t, "decoding_error", clientErr.Name)
}
`
