// These tests compile and run generated gRPC conversions for Goa types mapped
// to protobuf messages that Goa does not generate.
package codegen

import (
	"go/format"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen/service"
	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
	httpcodegen "goa.design/goa/v3/http/codegen"
)

// TestExternalMessageFieldsKeepImplicitPresence generates one service whose
// methods map Goa types to google.protobuf messages in every supported shape,
// compiles the generated server, client, and command-line code once, and
// round-trips values through protobuf bytes. The Tick method is also exposed
// over HTTP, whose bodies still use pointers.
func TestExternalMessageFieldsKeepImplicitPresence(t *testing.T) {
	root := expr.RunDSL(t, externalMessageDSL)
	generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
	grpcPlans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
	require.NoError(t, err)
	httpPlans, err := httpcodegen.NewPlans(generation, httpcodegen.PlanInput{Root: root, Service: servicePlans[0]})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlans[0].Link())
	require.NoError(t, grpcPlans[0].Link())
	for _, plan := range httpPlans {
		require.NoError(t, plan.Link())
	}
	files, err := service.Files(servicePlans...)
	require.NoError(t, err)
	files = append(files, grpcPlans[0].ServerFiles()...)
	files = append(files, grpcPlans[0].ClientFiles()...)
	files = append(files, grpcPlans[0].ServerTypeFiles()...)
	files = append(files, grpcPlans[0].ClientTypeFiles()...)
	files = append(files, grpcPlans[0].ClientCLIFiles()...)
	files = append(files, grpcPlans[0].ProtoFiles()...)
	for _, plan := range httpPlans {
		files = append(files, plan.ServerTypeFiles()...)
		files = append(files, plan.ServerFiles()...)
		files = append(files, plan.ClientTypeFiles()...)
		files = append(files, plan.ClientFiles()...)
		files = append(files, plan.PathFiles()...)
	}
	directory := t.TempDir()
	writeProtobufDescriptorModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	source, err := format.Source([]byte(externalMessageRuntimeTest))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "clock_test.go"), source, 0o600))
	compileProtobufDescriptorModule(t, directory)
}

// TestExternalMessageRejectsUncheckedRules checks that generation fails when
// a type mapped to an external message defines a rule that Goa cannot check
// on that message.
func TestExternalMessageRejectsUncheckedRules(t *testing.T) {
	root := expr.RunDSL(t, func() {
		timestamp := d.Type("Timestamp", func() {
			d.Field(1, "seconds", d.Int64)
			d.Field(2, "nanos", d.Int32, func() {
				d.Minimum(0)
				d.Maximum(999999999)
			})
			d.Required("seconds", "nanos")
		})
		d.Service("Clock", func() {
			d.Method("Tick", func() {
				d.Payload(func() {
					d.Field(1, "at", timestamp, mapToTimestamp)
				})
				d.GRPC(func() {})
			})
		})
	})
	generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
	_, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
	require.ErrorContains(t, err, `method "Tick": type "Timestamp" is mapped to protobuf message "google.protobuf.Timestamp"`)
}

// mapToTimestamp maps the enclosing field to google.protobuf.Timestamp.
func mapToTimestamp() {
	d.Meta("struct:field:proto", "google.protobuf.Timestamp", "google/protobuf/timestamp.proto",
		"Timestamp", "google.golang.org/protobuf/types/known/timestamppb")
}

