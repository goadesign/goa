// These tests compile and run generated gRPC conversions for Goa types mapped
// to protobuf messages that Goa does not generate.
package codegen

import (
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/codegen/service"
	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
	httpcodegen "goa.design/goa/v3/http/codegen"
)

// TestExternalMessageConversions generates one service whose methods map Goa
// types to google.protobuf messages in every supported shape, compiles the
// generated server, client, and command-line code once, and round-trips values
// through protobuf bytes. Required fields of a mapped type are plain values and
// optional fields are pointers. The Tick method is also exposed over HTTP,
// whose bodies still use pointers.
func TestExternalMessageConversions(t *testing.T) {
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
	protoFiles, err := filepath.Glob(filepath.Join(directory, "gen", "grpc", "clock", "pb", "*.proto"))
	require.NoError(t, err)
	require.Len(t, protoFiles, 1)
	proto, err := os.ReadFile(protoFiles[0])
	require.NoError(t, err)
	for _, duplicate := range []string{"message Timestamp2", "message Stamp2"} {
		require.False(t, strings.Contains(string(proto), duplicate), "a type used mapped and unmapped must keep one message")
	}
	source, err := format.Source([]byte(externalMessageRuntimeTest))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "clock_test.go"), source, 0o600))
	compileProtobufDescriptorModule(t, directory)
}

// TestExternalMessageRules checks which designs generation accepts when a
// field is mapped to an external message. Rules that Goa would have to check
// on that message are rejected. A recursive mapped type must also finish.
func TestExternalMessageRules(t *testing.T) {
	const rejected = `method "Tick": a field is mapped to protobuf message "google.protobuf.Timestamp"`
	cases := []struct {
		Name string
		// Payload declares the types of the case and returns its payload.
		Payload func() func()
		Error   string
	}{
		{
			Name: "range on a named type",
			Payload: func() func() {
				timestamp := d.Type("Timestamp", func() {
					d.Field(1, "seconds", d.Int64)
					d.Field(2, "nanos", d.Int32, func() {
						d.Minimum(0)
						d.Maximum(999999999)
					})
					d.Required("seconds", "nanos")
				})
				return func() {
					d.Field(1, "at", timestamp, mapToTimestamp)
				}
			},
			Error: rejected,
		},
		{
			Name: "range on an inline object",
			Payload: func() func() {
				return func() {
					d.Field(1, "at", func() {
						mapToTimestamp()
						d.Field(1, "seconds", d.Int64)
						d.Field(2, "nanos", d.Int32, func() {
							d.Minimum(0)
						})
					})
				}
			},
			Error: rejected,
		},
		{
			Name: "required message field",
			Payload: func() func() {
				inner := d.Type("Inner", func() {
					d.Field(1, "seconds", d.Int64)
				})
				outer := d.Type("Outer", func() {
					d.Field(1, "inner", inner, mapToTimestamp)
					d.Required("inner")
				})
				return func() {
					d.Field(1, "at", outer, mapToTimestamp)
				}
			},
			Error: rejected,
		},
		{
			Name: "nested collections in a type also used unmapped",
			Payload: func() func() {
				series := d.Type("Series", func() {
					d.Field(1, "rows", d.ArrayOf(d.ArrayOf(d.Int32)))
					d.Field(2, "labels", func() {
						d.Field(1, "unit", d.String)
					})
				})
				return func() {
					d.Field(1, "at", series, mapToTimestamp)
					d.Field(2, "plain", series)
				}
			},
		},
		{
			Name: "range on a type that carries the mapping on its own definition",
			Payload: func() func() {
				timestamp := d.Type("Timestamp", func() {
					mapToTimestamp()
					d.Field(1, "seconds", d.Int64)
					d.Field(2, "nanos", d.Int32, func() {
						d.Minimum(0)
					})
				})
				return func() {
					d.Field(1, "at", timestamp)
				}
			},
		},
		{
			Name: "recursive type",
			Payload: func() func() {
				d.Type("Chain", func() {
					d.Field(1, "seconds", d.Int64)
					d.Field(2, "next", "Chain", mapToTimestamp)
					d.Field(3, "all", d.ArrayOf("Chain", mapToTimestamp))
				})
				return func() {
					d.Field(1, "at", "Chain", mapToTimestamp)
					d.Field(2, "plain", "Chain")
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			root := expr.RunDSL(t, func() {
				payload := c.Payload()
				d.Service("Clock", func() {
					d.Method("Tick", func() {
						d.Payload(payload)
						d.GRPC(func() {})
					})
				})
			})
			generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
			_, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
			if c.Error == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, c.Error)
		})
	}
}

