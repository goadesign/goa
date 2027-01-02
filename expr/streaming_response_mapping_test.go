// This file checks restrictions on mapping result fields to response
// metadata in streaming methods.
package expr_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	. "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestStreamingSuccessResponseRejectsHeadersAndCookies checks HTTP methods over
// SSE and WebSocket connections and JSON-RPC methods over SSE.
func TestStreamingSuccessResponseRejectsHeadersAndCookies(t *testing.T) {
	transports := []struct {
		name string
		dsl  func(func())
	}{
		{name: "HTTP server-sent events", dsl: httpStreamingResponseMappingDSL(true)},
		{name: "HTTP WebSocket", dsl: httpStreamingResponseMappingDSL(false)},
		{name: "JSON-RPC server-sent events", dsl: jsonRPCStreamingResponseMappingDSL(true)},
	}
	mappings := []struct {
		name  string
		apply func()
		error string
	}{
		{name: "header", apply: func() { Header("metadata:X-Metadata") }, error: "streaming success response cannot map result attributes to HTTP headers"},
		{name: "cookie", apply: func() { Cookie("metadata:session") }, error: "streaming success response cannot map result attributes to HTTP cookies"},
	}

	for _, transport := range transports {
		for _, mapping := range mappings {
			t.Run(transport.name+" "+mapping.name, func(t *testing.T) {
				err := expr.RunInvalidDSL(t, func() {
					transport.dsl(mapping.apply)
				})
				require.ErrorContains(t, err, mapping.error)
			})
		}
	}
}

// TestGRPCStreamingResponseMetadata checks that only unary methods can map
// result fields to response headers or trailers.
func TestGRPCStreamingResponseMetadata(t *testing.T) {
	trace := func() {
		Attribute("trace")
	}
	mappings := []struct {
		name  string
		apply func()
	}{
		{"headers", func() { Headers(trace) }},
		{"trailers", func() { Trailers(trace) }},
	}
	for _, stream := range []struct {
		name           string
		client, server bool
	}{
		{"unary", false, false},
		{"server", false, true},
		{"client", true, false},
		{"bidirectional", true, true},
	} {
		for _, mapping := range mappings {
			t.Run(stream.name+" "+mapping.name, func(t *testing.T) {
				design := grpcResponseMappingDSL(stream.client, stream.server, mapping.apply)
				if !stream.client && !stream.server {
					expr.RunDSL(t, design)
					return
				}
				err := expr.RunInvalidDSL(t, design)
				require.ErrorContains(t, err, "streaming method cannot map result attributes to gRPC "+mapping.name)
			})
		}
	}
}

func grpcResponseMappingDSL(clientStream, serverStream bool, mapping func()) func() {
	return func() {
		Service("jobs", func() {
			Method("watch", func() {
				if clientStream {
					StreamingPayload(String)
				}
				result := func() {
					Field(1, "state", String)
					Attribute("trace", String)
				}
				if serverStream {
					StreamingResult(result)
				} else {
					Result(result)
				}
				GRPC(func() {
					Response(CodeOK, mapping)
				})
			})
		})
	}
}

// httpStreamingResponseMappingDSL creates an HTTP method which returns many
// results and places one result field in its HTTP response.
func httpStreamingResponseMappingDSL(sse bool) func(func()) {
	return func(mapping func()) {
		Service("stream", func() {
			Method("watch", func() {
				StreamingResult(streamingMappedResult())
				HTTP(func() {
					GET("/watch")
					if sse {
						ServerSentEvents(func() {})
					}
					Response(func() {
						mapping()
					})
				})
			})
		})
	}
}

// jsonRPCStreamingResponseMappingDSL creates a JSON-RPC method which returns
// many results and places one result field in its HTTP response.
func jsonRPCStreamingResponseMappingDSL(sse bool) func(func()) {
	return func(mapping func()) {
		Service("stream", func() {
			JSONRPC(func() {
				if sse {
					POST("/watch")
				} else {
					GET("/watch")
				}
			})
			Method("watch", func() {
				StreamingResult(streamingMappedResult())
				JSONRPC(func() {
					if sse {
						ServerSentEvents(func() {})
					}
					Response(func() {
						mapping()
					})
				})
			})
		})
	}
}

// streamingMappedResult defines the two fields used by these tests.
func streamingMappedResult() func() {
	return func() {
		Attribute("value", String)
		Attribute("metadata", String)
	}
}
