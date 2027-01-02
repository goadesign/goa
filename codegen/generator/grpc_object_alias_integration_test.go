// This test exercises protobuf messages for named types based on objects.
package generator

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
)

func TestGenerateGRPCObjectAliases(t *testing.T) {
	codegen.RunDSL(t, func() {
		base := dsl.Type("Base", func() {
			dsl.Field(1, "value", dsl.String)
			dsl.OneOf("content", func() {
				dsl.TypeName("Content")
				dsl.Field(2, "text", dsl.String)
				dsl.Field(3, "count", dsl.Int)
			})
			dsl.Field(4, "next", "Alias")
			dsl.Required("value")
		})
		alias := dsl.Type("Alias", base, func() {
			dsl.Meta("struct:name:proto", "Aliased")
		})
		marker := dsl.Type("Marker", dsl.Empty)
		markerAlias := dsl.Type("MarkerAlias", marker)
		packet := dsl.Type("Packet", func() {
			dsl.Field(1, "alias", alias)
			dsl.Field(2, "base", base)
			dsl.Field(3, "marker", markerAlias)
			dsl.Field(4, "items", dsl.ArrayOf(alias))
			dsl.Required("alias")
		})
		dsl.Service("sample", func() {
			dsl.Method("exchange", func() {
				dsl.Payload(packet)
				dsl.Result(packet)
				dsl.GRPC(func() {})
			})
		})
	})
	moduleDir := filepath.Join(t.TempDir(), codegen.Gendir)
	writeGeneratedModule(t, moduleDir, "generated.local/gen")
	_, err := Generate(filepath.Dir(moduleDir), "gen", false)
	require.NoError(t, err)
	writeGeneratedContractTest(t, moduleDir, "checks", grpcObjectAliasRoundTrip)
	runGeneratedTests(t, moduleDir)
}

const grpcObjectAliasRoundTrip = `package checks

import (
	"context"
	"reflect"
	"testing"

	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"

	"generated.local/gen/grpc/sample/client"
	pb "generated.local/gen/grpc/sample/pb"
	"generated.local/gen/grpc/sample/server"
	"generated.local/gen/sample"
)

func TestObjectAliasRoundTrip(t *testing.T) {
	ctx := context.Background()
	alias := &sample.Alias{
		Value: "alias",
		Content: sample.NewContentText("named"),
		Next: &sample.Alias{Value: "next"},
	}
	input := &sample.Packet{
		Alias: alias,
		Base: &sample.Base{Value: "base", Content: sample.NewContentCount(3)},
		Marker: &sample.MarkerAlias{},
		Items: []*sample.Alias{alias},
	}
	encoded, err := client.EncodeExchangeRequest(ctx, input, &metadata.MD{})
	if err != nil {
		t.Fatal(err)
	}
	request := new(pb.ExchangeRequest)
	transfer(t, encoded.(proto.Message), request)
	var wireAlias *pb.Aliased = request.GetAlias()
	if wireAlias.GetValue() != "alias" {
		t.Fatalf("request used the wrong protobuf message: %v", request)
	}
	payload, err := server.DecodeExchangeRequest(ctx, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = server.EncodeExchangeResponse(ctx, payload, &metadata.MD{}, &metadata.MD{})
	if err != nil {
		t.Fatal(err)
	}
	response := new(pb.ExchangeResponse)
	transfer(t, encoded.(proto.Message), response)
	decoded, err := client.DecodeExchangeResponse(ctx, response, nil, nil)
	if err != nil || !reflect.DeepEqual(input, decoded) {
		t.Fatalf("round trip returned %#v, %v, want %#v", decoded, err, input)
	}
	wireAlias.Value = nil
	if _, err := server.DecodeExchangeRequest(ctx, request, nil); err == nil {
		t.Fatal("accepted an alias missing the base type's required value")
	}
}

func transfer(t *testing.T, source, target proto.Message) {
	t.Helper()
	data, err := proto.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}
`