// TestExternalEnumIsNotAnExternalMessage checks that the rules of a primitive
// type mapped to an external protobuf enum stay with Goa's own validation.
func TestExternalEnumIsNotAnExternalMessage(t *testing.T) {
	root := expr.RunDSL(t, func() {
		null := d.Type("Null", d.Int32, func() {
			d.Enum(0)
		})
		d.Service("Clock", func() {
			d.Method("Tick", func() {
				d.Payload(func() {
					d.Field(1, "null", null, func() {
						d.Meta("struct:field:proto", "google.protobuf.NullValue", "google/protobuf/struct.proto",
							"NullValue", "google.golang.org/protobuf/types/known/structpb")
					})
				})
				d.GRPC(func() {})
			})
		})
	})
	request := root.API.GRPC.Services[0].GRPCEndpoints[0].Request
	require.NoError(t, codegen.Walk(request, uncheckedExternalMessageRule))
}

// mapToTimestamp maps the enclosing field to google.protobuf.Timestamp.
func mapToTimestamp() {
	d.Meta("struct:field:proto", "google.protobuf.Timestamp", "google/protobuf/timestamp.proto",
		"Timestamp", "google.golang.org/protobuf/types/known/timestamppb")
}

// externalMessageDSL describes a service with one method per shape in which a
// mapped type can appear: required fields, a Bytes field with a default, a
// required field with a default, an optional field of a message that stores
// it as a pointer, a result view, an optional field of a nested type, a type
// that is also used unmapped, a result type that is also used unmapped, an
// array, an array of arrays, a map, and a union.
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
	file := d.Type("File", func() {
		d.Field(1, "name", d.String)
	})
	defaultedBytes := d.Type("DefaultedBytes", func() {
		d.Field(1, "value", d.Bytes, func() {
			d.Default([]byte("x"))
		})
	})
	requiredCount := d.Type("RequiredCount", func() {
		d.Field(1, "value", d.Int32, func() {
			d.Default(5)
		})
		d.Required("value")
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
	stamp := d.ResultType("application/vnd.clock.stamp", func() {
		d.TypeName("Stamp")
		d.Attributes(func() {
			seconds()
			nanos()
			d.Required("seconds", "nanos")
		})
	})
	stamps := func() {
		d.Field(1, "plain", stamp)
		d.Field(2, "at", stamp, mapToTimestamp)
	}
	stamped := d.ResultType("application/vnd.clock.stamped", func() {
		d.TypeName("Stamped")
		d.Attributes(stamps)
	})
	outer := d.Type("Outer", func() {
		d.Field(1, "at", timestamp, mapToTimestamp)
	})
	tick := func() {
		d.Field(1, "at", timestamp, mapToTimestamp)
		d.Required("at")
	}
	defaulted := func() {
		d.Field(2, "blob", defaultedBytes, func() {
			d.Meta("struct:field:proto", "google.protobuf.BytesValue", "google/protobuf/wrappers.proto",
				"BytesValue", "google.golang.org/protobuf/types/known/wrapperspb")
		})
		d.Field(3, "count", requiredCount, func() {
			d.Meta("struct:field:proto", "google.protobuf.Int32Value", "google/protobuf/wrappers.proto",
				"Int32Value", "google.golang.org/protobuf/types/known/wrapperspb")
		})
		d.Required("blob")
	}
	nested := func() {
		d.Field(1, "outer", outer)
		d.Required("outer")
	}
	optional := func() {
		d.Field(1, "file", file, func() {
			d.Meta("struct:field:proto", "google.protobuf.FileDescriptorProto", "google/protobuf/descriptor.proto",
				"FileDescriptorProto", "google.golang.org/protobuf/types/descriptorpb")
		})
		d.Required("file")
	}
	shared := func() {
		d.Field(1, "at", timestamp, mapToTimestamp)
		d.Field(2, "plain", timestamp)
	}
	mappedOnDefinition := d.Type("MappedOnDefinition", func() {
		mapToTimestamp()
		seconds()
		nanos()
		d.Required("seconds", "nanos")
	})
	generated := func() {
		d.Field(1, "at", mappedOnDefinition)
		d.Required("at")
	}
	keyed := d.Type("Keyed", func() {
		d.Field(1, "byName", d.MapOf(d.String, timestamp, func() {
			d.Elem(mapToTimestamp)
		}))
		d.OneOf("kind", func() {
			d.Field(2, "at", timestamp, mapToTimestamp)
			d.Field(3, "label", d.String)
		})
	})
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
		d.Method("Optional", func() {
			d.Payload(optional)
			d.Result(optional)
			d.GRPC(func() {})
		})
		d.Method("Shared", func() {
			d.Payload(shared)
			d.Result(shared)
			d.GRPC(func() {})
		})
		d.Method("Generated", func() {
			d.Payload(generated)
			d.Result(generated)
			d.GRPC(func() {})
		})
		d.Method("Stamped", func() {
			d.Payload(stamps)
			d.Result(stamped)
			d.GRPC(func() {})
		})
		d.Method("Keyed", func() {
			d.Payload(keyed)
			d.Result(keyed)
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
 "encoding/json"
 "testing"

 "github.com/stretchr/testify/require"
 genclock "generated.local/gen/clock"
 genviews "generated.local/gen/clock/views"
 genhttpclient "generated.local/gen/http/clock/client"
 genhttpserver "generated.local/gen/http/clock/server"
 gengrpcclient "generated.local/gen/grpc/clock/client"
 gengrpcserver "generated.local/gen/grpc/clock/server"
 genpb "generated.local/gen/grpc/clock/pb"
 "google.golang.org/protobuf/proto"
 "google.golang.org/protobuf/types/descriptorpb"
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

  body, err := json.Marshal(genhttpclient.NewTickRequestBody(payload))
  require.NoError(t, err)
  var httpRequest genhttpserver.TickRequestBody
  require.NoError(t, json.Unmarshal(body, &httpRequest))
  require.Equal(t, payload, genhttpserver.NewTickPayload(&httpRequest))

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

func TestBytesDefaultReplacesOmittedValue(t *testing.T) {
 omitted := gengrpcserver.NewDefaultedPayload(&genpb.DefaultedRequest{Blob: &wrapperspb.BytesValue{}})
 require.Equal(t, []byte("x"), omitted.Blob.Value)

 sent := gengrpcserver.NewDefaultedPayload(&genpb.DefaultedRequest{Blob: &wrapperspb.BytesValue{Value: []byte("y")}})
 require.Equal(t, []byte("y"), sent.Blob.Value)
}

func TestRequiredFieldKeepsSentValue(t *testing.T) {
 for _, value := range []int32{0, 9} {
  payload := gengrpcserver.NewDefaultedPayload(&genpb.DefaultedRequest{
   Blob:  &wrapperspb.BytesValue{},
   Count: &wrapperspb.Int32Value{Value: value},
  })
  require.Equal(t, value, payload.Count.Value)
 }
}

func TestOptionalFieldsStayPointers(t *testing.T) {
 empty := ""
 for _, name := range []*string{nil, &empty} {
  wire, err := proto.Marshal(&genpb.OptionalRequest{File: &descriptorpb.FileDescriptorProto{Name: name}})
  require.NoError(t, err)
  request := new(genpb.OptionalRequest)
  require.NoError(t, proto.Unmarshal(wire, request))
  require.NoError(t, gengrpcserver.ValidateOptionalRequest(request))
  payload := gengrpcserver.NewOptionalPayload(request)
  require.Equal(t, name, payload.File.Name)

  message := gengrpcclient.NewProtoOptionalRequest(payload)
  require.Equal(t, name, message.File.Name)
 }
}

func TestUnmappedUseKeepsItsRules(t *testing.T) {
 mapped := &genpb.SharedRequest{At: &timestamppb.Timestamp{}}
 require.NoError(t, gengrpcserver.ValidateSharedRequest(mapped))
 unmapped := &genpb.SharedRequest{Plain: &genpb.Timestamp{}}
 require.Error(t, gengrpcserver.ValidateSharedRequest(unmapped))
}

func TestMappingOnDefinitionKeepsGeneratedMessage(t *testing.T) {
 seconds, nanos := int64(7), int32(9)
 complete := &genpb.GeneratedRequest{At: &genpb.MappedOnDefinition{Seconds: &seconds, Nanos: &nanos}}
 require.NoError(t, gengrpcserver.ValidateGeneratedRequest(complete))
 require.Equal(t, seconds, gengrpcserver.NewGeneratedPayload(complete).At.Seconds)
 empty := &genpb.GeneratedRequest{At: &genpb.MappedOnDefinition{}}
 require.Error(t, gengrpcserver.ValidateGeneratedRequest(empty))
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

func TestResultTypeUsedMappedAndUnmapped(t *testing.T) {
 seconds, nanos := int64(1732480000), int32(123)
 response := gengrpcserver.NewProtoStampedResponse(&genviews.StampedView{
  Plain: &genviews.StampView{Seconds: &seconds, Nanos: &nanos},
  At:    &genviews.StampView{Seconds: &seconds, Nanos: &nanos},
 })
 require.Equal(t, seconds, *response.Plain.Seconds)
 require.Equal(t, nanos, response.At.Nanos)
 require.NoError(t, gengrpcclient.ValidateStampedResponse(response))

 result := gengrpcclient.NewStampedResult(response)
 require.Equal(t, nanos, *result.Plain.Nanos)
 require.Equal(t, seconds, *result.At.Seconds)

 response.Plain = &genpb.Stamp{}
 require.Error(t, gengrpcclient.ValidateStampedResponse(response))
 response.Plain = nil
 response.At = &timestamppb.Timestamp{}
 require.NoError(t, gengrpcclient.ValidateStampedResponse(response))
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
