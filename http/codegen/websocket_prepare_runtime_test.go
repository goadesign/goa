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

// TestGeneratedWebSocketPrepare exercises an idle stream before its first send.
func TestGeneratedWebSocketPrepare(t *testing.T) {
	runWebSocketPrepareTest(t, serverStreamingWithViewsDSL, generatedWebSocketPrepareTest)
}

func TestGeneratedWebSocketPrepareWithInterceptors(t *testing.T) {
	runWebSocketPrepareTest(t, func() {
		for _, name := range []string{"logging", "metrics"} {
			dsl.Interceptor(name, func() {
				dsl.ReadStreamingResult(func() {
					dsl.Attribute("id")
				})
			})
		}
		dsl.API("streaming", func() {
			dsl.ServerInterceptor("logging", "metrics")
		})
		serverStreamingUserTypeDSL()
	}, generatedInterceptedWebSocketTest)
}

func runWebSocketPrepareTest(t *testing.T, design func(), test string) {
	t.Helper()
	plan := linkedHTTPPlanForRoot(t, expr.RunDSL(t, design))
	files, err := service.Files(plan.servicePlan)
	require.NoError(t, err)
	files = append(files, plan.ServerFiles()...)
	files = append(files, plan.ServerTypeFiles()...)
	files = append(files, plan.PathFiles()...)

	dir := t.TempDir()
	writeHTTPGeneratedModule(t, dir)
	for _, file := range files {
		_, err := file.Render(dir)
		require.NoError(t, err)
	}
	path := filepath.Join(dir, "gen", "http", "test_service", "server", "prepare_test.go")
	require.NoError(t, os.WriteFile(path, []byte(test), 0o600))
	parallelHTTPTest(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/test_service/server")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "run generated WebSocket server test:\n%s", out)
}

const generatedInterceptedWebSocketTest = `package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	service "generated.local/gen/test_service"
	goahttp "goa.design/goa/v3/http"
	goa "goa.design/goa/v3/pkg"
)

type interceptedService struct {
	events []string
	done chan struct{}
}

func (s *interceptedService) Logging(ctx context.Context, info service.LoggingInfo, next goa.Endpoint) (any, error) {
	s.events = append(s.events, "logging")
	return next(ctx, info.RawPayload())
}

func (s *interceptedService) Metrics(ctx context.Context, info service.MetricsInfo, next goa.Endpoint) (any, error) {
	s.events = append(s.events, "metrics")
	return next(ctx, info.RawPayload())
}

func (s *interceptedService) StreamUser(ctx context.Context, stream service.StreamUserServerStream) error {
	defer close(s.done)
	if err := goahttp.PrepareWebSocket(stream); err != nil {
		return err
	}
	s.events = append(s.events, "send")
	if err := stream.Send(&service.User{ID: "1", Name: "Ada"}); err != nil {
		return err
	}
	return stream.Close()
}

func TestPrepareThroughInterceptors(t *testing.T) {
	s := &interceptedService{done: make(chan struct{})}
	configurer := NewConnConfigurer(func(conn *websocket.Conn, cancel context.CancelFunc) *websocket.Conn {
		s.events = append(s.events, "ping")
		deadline := time.Now().Add(5 * time.Second)
		assert.NoError(t, conn.WriteControl(websocket.PingMessage, []byte("idle"), deadline))
		return conn
	})
	mux := goahttp.NewMuxer()
	New(service.NewEndpoints(s, s), mux, goahttp.RequestDecoder, goahttp.ResponseEncoder,
		nil, nil, &websocket.Upgrader{}, configurer).Mount(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/stream/user"
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, ws.Close())
	}()
	var ping string
	ws.SetPingHandler(func(data string) error {
		ping = data
		return nil
	})
	require.NoError(t, ws.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, body, err := ws.ReadMessage()
	require.NoError(t, err)
	require.Equal(t, "idle", ping)
	require.JSONEq(t, "{\"id\":\"1\",\"name\":\"Ada\"}", string(body))
	select {
	case <-s.done:
		require.Len(t, s.events, 4)
		require.Equal(t, []string{"ping", "send"}, s.events[:2])
		require.ElementsMatch(t, []string{"logging", "metrics"}, s.events[2:])
	case <-time.After(5*time.Second):
		t.Fatal("stream did not close")
	}
}
`

const generatedWebSocketPrepareTest = `package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	service "generated.local/gen/test_service"
	goahttp "goa.design/goa/v3/http"
)

func TestPrepareBeforeSend(t *testing.T) {
	require.Implements(t, (*goahttp.WebSocketPreparer)(nil), new(StreamUserWithViewsServerStream))
	for _, tc := range []struct{ view, header, other, body string }{
		{"", "default", "tiny", "{\"id\":\"1\",\"name\":\"Ada\"}"},
		{"tiny", "tiny", "default", "{\"id\":\"1\"}"},
	} {
		t.Run(tc.header, func(t *testing.T) {
			done := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(done)
				calls := 0
				stream := &StreamUserWithViewsServerStream{
					w: w, r: r, upgrader: &websocket.Upgrader{},
					configurer: func(conn *websocket.Conn, cancel context.CancelFunc) *websocket.Conn {
						calls++
						deadline := time.Now().Add(5 * time.Second)
						assert.NoError(t, conn.WriteControl(websocket.PingMessage, []byte("idle"), deadline))
						return conn
					},
				}
				var s service.StreamUserWithViewsServerStream = stream
				p := s.(goahttp.WebSocketPreparer)
				s.SetView("unknown")
				assert.Error(t, p.Prepare())
				assert.Zero(t, calls)
				s.SetView(tc.view)
				if !assert.NoError(t, p.Prepare()) {
					return
				}
				assert.Equal(t, 1, calls)
				assert.NoError(t, p.Prepare())
				user := &service.User{ID: "1", Name: "Ada"}
				s.SetView(tc.other)
				assert.Error(t, p.Prepare())
				assert.Error(t, s.Send(user))
				s.SetView(tc.view)
				assert.NoError(t, s.Send(user))
				s.SetView(tc.other)
				assert.NoError(t, s.Close())
				assert.Equal(t, 1, calls)
			}))
			defer server.Close()
			ws, res, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
			require.NoError(t, err)
			defer func() { require.NoError(t, ws.Close()) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("stream did not close")
			}
			require.Equal(t, tc.header, res.Header.Get("goa-view"))
			var ping string
			ws.SetPingHandler(func(data string) error {
				ping = data
				return nil
			})
			require.NoError(t, ws.SetReadDeadline(time.Now().Add(5*time.Second)))
			_, body, err := ws.ReadMessage()
			require.NoError(t, err)
			require.Equal(t, "idle", ping)
			require.JSONEq(t, tc.body, string(body))
			_, _, err = ws.ReadMessage()
			require.True(t, websocket.IsCloseError(err, websocket.CloseNormalClosure))
		})
	}
}

type failedUpgrade struct {
	calls int
	err error
}

func (u *failedUpgrade) Upgrade(http.ResponseWriter, *http.Request, http.Header) (*websocket.Conn, error) {
	u.calls++
	return nil, u.err
}

func TestPrepareRemembersFailure(t *testing.T) {
	u := &failedUpgrade{err: errors.New("handshake failed")}
	s := &StreamUserWithViewsServerStream{upgrader: u}
	require.NoError(t, goahttp.PrepareWebSocket(struct{}{}))
	require.ErrorIs(t, goahttp.PrepareWebSocket(s), u.err)
	require.ErrorIs(t, s.Prepare(), u.err)
	require.ErrorIs(t, s.Send(nil), u.err)
	require.ErrorIs(t, s.Close(), u.err)
	require.Equal(t, 1, u.calls)
}
`
