package http

import (
	"context"
	"net/http"

	"github.com/gorilla/websocket"
)

type (
	// WebSocketPreparer is implemented by generated HTTP server streams.
	// Handlers should use PrepareWebSocket so that preparation also works
	// when server interceptors wrap the stream.
	WebSocketPreparer interface {
		// Prepare upgrades and configures the connection without sending a
		// message. Repeated calls reuse the result of the first upgrade.
		Prepare() error
	}

	// Upgrader is an HTTP connection that is able to upgrade to websocket.
	Upgrader interface {
		// Upgrade upgrades the HTTP connection to the websocket protocol.
		Upgrade(w http.ResponseWriter, r *http.Request, responseHeader http.Header) (*websocket.Conn, error)
	}

	// Dialer creates a websocket connection to a given URL.
	Dialer interface {
		// DialContext creates a client connection to the websocket server.
		DialContext(ctx context.Context, url string, h http.Header) (*websocket.Conn, *http.Response, error)
	}

	// ConnConfigureFunc is used to configure a websocket connection with
	// custom handlers. The cancel function cancels the request context when
	// invoked in the configure function.
	ConnConfigureFunc func(conn *websocket.Conn, cancel context.CancelFunc) *websocket.Conn
)

// PrepareWebSocket starts connection hooks such as heartbeats before the
// first message. Call it after application checks and any SetView call.
// A successful upgrade commits the response and fixes the result view.
//
// PrepareWebSocket follows the Unwrap methods of server stream interceptors
// and returns the first WebSocketPreparer's result. It returns nil for
// streams that do not support WebSocket preparation.
//
//	if err := goahttp.PrepareWebSocket(stream); err != nil {
//		return err
//	}
func PrepareWebSocket(stream any) error {
	for {
		switch s := stream.(type) {
		case WebSocketPreparer:
			return s.Prepare()
		case interface{ Unwrap() any }:
			stream = s.Unwrap()
		default:
			return nil
		}
	}
}
