package middleware

import (
	"bufio"
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	goahttp "goa.design/goa/v3/http"
)

type (
	// plainResponseWriter implements only http.ResponseWriter without optional
	// flushing or hijacking interfaces.
	plainResponseWriter struct {
		header http.Header
		status int
		body   bytes.Buffer
	}

	// unwrapOnlyResponseWriter simulates middleware that exposes optional
	// response writer interfaces solely through Unwrap.
	unwrapOnlyResponseWriter struct {
		http.ResponseWriter
	}

	// hijackResponseWriter counts Hijack calls without opening a real socket.
	hijackResponseWriter struct {
		*plainResponseWriter
		hijacked int
	}
)

func TestDebugResponseController(t *testing.T) {
	t.Run("flush supported", func(t *testing.T) {
		var flushErr error
		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("data: hello\n\n"))
			require.NoError(t, err)
			flushErr = http.NewResponseController(w).Flush()
		})
		var logs bytes.Buffer
		h := Debug(goahttp.NewMuxer(), &logs)(handler)
		rec := httptest.NewRecorder()

		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events", nil))

		require.NoError(t, flushErr)
		require.True(t, rec.Flushed)
		require.Equal(t, "data: hello\n\n", rec.Body.String())
		require.Contains(t, logs.String(), "data: hello")
	})

	t.Run("flush unsupported", func(t *testing.T) {
		var flushErr error
		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			flushErr = http.NewResponseController(w).Flush()
		})
		var logs bytes.Buffer
		h := Debug(goahttp.NewMuxer(), &logs)(handler)

		h.ServeHTTP(newPlainResponseWriter(), httptest.NewRequest(http.MethodGet, "/events", nil))

		require.ErrorIs(t, flushErr, http.ErrNotSupported)
	})

	t.Run("hijack through unwrap wrapper", func(t *testing.T) {
		inner := &hijackResponseWriter{plainResponseWriter: newPlainResponseWriter()}
		outer := &unwrapOnlyResponseWriter{ResponseWriter: inner}
		var (
			directErr error
			ctrlErr   error
		)
		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hijacker, ok := w.(http.Hijacker)
			require.True(t, ok)
			_, _, directErr = hijacker.Hijack()
			_, _, ctrlErr = http.NewResponseController(w).Hijack()
		})
		var logs bytes.Buffer
		h := Debug(goahttp.NewMuxer(), &logs)(handler)

		h.ServeHTTP(outer, httptest.NewRequest(http.MethodGet, "/ws", nil))

		require.NoError(t, directErr)
		require.NoError(t, ctrlErr)
		require.Equal(t, 2, inner.hijacked)
	})

	t.Run("hijack unsupported", func(t *testing.T) {
		var hijackErr error
		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _, hijackErr = http.NewResponseController(w).Hijack()
		})
		var logs bytes.Buffer
		h := Debug(goahttp.NewMuxer(), &logs)(handler)

		h.ServeHTTP(newPlainResponseWriter(), httptest.NewRequest(http.MethodGet, "/ws", nil))

		require.ErrorIs(t, hijackErr, http.ErrNotSupported)
	})
}

func newPlainResponseWriter() *plainResponseWriter {
	return &plainResponseWriter{header: make(http.Header)}
}

func (w *plainResponseWriter) Header() http.Header {
	return w.header
}

func (w *plainResponseWriter) Write(b []byte) (int, error) {
	return w.body.Write(b)
}

func (w *plainResponseWriter) WriteHeader(code int) {
	w.status = code
}

func (w *unwrapOnlyResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *hijackResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked++
	return nil, nil, nil
}
