package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	goahttp "goa.design/goa/v3/http"
)

func TestDebugResponseController(t *testing.T) {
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
}
