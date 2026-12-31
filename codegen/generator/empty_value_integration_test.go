// This test exercises empty objects through generated service and transport types.
package generator

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

func TestGenerateEmptyValuesAcrossTransports(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		value := dsl.Type("Value", func() {
			dsl.Field(1, "direct", dsl.Empty)
			dsl.Field(2, "items", dsl.ArrayOf(dsl.Empty))
			dsl.Field(3, "values", dsl.MapOf(dsl.String, dsl.Empty))
			dsl.OneOf("choice", func() {
				dsl.TypeName("Choice")
				dsl.Field(4, "empty", dsl.Empty)
				dsl.Field(5, "text", dsl.String)
			})
		})
		shared := dsl.Type("Shared", func() {
			dsl.Field(1, "value", dsl.Empty)
			dsl.Field(2, "label", dsl.String)
		})
		marker := dsl.Type("Marker", dsl.Empty)
		report := dsl.ResultType("application/vnd.example.report", func() {
			dsl.TypeName("Report")
			dsl.Field(1, "direct", dsl.Empty)
			dsl.Field(2, "marker", marker)
			dsl.OneOf("status", func() {
				dsl.TypeName("ReportStatus")
				dsl.Field(3, "empty", dsl.Empty)
				dsl.Field(4, "text", dsl.String)
			})
			dsl.View("default", func() {
				dsl.Attribute("direct")
				dsl.Attribute("marker")
				dsl.Attribute("status")
			})
			dsl.View("compact", func() {
				dsl.Attribute("status")
			})
		})
		dsl.Service("empties", func() {
			dsl.Method("keyed", func() {
				dsl.Payload(dsl.MapOf(dsl.Empty, dsl.String))
				dsl.Result(dsl.MapOf(dsl.Empty, dsl.String))
				dsl.HTTP(func() { dsl.POST("/keyed") })
			})
			dsl.Method("exchange", func() {
				dsl.Payload(value)
				dsl.Result(value)
				dsl.HTTP(func() { dsl.POST("/exchange") })
				dsl.GRPC(func() {})
			})
			dsl.Method("share", func() {
				dsl.Payload(func() { dsl.Field(1, "shared", shared) })
				dsl.Result(func() {
					dsl.Field(1, "shared", shared)
					dsl.Field(2, "value", dsl.Empty)
				})
				dsl.GRPC(func() {})
			})
			dsl.Method("report", func() {
				dsl.Result(report)
				dsl.GRPC(func() {})
			})
			dsl.Method("array", func() {
				dsl.Payload(dsl.ArrayOf(dsl.Empty))
				dsl.Error("bad", dsl.ArrayOf(dsl.Empty))
				dsl.HTTP(func() {
					dsl.POST("/array")
					dsl.Response("bad", dsl.StatusBadRequest)
				})
			})
			dsl.Method("list", func() {
				dsl.Result(dsl.ArrayOf(dsl.Empty))
			})
			dsl.Method("table", func() {
				dsl.Payload(dsl.MapOf(dsl.String, dsl.Empty))
			})
			dsl.Method("raw", func() {
				dsl.Payload(dsl.ArrayOf(&expr.Object{}))
				dsl.Result(dsl.MapOf(dsl.String, &expr.Object{}))
			})
		})
	})
	name, definition := expr.Empty.TypeName, expr.Empty.Attribute()
	metadata := definition.Meta.Dup()
	moduleDir := filepath.Join(t.TempDir(), codegen.Gendir)
	writeGeneratedModule(t, moduleDir, "generated.local/gen")
	_, err := Generate(filepath.Dir(moduleDir), "gen", false)
	require.NoError(t, err)
	require.Equal(t, name, expr.Empty.TypeName)
	require.Same(t, definition, expr.Empty.Attribute())
	require.Equal(t, metadata, definition.Meta.Dup())
	require.Same(t, expr.Empty, root.Services[0].Method("report").Payload.Type)
	writeGeneratedContractTest(t, moduleDir, filepath.Join("http", "empties", "server"), emptyHTTPRoundTrip)
	writeGeneratedContractTest(t, moduleDir, filepath.Join("grpc", "empties", "server"), emptyGRPCRoundTrip)
	runGeneratedTests(t, moduleDir)
}

