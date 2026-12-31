// These tests exercise recursive union branches through compiled service and
// transport code, including an inherited declaration used by two Go packages.
package generator

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
)

func TestGenerateInheritedRecursiveUnion(t *testing.T) {
	dir := generateRecursiveUnionModule(t, func() {
		base := dsl.Type("Base", func() {
			dsl.OneOf("choice", func() {
				dsl.TypeName("SharedChoice")
				dsl.Field(1, "record", func() {
					dsl.Field(1, "name", dsl.String)
					dsl.Field(2, "next", "Located")
				})
				dsl.Field(2, "text", dsl.String)
			})
		})
		outer := dsl.Type("Outer", func() {
			dsl.Extend(base)
			dsl.Field(3, "id", dsl.String)
		})
		dsl.Type("Located", func() {
			dsl.Meta("struct:pkg:path", "located")
			dsl.Extend(base)
			dsl.Field(4, "label", dsl.String)
		})
		dsl.Service("things", func() {
			dsl.Method("both", func() {
				dsl.Payload(outer)
				dsl.Result(outer)
				dsl.HTTP(func() { dsl.POST("/both") })
				dsl.GRPC(func() {})
			})
		})
	})
	writeGeneratedContractTest(t, dir, filepath.Join("http", "things", "server"), inheritedChoiceHTTPRoundTrip)
	writeGeneratedContractTest(t, dir, filepath.Join("grpc", "things", "server"), inheritedChoiceGRPCRoundTrip)
	runGeneratedTests(t, dir)
}

func TestGenerateRecursiveHTTPUnion(t *testing.T) {
	dir := generateRecursiveUnionModule(t, func() {
		r := dsl.Type("R", func() {
			dsl.OneOf("c", func() {
				dsl.Field(1, "n", dsl.String)
				dsl.Field(2, "r", "R")
			})
		})
		dsl.Service("sib", func() {
			dsl.Method("show", func() {
				dsl.Payload(r)
				dsl.Result(r)
				dsl.HTTP(func() { dsl.POST("/") })
			})
		})
	})
	writeGeneratedContractTest(t, dir, filepath.Join("http", "sib", "server"), plainRecursiveRoundTrip)
	runGeneratedTests(t, dir)
}

func generateRecursiveUnionModule(t *testing.T, design func()) string {
	t.Helper()
	codegen.RunDSL(t, design)
	dir := filepath.Join(t.TempDir(), codegen.Gendir)
	writeGeneratedModule(t, dir, "generated.local/gen")
	_, err := Generate(filepath.Dir(dir), "gen", false)
	require.NoError(t, err)
	return dir
}

const plainRecursiveRoundTrip = `package server
import (
    "encoding/json"
    "reflect"
    "testing"
    "generated.local/gen/sib"
    client "generated.local/gen/http/sib/client"
)
func TestPlainRecursiveRoundTrip(t *testing.T) {
    input := &sib.R{C: sib.NewCR(&sib.R{C: sib.NewCN("leaf")})}
    encoded, err := json.Marshal(client.NewShowRequestBody(input))
    if err != nil { t.Fatal(err) }
    var request ShowRequestBody
    if err := json.Unmarshal(encoded, &request); err != nil { t.Fatal(err) }
    encoded, err = json.Marshal(NewShowResponseBody(NewShowR(&request)))
    if err != nil { t.Fatal(err) }
    var response client.ShowResponseBody
    if err := json.Unmarshal(encoded, &response); err != nil { t.Fatal(err) }
    if result := client.NewShowROK(&response); !reflect.DeepEqual(input, result) {
        t.Fatalf("recursive choice changed: got %#v, want %#v", result, input)
    }
}
`

const inheritedChoiceInput = `
    outerLabel, innerLabel := "outer", "inner"
    input := &things.Outer{Choice: things.NewSharedChoiceRecord(&things.SharedChoiceBranchRecord{
        Name: &outerLabel,
        Next: &located.Located{Choice: located.NewSharedChoiceRecord(&located.SharedChoiceBranchRecord{
            Name: &innerLabel,
            Next: &located.Located{Choice: located.NewSharedChoiceText("leaf")},
        })},
    })}
`

const inheritedChoiceHTTPRoundTrip = `package server
import (
    "encoding/json"
    "reflect"
    "testing"
    "generated.local/gen/located"
    "generated.local/gen/things"
    client "generated.local/gen/http/things/client"
)
func TestInheritedChoiceHTTPRoundTrip(t *testing.T) {
` + inheritedChoiceInput + `
    encoded, err := json.Marshal(client.NewBothRequestBody(input))
    if err != nil { t.Fatal(err) }
    var request BothRequestBody
    if err := json.Unmarshal(encoded, &request); err != nil { t.Fatal(err) }
    encoded, err = json.Marshal(NewBothResponseBody(NewBothOuter(&request)))
    if err != nil { t.Fatal(err) }
    var response client.BothResponseBody
    if err := json.Unmarshal(encoded, &response); err != nil { t.Fatal(err) }
    if result := client.NewBothOuterOK(&response); !reflect.DeepEqual(input, result) {
        t.Fatalf("recursive choice changed: got %#v, want %#v", result, input)
    }
}
`

const inheritedChoiceGRPCRoundTrip = `package server
import (
    "reflect"
    "testing"
    "google.golang.org/protobuf/proto"
    "generated.local/gen/located"
    "generated.local/gen/things"
    client "generated.local/gen/grpc/things/client"
    pb "generated.local/gen/grpc/things/pb"
)
func TestInheritedChoiceGRPCRoundTrip(t *testing.T) {
` + inheritedChoiceInput + `
    encoded, err := proto.Marshal(client.NewProtoBothRequest(input))
    if err != nil { t.Fatal(err) }
    var request pb.BothRequest
    if err := proto.Unmarshal(encoded, &request); err != nil { t.Fatal(err) }
    encoded, err = proto.Marshal(NewProtoBothResponse(NewBothPayload(&request)))
    if err != nil { t.Fatal(err) }
    var response pb.BothResponse
    if err := proto.Unmarshal(encoded, &response); err != nil { t.Fatal(err) }
    if result := client.NewBothResult(&response); !reflect.DeepEqual(input, result) {
        t.Fatalf("recursive choice changed: got %#v, want %#v", result, input)
    }
}
`
