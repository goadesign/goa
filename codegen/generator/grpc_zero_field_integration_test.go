// This test exercises zero-field service values through generated gRPC code.
package generator

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
)

func TestGenerateGRPCZeroFieldServiceValues(t *testing.T) {
	codegen.RunDSL(t, func() {
		request := dsl.Type("Request", dsl.Empty)
		result := dsl.Type("Result", func() {})
		marker := dsl.ResultType("application/vnd.example.marker", func() {
			dsl.TypeName("Marker")
		})
		missing := dsl.Type("Missing", func() {})
		label := dsl.Type("Label", func() {
			dsl.Field(1, "value", dsl.String)
			dsl.Required("value")
		})
		dsl.Service("zero", func() {
			dsl.Method("exchange", func() {
				dsl.Payload(request)
				dsl.Result(result)
				dsl.GRPC(func() {})
			})
			dsl.Method("stream", func() {
				dsl.Payload(request)
				dsl.StreamingPayload(request)
				dsl.StreamingResult(result)
				dsl.GRPC(func() {})
			})
			dsl.Method("stream-with-payload", func() {
				dsl.Payload(label)
				dsl.StreamingPayload(request)
				dsl.StreamingResult(result)
				dsl.GRPC(func() {})
			})
			dsl.Method("metadata", func() {
				dsl.Payload(label)
				dsl.Result(label)
				dsl.GRPC(func() {
					dsl.Metadata(func() { dsl.Attribute("value") })
					dsl.Response(dsl.CodeOK, func() {
						dsl.Headers(func() { dsl.Attribute("value") })
					})
				})
			})
			dsl.Method("fail", func() {
				dsl.Error("missing", missing)
				dsl.GRPC(func() { dsl.Response("missing", dsl.CodeNotFound) })
			})
			dsl.Method("viewed", func() {
				dsl.Result(marker, func() { dsl.View("default") })
				dsl.GRPC(func() {})
			})
			dsl.Method("viewed-stream", func() {
				dsl.StreamingResult(marker, func() { dsl.View("default") })
				dsl.GRPC(func() {})
			})
		})
	})
	moduleDir := filepath.Join(t.TempDir(), codegen.Gendir)
	writeGeneratedModule(t, moduleDir, "generated.local/gen")
	_, err := Generate(filepath.Dir(moduleDir), "gen", false)
	require.NoError(t, err)
	writeGeneratedContractTest(t, moduleDir, "checks", grpcZeroFieldRoundTrip)
	runGeneratedTests(t, moduleDir)
}

const grpcZeroFieldRoundTrip = `package checks

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"generated.local/gen/grpc/zero/client"
	pb "generated.local/gen/grpc/zero/pb"
	"generated.local/gen/grpc/zero/server"
	"generated.local/gen/zero"
)

type service struct{}

func (service) Exchange(_ context.Context, payload *zero.Request) (*zero.Result, error) {
	if payload == nil {
		return nil, errors.New("received a nil request")
	}
	return nil, nil
}

func (service) Stream(_ context.Context, payload *zero.Request, stream zero.StreamServerStream) error {
	if payload == nil {
		return errors.New("received a nil initial stream payload")
	}
	return echoStream(stream)
}

func (service) StreamWithPayload(_ context.Context, label *zero.Label, stream zero.StreamWithPayloadServerStream) error {
	if label == nil || label.Value != "initial" {
		return errors.New("missing initial stream label")
	}
	return echoStream(stream)
}

func echoStream(stream zero.StreamServerStream) error {
	for {
		payload, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if payload == nil {
			return errors.New("received a nil stream item")
		}
		if err := stream.Send(nil); err != nil {
			return err
		}
	}
}

func (service) Metadata(_ context.Context, label *zero.Label) (*zero.Label, error) {
	return label, nil
}

func (service) Fail(context.Context) error {
	return &zero.Missing{}
}

func (service) Viewed(context.Context) (*zero.Marker, error) {
	return &zero.Marker{}, nil
}

func (service) ViewedStream(_ context.Context, stream zero.ViewedStreamServerStream) error {
	return stream.Send(&zero.Marker{})
}

func TestZeroFieldRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	listener := bufconn.Listen(1 << 16)
	grpcServer := grpc.NewServer()
	pb.RegisterZeroServer(grpcServer, server.New(zero.NewEndpoints(service{}), nil, nil))
	served := make(chan error, 1)
	go func() { served <- grpcServer.Serve(listener) }()
	t.Cleanup(func() {
		grpcServer.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	conn, err := grpc.NewClient("passthrough:///zero",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	rpc := client.NewClient(conn)
	c := zero.NewClient(
		rpc.Exchange(), rpc.Stream(), rpc.StreamWithPayload(), rpc.Metadata(),
		rpc.Fail(), rpc.Viewed(), rpc.ViewedStream(),
	)
	for _, payload := range []*zero.Request{nil, {}} {
		if result, err := c.Exchange(ctx, payload); err != nil || result == nil {
			t.Fatalf("Exchange(%#v) returned %#v, %v", payload, result, err)
		}
	}
	stream, err := c.Stream(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	withPayload, err := c.StreamWithPayload(ctx, &zero.Label{Value: "initial"})
	if err != nil {
		t.Fatal(err)
	}
	for _, stream := range []zero.StreamClientStream{stream, withPayload} {
		for _, payload := range []*zero.Request{nil, {}} {
			if err := stream.Send(payload); err != nil {
				t.Fatal(err)
			}
			if result, err := stream.Recv(); err != nil || result == nil {
				t.Fatalf("stream round trip for %#v returned %#v, %v", payload, result, err)
			}
		}
		if err := stream.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
			t.Fatalf("stream completion returned %v, want EOF", err)
		}
	}
	label := &zero.Label{Value: "metadata"}
	if result, err := c.Metadata(ctx, label); err != nil || result == nil || *result != *label {
		t.Fatalf("metadata round trip returned %#v, %v", result, err)
	}
	var missing *zero.Missing
	if err := c.Fail(ctx); !errors.As(err, &missing) || missing == nil {
		t.Fatalf("Fail returned %T %v, want a typed error", err, err)
	}
	if result, err := c.Viewed(ctx); err != nil || result == nil {
		t.Fatalf("viewed result returned %#v, %v", result, err)
	}
	viewed, err := c.ViewedStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := viewed.Recv(); err != nil || result == nil {
		t.Fatalf("viewed stream result returned %#v, %v", result, err)
	}
	if _, err := viewed.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("viewed stream completion returned %v, want EOF", err)
	}
}
`
