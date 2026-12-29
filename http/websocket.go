package http

import (
	"context"
	"net/http"

	"github.com/gorilla/websocket"
)

type (
	// WebSocketPreparer is implemented by generated HTTP server streams.
	// A handler can use a type assertion to start connection hooks such as
	// heartbeats while it waits for the first message. Call Prepare after
	// application checks and any SetView call: a successful upgrade commits
	// the response and fixes the result view.
	//
	//	if p, ok := stream.(goahttp.WebSocketPreparer); ok {
	//		if err := p.Prepare(); err != nil {
	//			return err
	//		}
	//	}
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