// emptyHTTPRoundTrip exercises both generated HTTP conversion directions.
const emptyHTTPRoundTrip = `package server
import (
    "bytes"
    "context"
    "encoding/gob"
    "encoding/json"
    "io"
    "net/http"
    "net/http/httptest"
    "net/url"
    "reflect"
    "testing"
    "generated.local/gen/empties"
    client "generated.local/gen/http/empties/client"
    goahttp "goa.design/goa/v3/http"
)

// Check the public service types used by top-level empty collections.
var _ interface {
    Array(context.Context, []*struct{}) error
    Keyed(context.Context, map[*struct{}]string) (map[*struct{}]string, error)
    List(context.Context) ([]*struct{}, error)
    Table(context.Context, map[string]*struct{}) error
    Raw(context.Context, []struct{}) (map[string]struct{}, error)
} = (empties.Service)(nil)

func TestEmptyHTTPRoundTrip(t *testing.T) {
    input := &empties.Value{
        Direct: &struct{}{},
        Items: []*struct{}{{}},
        Values: map[string]*struct{}{"one": {}},
        Choice: empties.NewChoiceEmpty(&struct{}{}),
    }
    for _, direct := range []*struct{}{input.Direct, nil} {
        input.Direct = direct
        encoded, err := json.Marshal(client.NewExchangeRequestBody(input))
        if err != nil { t.Fatal(err) }
        var request ExchangeRequestBody
        if err := json.Unmarshal(encoded, &request); err != nil { t.Fatal(err) }
        encoded, err = json.Marshal(NewExchangeResponseBody(NewExchangeValue(&request)))
        if err != nil { t.Fatal(err) }
        var response client.ExchangeResponseBody
        if err := json.Unmarshal(encoded, &response); err != nil { t.Fatal(err) }
        if result := client.NewExchangeValueOK(&response); !reflect.DeepEqual(input, result) {
            t.Fatalf("empty values changed: got %#v, want %#v", result, input)
        }
    }
}

func TestEmptyHTTPMapKeyRoundTrip(t *testing.T) {
    input := map[*struct{}]string{{}: "sent"}
    output := map[*struct{}]string{{}: "received"}
    endpoints := &empties.Endpoints{Keyed: func(_ context.Context, value any) (any, error) {
        if !hasEmptyKey(value, "sent") {
            t.Errorf("service got %#v, want %#v", value, input)
        }
        return output, nil
    }}
    mux := goahttp.NewMuxer()
    New(endpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, nil, nil).Mount(mux)
    listener := httptest.NewServer(mux)
    defer listener.Close()
    address, err := url.Parse(listener.URL)
    if err != nil {
        t.Fatal(err)
    }
    requestEncoder := func(request *http.Request) goahttp.Encoder {
        request.Header.Set("Content-Type", "application/gob")
        request.Header.Set("Accept", "application/gob")
        return goahttp.EncodingFunc(func(value any) error {
            var body bytes.Buffer
            if err := gob.NewEncoder(&body).Encode(value); err != nil {
                return err
            }
            request.Body = io.NopCloser(&body)
            return nil
        })
    }
    responseDecoder := func(response *http.Response) goahttp.Decoder {
        if got := response.Header.Get("Content-Type"); got != "application/gob" {
            t.Errorf("response Content-Type = %q, want application/gob", got)
        }
        return goahttp.ResponseDecoder(response)
    }
    c := client.NewClient(address.Scheme, address.Host, listener.Client(), requestEncoder, responseDecoder, false)
    result, err := c.Keyed()(context.Background(), input)
    if err != nil || !hasEmptyKey(result, "received") {
        t.Fatalf("got %#v, err %v, want %#v", result, err, output)
    }
}

func hasEmptyKey(value any, expected string) bool {
    entries, ok := value.(map[*struct{}]string)
    if !ok || len(entries) != 1 {
        return false
    }
    for key, value := range entries {
        return key != nil && value == expected
    }
    return false
}
`

// emptyGRPCRoundTrip checks presence survives protobuf encoding and decoding.
const emptyGRPCRoundTrip = `package server
import (
    "reflect"
    "testing"
    "google.golang.org/protobuf/proto"
    "generated.local/gen/empties"
    client "generated.local/gen/grpc/empties/client"
    pb "generated.local/gen/grpc/empties/pb"
)
func TestEmptyGRPCRoundTrip(t *testing.T) {
    input := &empties.Value{
        Direct: &struct{}{},
        Items: []*struct{}{{}},
        Values: map[string]*struct{}{"one": {}},
        Choice: empties.NewChoiceEmpty(&struct{}{}),
    }
    for _, direct := range []*struct{}{input.Direct, nil} {
        input.Direct = direct
        data, err := proto.Marshal(client.NewProtoExchangeRequest(input))
        if err != nil { t.Fatal(err) }
        var request pb.ExchangeRequest
        if err := proto.Unmarshal(data, &request); err != nil { t.Fatal(err) }
        data, err = proto.Marshal(NewProtoExchangeResponse(NewExchangePayload(&request)))
        if err != nil { t.Fatal(err) }
        var response pb.ExchangeResponse
        if err := proto.Unmarshal(data, &response); err != nil { t.Fatal(err) }
        if result := client.NewExchangeResult(&response); !reflect.DeepEqual(input, result) {
            t.Fatalf("empty values changed: got %#v, want %#v", result, input)
        }
    }
}
`
