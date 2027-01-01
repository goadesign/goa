// This file renders a JSON-RPC SSE client and proves that a caller can stop a
// receive that is waiting for the server.
package codegen_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGeneratedSSEClientStopsBlockedReceive checks that closing the stream or
// ending the receive context returns while the server sends no events.
func TestGeneratedSSEClientStopsBlockedReceive(t *testing.T) {
	dir := renderParamsRuntimeModule(t)
	clientDir := filepath.Join(dir, "jsonrpc", "param_shapes", "client")
	require.NoError(t, os.WriteFile(
		filepath.Join(clientDir, "sse_client_close_runtime_test.go"),
		[]byte(sseClientCloseRuntimeTest),
		0o600,
	))
	runParamsRuntimeTests(t, dir)
}

const sseClientCloseRuntimeTest = `package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	goahttp "goa.design/goa/v3/http"
)

func TestCloseEndsABlockedReceive(t *testing.T) {
	stream, blocked := openIdleStream(t)
	received := make(chan error, 1)
	go func() {
		_, err := stream.Recv()
		received <- err
	}()
	<-blocked

	closed := make(chan error, 1)
	go func() {
		closed <- stream.Close()
	}()
	require.NoError(t, waitForResult(t, closed))
	require.Equal(t, io.EOF, waitForResult(t, received))
	require.NoError(t, stream.Close())
	_, err := stream.Recv()
	require.Equal(t, io.EOF, err)
}

func TestContextEndsABlockedReceive(t *testing.T) {
	stream, blocked := openIdleStream(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	received := make(chan error, 1)
	go func() {
		_, err := stream.RecvWithContext(ctx)
		received <- err
	}()
	<-blocked

	cancel()
	require.ErrorIs(t, waitForResult(t, received), context.Canceled)
	_, err := stream.Recv()
	require.Equal(t, io.EOF, err)
}

func TestContextEndsAQueuedReceive(t *testing.T) {
	stream, blocked := openIdleStream(t)
	received := make(chan error, 1)
	go func() {
		_, err := stream.Recv()
		received <- err
	}()
	<-blocked

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	queued := make(chan error, 1)
	go func() {
		_, err := stream.RecvWithContext(ctx)
		queued <- err
	}()
	require.ErrorIs(t, waitForResult(t, queued), context.DeadlineExceeded)
	require.ErrorIs(t, waitForResult(t, received), io.EOF)
}

// openIdleStream connects to a server that sends response headers and no
// events. The channel receives a value when the client starts reading.
func openIdleStream(t *testing.T) (StreamTextClientStream, <-chan struct{}) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
	})
	resp, err := server.Client().Get(server.URL)
	require.NoError(t, err)
	body := &signalingBody{ReadCloser: resp.Body, reading: make(chan struct{}, 1)}
	resp.Body = body
	return NewStreamTextStream(resp, goahttp.ResponseDecoder, "request-1"), body.reading
}

// waitForResult fails the test when a stream call does not return.
func waitForResult(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(5 * time.Second):
		require.FailNow(t, "stream call did not return")
		return nil
	}
}

// signalingBody reports when a read starts.
type signalingBody struct {
	io.ReadCloser
	reading chan struct{}
}

func (b *signalingBody) Read(buffer []byte) (int, error) {
	select {
	case b.reading <- struct{}{}:
	default:
	}
	return b.ReadCloser.Read(buffer)
}
`
