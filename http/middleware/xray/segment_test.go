package xray

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/middleware"
	"goa.design/goa/v3/middleware/xray"
	"goa.design/goa/v3/middleware/xray/xraytest"
)

type (
	unwrapOnlyWriter struct {
		http.ResponseWriter
	}

	hijackingWriter struct {
		http.ResponseWriter
		conn net.Conn
		io   *bufio.ReadWriter
	}
)

func (w *unwrapOnlyWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *hijackingWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.conn, w.io, nil
}

func TestHTTPSegmentHijack(t *testing.T) {
	t.Run("nested writers", func(t *testing.T) {
		conn, peer := net.Pipe()
		t.Cleanup(func() {
			require.NoError(t, conn.Close())
			require.NoError(t, peer.Close())
		})
		buffer := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
		inner := &hijackingWriter{ResponseWriter: httptest.NewRecorder(), conn: conn, io: buffer}
		segment := &HTTPSegment{
			Segment: &xray.Segment{Mutex: &sync.Mutex{}},
			ResponseWriter: &unwrapOnlyWriter{
				ResponseWriter: &unwrapOnlyWriter{ResponseWriter: inner},
			},
		}
		segment.WriteHeader(http.StatusAccepted)
		require.Equal(t, http.StatusAccepted, segment.HTTP.Response.Status)
		gotConn, gotBuffer, err := http.NewResponseController(segment).Hijack()
		require.NoError(t, err)
		require.Same(t, conn, gotConn)
		require.Same(t, buffer, gotBuffer)
	})
	t.Run("unsupported writer", func(t *testing.T) {
		segment := &HTTPSegment{ResponseWriter: httptest.NewRecorder()}
		conn, buffer, err := http.NewResponseController(segment).Hijack()
		require.ErrorIs(t, err, http.ErrNotSupported)
		require.Nil(t, conn)
		require.Nil(t, buffer)
	})
}

func TestRecordError(t *testing.T) {
	var (
		errMsg       = "foo"
		cause        = "cause"
		inner        = "inner"
		err          = errors.New(errMsg)
		wrapped      = errors.Wrap(err, cause)
		wrappedTwice = errors.Wrap(wrapped, inner)
	)
	cases := map[string]struct {
		Error    error
		Message  string
		HasCause bool
	}{
		"go-error":     {err, errMsg, false},
		"wrapped":      {wrapped, cause + ": " + errMsg, true},
		"wrappedTwice": {wrappedTwice, inner + ": " + cause + ": " + errMsg, true},
	}
	for k, c := range cases {
		t.Run(k, func(t *testing.T) {
			s := xray.Segment{Mutex: &sync.Mutex{}}
			s.RecordError(c.Error)
			w := s.Cause.Exceptions[0]
			if w.Message != c.Message {
				t.Errorf("invalid message, expected %s got %s", c.Message, w.Message)
			}
			if c.HasCause && len(w.Stack) < 2 {
				t.Errorf("stack too small: %v", w.Stack)
			}
			if !s.Error {
				t.Error("s.Error was not set to true")
			}
		})
	}
}

func TestRecordResponse(t *testing.T) {
	type Res struct {
		Status int
		Body   string
	}

	cases := map[string]struct {
		Response Res
		Request  *xray.Request
	}{
		"with-HTTP.Request": {
			Response: Res{Status: http.StatusOK, Body: "hello"},
			Request:  &xray.Request{Method: "GET"},
		},
		"without-HTTP.Request": {
			Response: Res{Status: http.StatusOK, Body: "hello"},
			Request:  nil,
		},
	}

	for k, c := range cases {
		t.Run(k, func(t *testing.T) {
			rw := httptest.NewRecorder()
			rw.WriteHeader(c.Response.Status)
			if _, err := rw.WriteString(c.Response.Body); err != nil {
				t.Fatalf("failed to write response body - %s", err)
			}
			resp := rw.Result()
			// Fixed in go1.8 with commit
			// https://github.com/golang/go/commit/ea143c299040f8a270fb782c5efd3a3a5e6057a4
			// to stay backwards compatible with go1.7, we set ContentLength manually
			resp.ContentLength = int64(len(c.Response.Body))

			s := HTTPSegment{Segment: &xray.Segment{Mutex: &sync.Mutex{}}}
			if c.Request != nil {
				s.HTTP = &xray.HTTP{Request: c.Request}
			}

			s.RecordResponse(resp)

			if s.HTTP == nil {
				t.Fatal("HTTP field is nil")
			}
			if s.HTTP.Response == nil {
				t.Fatalf("HTTP Response field is nil")
			}
			if s.HTTP.Response.Status != c.Response.Status {
				t.Errorf("HTTP Response Status is invalid, expected %d got %d", c.Response.Status, s.HTTP.Response.Status)
			}
			if s.HTTP.Response.ContentLength != int64(len(c.Response.Body)) {
				t.Errorf("HTTP Response ContentLength is invalid, expected %d got %d", len(c.Response.Body), s.HTTP.Response.ContentLength)
			}
		})
	}
}