// externalMessageDSL describes a service with one method per shape in which a
// mapped type can appear: a required field, fields with defaults, a result
// view, an optional field of a nested type, an array, and an array of arrays.
func externalMessageDSL() {
	seconds := func(rules ...func()) {
		d.Field(1, "seconds", d.Int64, func() {
			d.Meta("struct:field:proto", "int64")
			for _, rule := range rules {
				rule()
			}
		})
	}
	nanos := func(rules ...func()) {
		d.Field(2, "nanos", d.Int32, func() {
			d.Meta("struct:field:proto", "int32")
			for _, rule := range rules {
				rule()
			}
		})
	}
	timestamp := d.Type("Timestamp", func() {
		seconds()
		nanos()
		d.Required("seconds", "nanos")
	})
	defaultedTimestamp := d.Type("DefaultedTimestamp", func() {
		seconds(func() {
			d.Default(0)
		})
		nanos(func() {
			d.Default(5)
		})
	})
	defaultedBytes := d.Type("DefaultedBytes", func() {
		d.Field(1, "value", d.Bytes, func() {
			d.Default([]byte("x"))
		})
	})
	viewedTimestamp := d.ResultType("application/vnd.clock.timestamp", func() {
		d.TypeName("ViewedTimestamp")
		d.Attributes(func() {
			seconds()
			nanos()
			d.Required("seconds", "nanos")
		})
	})
	viewed := d.ResultType("application/vnd.clock.viewed", func() {
		d.TypeName("Viewed")
		d.Attributes(func() {
			d.Field(1, "at", viewedTimestamp, mapToTimestamp)
			d.Required("at")
		})
	})
	outer := d.Type("Outer", func() {
		d.Field(1, "at", timestamp, mapToTimestamp)
	})
	tick := func() {
		d.Field(1, "at", timestamp, mapToTimestamp)
		d.Required("at")
	}
	defaulted := func() {
		d.Field(1, "at", defaultedTimestamp, mapToTimestamp)
		d.Field(2, "blob", defaultedBytes, func() {
			d.Meta("struct:field:proto", "google.protobuf.BytesValue", "google/protobuf/wrappers.proto",
				"BytesValue", "google.golang.org/protobuf/types/known/wrapperspb")
		})
		d.Required("at", "blob")
	}
	nested := func() {
		d.Field(1, "outer", outer)
		d.Required("outer")
	}
	matrix := func() {
		d.Field(1, "matrix", d.ArrayOf(d.ArrayOf(timestamp, mapToTimestamp)))
		d.Required("matrix")
	}
	d.Service("Clock", func() {
		d.Method("Tick", func() {
			d.Payload(tick)
			d.Result(tick)
			d.GRPC(func() {})
			d.HTTP(func() {
				d.POST("/tick")
			})
		})
		d.Method("Defaulted", func() {
			d.Payload(defaulted)
			d.Result(defaulted)
			d.GRPC(func() {})
		})
		d.Method("View", func() {
			d.Result(viewed)
			d.GRPC(func() {})
		})
		d.Method("Nested", func() {
			d.Payload(nested)
			d.Result(nested)
			d.GRPC(func() {})
		})
		d.Method("List", func() {
			d.Payload(d.ArrayOf(timestamp, mapToTimestamp))
			d.Result(d.ArrayOf(timestamp, mapToTimestamp))
			d.GRPC(func() {})
		})
		d.Method("Matrix", func() {
			d.Payload(matrix)
			d.Result(matrix)
			d.GRPC(func() {})
		})
	})
}

