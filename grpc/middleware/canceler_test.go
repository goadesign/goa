package middleware_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcm "goa.design/goa/v3/grpc/middleware"
)

type (
	testCancelerStream struct {
		grpc.ServerStream
	}

	// testShutdownStream calls shutdown while the interceptor reads the stream
	// context, that is after the interceptor accepted the stream.
	testShutdownStream struct {
		grpc.ServerStream
		shutdown func()
	}
)

func (s *testShutdownStream) Context() context.Context {
	s.shutdown()
	return context.Background()
}

func TestStreamCanceler(t *testing.T) {
	var (
		stream = &grpc.StreamServerInfo{
			FullMethod: "Test.Test",
		}
	)
	cases := []struct {
		name        string
		stream      grpc.ServerStream
		handlerFunc func(wg *sync.WaitGroup) grpc.StreamHandler
	}{
		{
			name:   "handler canceled",
			stream: grpcm.NewWrappedServerStream(context.Background(), &testCancelerStream{}),
			handlerFunc: func(wg *sync.WaitGroup) grpc.StreamHandler {
				return func(srv any, stream grpc.ServerStream) error {
					wg.Done()
					<-stream.Context().Done() // block until canceled
					return nil
				}
			},
		},
		{
			name:   "handler not canceled",
			stream: grpcm.NewWrappedServerStream(context.Background(), &testCancelerStream{}),
			handlerFunc: func(wg *sync.WaitGroup) grpc.StreamHandler {
				return func(srv any, stream grpc.ServerStream) error {
					wg.Done()
					// don't block, finish before being canceled
					return nil
				}
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			interceptor := grpcm.StreamCanceler(ctx)
			var wg sync.WaitGroup
			wg.Add(1)
			go func(t *testing.T) {
				assert.NoError(t, interceptor(nil, c.stream, stream, c.handlerFunc(&wg)))
			}(t)
			wg.Wait()
			cancel()
		})
	}
}

// TestStreamCancelerCancelsStreamStartedDuringShutdown checks a stream that was
// accepted just before the canceler context was canceled.
func TestStreamCancelerCancelsStreamStartedDuringShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	interceptor := grpcm.StreamCanceler(ctx)
	info := &grpc.StreamServerInfo{FullMethod: "Test.Test"}
	stream := &testShutdownStream{shutdown: func() {
		cancel()
		// Wait until the canceler rejects new streams, then give it time to
		// finish canceling the streams it knows about.
		idle := grpcm.NewWrappedServerStream(context.Background(), &testCancelerStream{})
		accept := func(any, grpc.ServerStream) error { return nil }
		require.Eventually(t, func() bool {
			return status.Code(interceptor(nil, idle, info, accept)) == codes.Unavailable
		}, time.Second, time.Millisecond)
		time.Sleep(10 * time.Millisecond)
	}}

	err := interceptor(nil, stream, info, func(_ any, stream grpc.ServerStream) error {
		select {
		case <-stream.Context().Done():
			return nil
		case <-time.After(time.Second):
			return errors.New("stream was not canceled")
		}
	})

	require.NoError(t, err)
}
