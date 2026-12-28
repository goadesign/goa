package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCaptureResponseHijack(t *testing.T) {
	t.Run("nested writers", func(t *testing.T) {
		inner := &hijackResponseWriter{plainResponseWriter: newPlainResponseWriter()}
		outer := &unwrapOnlyResponseWriter{ResponseWriter: inner}
		capture := CaptureResponse(&unwrapOnlyResponseWriter{ResponseWriter: outer})
		capture.WriteHeader(http.StatusAccepted)
		_, _, err := http.NewResponseController(capture).Hijack()
		require.NoError(t, err)
		require.Equal(t, http.StatusAccepted, capture.StatusCode)
		require.Equal(t, http.StatusAccepted, inner.status)
		require.Equal(t, 1, inner.hijacked)
	})
	t.Run("unsupported writer", func(t *testing.T) {
		capture := CaptureResponse(httptest.NewRecorder())
		conn, buffer, err := http.NewResponseController(capture).Hijack()
		require.ErrorIs(t, err, http.ErrNotSupported)
		require.Nil(t, conn)
		require.Nil(t, buffer)
	})
}