const externalMessageRuntimeTest = `package clock_test

import (
 "testing"

 "github.com/stretchr/testify/require"
 genclock "generated.local/gen/clock"
 genviews "generated.local/gen/clock/views"
 gengrpcclient "generated.local/gen/grpc/clock/client"
 gengrpcserver "generated.local/gen/grpc/clock/server"
 genpb "generated.local/gen/grpc/clock/pb"
 "google.golang.org/protobuf/proto"
 "google.golang.org/protobuf/types/known/timestamppb"
 "google.golang.org/protobuf/types/known/wrapperspb"
)

func TestTimestampRoundTrip(t *testing.T) {
 for _, at := range []*timestamppb.Timestamp{{Seconds: 1732480000, Nanos: 123}, {Seconds: 1732480000}, {}} {
  wire, err := proto.Marshal(&genpb.TickRequest{At: at})
  require.NoError(t, err)
  request := new(genpb.TickRequest)
  require.NoError(t, proto.Unmarshal(wire, request))
  require.NoError(t, gengrpcserver.ValidateTickRequest(request))
  payload := gengrpcserver.NewTickPayload(request)
  require.Equal(t, at.Seconds, payload.At.Seconds)
  require.Equal(t, at.Nanos, payload.At.Nanos)

  message := gengrpcclient.NewProtoTickRequest(payload)
  require.Equal(t, at.Seconds, message.At.Seconds)
  require.Equal(t, at.Nanos, message.At.Nanos)

  response := gengrpcserver.NewProtoTickResponse(&genclock.TickResult{At: payload.At})
  wire, err = proto.Marshal(response)
  require.NoError(t, err)
  decoded := new(genpb.TickResponse)
  require.NoError(t, proto.Unmarshal(wire, decoded))
  require.NoError(t, gengrpcclient.ValidateTickResponse(decoded))
  result := gengrpcclient.NewTickResult(decoded)
  require.Equal(t, at.Seconds, result.At.Seconds)
  require.Equal(t, at.Nanos, result.At.Nanos)
 }
}

func TestMissingTimestampIsRejected(t *testing.T) {
 require.Error(t, gengrpcserver.ValidateTickRequest(&genpb.TickRequest{}))
}

func TestDefaultsReplaceOmittedFields(t *testing.T) {
 omitted := gengrpcserver.NewDefaultedPayload(&genpb.DefaultedRequest{
  At:    &timestamppb.Timestamp{Seconds: 7},
  Blob: &wrapperspb.BytesValue{},
 })
 require.Equal(t, int64(7), omitted.At.Seconds)
 require.Equal(t, int32(5), omitted.At.Nanos)
 require.Equal(t, []byte("x"), omitted.Blob.Value)

 sent := gengrpcserver.NewDefaultedPayload(&genpb.DefaultedRequest{
  At:    &timestamppb.Timestamp{Seconds: 7, Nanos: 9},
  Blob: &wrapperspb.BytesValue{Value: []byte("y")},
 })
 require.Equal(t, int32(9), sent.At.Nanos)
 require.Equal(t, []byte("y"), sent.Blob.Value)
}

func TestViewKeepsPointerFields(t *testing.T) {
 seconds, nanos := int64(1732480000), int32(123)
 response := gengrpcserver.NewProtoViewResponse(&genviews.ViewedView{
  At: &genviews.ViewedTimestampView{Seconds: &seconds, Nanos: &nanos},
 })
 require.Equal(t, seconds, response.At.Seconds)
 require.Equal(t, nanos, response.At.Nanos)

 result := gengrpcclient.NewViewResult(response)
 require.Equal(t, seconds, *result.At.Seconds)
 require.Equal(t, nanos, *result.At.Nanos)
}

func TestNestedAndRepeatedTimestamps(t *testing.T) {
 at := &timestamppb.Timestamp{Seconds: 1732480000, Nanos: 123}

 nested := &genpb.NestedRequest{Outer: &genpb.Outer{}}
 require.NoError(t, gengrpcserver.ValidateNestedRequest(nested))
 require.Nil(t, gengrpcserver.NewNestedPayload(nested).Outer.At)
 nested.Outer.At = at
 require.Equal(t, at.Nanos, gengrpcserver.NewNestedPayload(nested).Outer.At.Nanos)

 list := gengrpcserver.NewListPayload(&genpb.ListRequest{Field: []*timestamppb.Timestamp{at, at}})
 require.Len(t, list, 2)
 require.Equal(t, at.Seconds, list[1].Seconds)

 matrix := gengrpcclient.NewProtoMatrixRequest(&genclock.MatrixPayload{
  Matrix: [][]*genclock.Timestamp{{{Seconds: at.Seconds, Nanos: at.Nanos}}},
 })
 require.Equal(t, at.Nanos, matrix.Matrix[0].Field[0].Nanos)
}
`