func TestRecordRequest(t *testing.T) {
	var (
		method     = "GET"
		ip         = "104.18.42.42"
		remoteAddr = "104.18.43.42:443"
		remoteHost = "104.18.43.42"
		userAgent  = "user agent"
		reqURL, _  = url.Parse("https://goa.design/path?query#fragment")
	)

	type Req struct {
		Method, Host, IP, RemoteAddr string
		RemoteHost, UserAgent        string
		URL                          *url.URL
	}

	cases := map[string]struct {
		Request  Req
		Response *xray.Response
	}{
		"with-HTTP.Response": {
			Request:  Req{method, reqURL.Host, ip, remoteAddr, remoteHost, userAgent, reqURL},
			Response: &xray.Response{Status: 200},
		},
		"without-HTTP.Response": {
			Request:  Req{method, reqURL.Host, ip, remoteAddr, remoteHost, userAgent, reqURL},
			Response: nil,
		},
	}

	for k, c := range cases {
		t.Run(k, func(t *testing.T) {
			req, _ := http.NewRequest(method, c.Request.URL.String(), http.NoBody)
			req.Header.Set("User-Agent", c.Request.UserAgent)
			req.Header.Set("X-Forwarded-For", c.Request.IP)
			req.RemoteAddr = c.Request.RemoteAddr
			req.Host = c.Request.Host

			s := &HTTPSegment{
				Segment: &xray.Segment{Mutex: &sync.Mutex{}},
			}
			if c.Response != nil {
				s.HTTP = &xray.HTTP{Response: c.Response}
			}

			s.RecordRequest(req, "remote")

			if s.Namespace != "remote" {
				t.Errorf("Namespace is invalid, expected %q got %q", "remote", s.Namespace)
			}
			if s.HTTP == nil {
				t.Fatal("HTTP field is nil")
			}
			if s.HTTP.Request == nil {
				t.Fatal("HTTP Request field is nil")
			}
			if c.Request.IP != "" && s.HTTP.Request.ClientIP != c.Request.IP {
				t.Errorf("HTTP Request ClientIP is invalid, expected %#v got %#v", c.Request.IP, s.HTTP.Request.ClientIP)
			}
			if c.Request.IP == "" && s.HTTP.Request.ClientIP != c.Request.RemoteHost {
				t.Errorf("HTTP Request ClientIP is invalid, expected host %#v got %#v", c.Request.RemoteHost, s.HTTP.Request.ClientIP)
			}
			if s.HTTP.Request.Method != c.Request.Method {
				t.Errorf("HTTP Request Method is invalid, expected %#v got %#v", c.Request.Method, s.HTTP.Request.Method)
			}
			expected := strings.Split(c.Request.URL.String(), "?")[0]
			if s.HTTP.Request.URL != expected {
				t.Errorf("HTTP Request URL is invalid, expected %#v got %#v", expected, s.HTTP.Request.URL)
			}
			if s.HTTP.Request.UserAgent != c.Request.UserAgent {
				t.Errorf("HTTP Request UserAgent is invalid, expected %#v got %#v", c.Request.UserAgent, s.HTTP.Request.UserAgent)
			}
			if c.Response != nil && (s.HTTP.Response == nil || c.Response.Status != s.HTTP.Response.Status) {
				t.Errorf("HTTP Response is invalid, expected %#v got %#v", c.Response, s.HTTP.Response)
			}
		})
	}
}

// TestRace starts two goroutines and races them to call Segment's public function. In this way, when tests are run
// with the -race flag, race conditions will be detected.
func TestRace(t *testing.T) {
	var (
		rErr   = errors.New("oh no")
		req, _ = http.NewRequest("GET", "https://goa.design", http.NoBody)
		resp   = httptest.NewRecorder().Result()
	)

	daemon := xraytest.NewDaemon(t)
	conn, err := net.Dial("udp", daemon.Addr)
	if err != nil {
		t.Fatalf("failed to connect to daemon - %s", err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("close connection: %v", closeErr)
		}
	}()
	s := &HTTPSegment{
		Segment: xray.NewSegment("hello", xray.NewTraceID(), xray.NewID(), conn),
	}

	wg := &sync.WaitGroup{}
	raceFct := func() {
		s.RecordRequest(req, "")
		s.RecordResponse(resp)
		s.RecordError(rErr)
		s.SubmitInProgress()

		sub := s.NewSubsegment("sub")
		s.Capture("sub2", func() {})

		s.AddAnnotation("k1", "v1")
		s.AddInt64Annotation("k2", 2)
		s.AddBoolAnnotation("k3", true)

		s.AddMetadata("k1", "v1")
		s.AddInt64Metadata("k2", 2)
		s.AddBoolMetadata("k3", true)

		sub.Close()
		s.Close()

		wg.Done()
	}

	for range 2 {
		wg.Add(1)
		go raceFct()
	}

	wg.Wait()
}

// TestFlushThroughMiddleware checks that a handler can flush its response, as
// server-sent event endpoints do after each event, when the middleware is
// mounted.
func TestFlushThroughMiddleware(t *testing.T) {
	daemon := xraytest.NewDaemon(t)
	m, err := New("service", daemon.Addr)
	if err != nil {
		t.Fatalf("failed to create middleware - %s", err)
	}
	var flushErr error
	h := m(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte("data: hello\n\n")); err != nil {
			t.Errorf("failed to write - %s", err)
		}
		flushErr = http.NewResponseController(w).Flush()
	}))
	ctx := middleware.WithSpan(context.Background(), "trace", "span", "parent")
	rec := httptest.NewRecorder()

	daemon.Read(t, 2, func() {
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx))
	})

	if flushErr != nil {
		t.Errorf("flush failed - %s", flushErr)
	}
	if !rec.Flushed {
		t.Error("response was not flushed")
	}
}
