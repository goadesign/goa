// These tests exercise recursive union branches through compiled service and
// transport code, including an inherited declaration used by two Go packages
// and several views of one recursive result type.
package generator

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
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

// TestGenerateGRPCSiblingViews checks that a gRPC result can hold several views
// of one recursive result type, as OneOf branches and as fields. The views come
// in both orders because the first one used to decide what the others sent.
func TestGenerateGRPCSiblingViews(t *testing.T) {
	dir := generateRecursiveUnionModule(t, func() {
		record := dsl.ResultType("application/vnd.record", func() {
			dsl.TypeName("Record")
			dsl.Attributes(func() {
				dsl.Field(1, "id", dsl.String)
				dsl.Field(2, "size", dsl.Int)
				dsl.Field(3, "link", "Link")
			})
			dsl.View("default", func() {
				dsl.Attribute("id")
				dsl.Attribute("size")
				dsl.Attribute("link")
			})
			dsl.View("sized", func() {
				dsl.Attribute("id")
				dsl.Attribute("size")
			})
			dsl.View("linked", func() {
				dsl.Attribute("id")
				dsl.Attribute("link")
			})
		})
		dsl.Type("Link", func() {
			dsl.Field(1, "label", dsl.String)
			dsl.Field(2, "record", "Record")
		})
		holder := func(name string, views ...string) *expr.ResultTypeExpr {
			fields := func(tag int, prefix string) {
				for index, view := range views {
					dsl.Field(tag+index, prefix+view, record, func() { dsl.View(view) })
				}
			}
			return dsl.ResultType("application/vnd."+name, func() {
				dsl.TypeName(name)
				dsl.Attributes(func() {
					fields(1, "field_")
					dsl.OneOf("choice", func() {
						dsl.TypeName(name + "Choice")
						fields(4, "")
					})
				})
			})
		}
		defaultFirst := holder("DefaultFirst", "default", "sized", "linked")
		defaultLast := holder("DefaultLast", "linked", "sized", "default")
		dsl.Service("things", func() {
			dsl.Method("default_first", func() {
				dsl.Result(defaultFirst)
				dsl.GRPC(func() {})
			})
			dsl.Method("default_last", func() {
				dsl.Result(defaultLast)
				dsl.GRPC(func() {})
			})
		})
	})
	source := siblingViewsHeader
	for _, name := range []string{"DefaultFirst", "DefaultLast"} {
		source += strings.ReplaceAll(siblingViewsRoundTrip, "Holder", name)
	}
	writeGeneratedContractTest(t, dir, filepath.Join("grpc", "things", "server"), source)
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

const siblingViewsHeader = `package server
import (
    "context"
    "reflect"
    "testing"
    "google.golang.org/grpc/metadata"
    "google.golang.org/protobuf/proto"
    "generated.local/gen/things"
    client "generated.local/gen/grpc/things/client"
    pb "generated.local/gen/grpc/things/pb"
)
func record(size, link bool) *things.Record {
    id, count, label := "outer", 3, "next"
    result := &things.Record{ID: &id}
    if size { result.Size = &count }
    if link { result.Link = &things.Link{Label: &label, Record: &things.Record{ID: &id}} }
    return result
}
`

// siblingViewsRoundTrip sends a Holder whose records have every field set. Each
// record must arrive with exactly the fields of its own view.
const siblingViewsRoundTrip = `
func TestHolderRoundTrip(t *testing.T) {
    full, sized, linked := record(true, true), record(true, false), record(false, true)
    for name, test := range map[string]struct{ sent, want things.HolderChoice }{
        "default": {things.NewHolderChoiceDefault(full), things.NewHolderChoiceDefault(full)},
        "sized":   {things.NewHolderChoiceSized(full), things.NewHolderChoiceSized(sized)},
        "linked":  {things.NewHolderChoiceLinked(full), things.NewHolderChoiceLinked(linked)},
    } {
        sent := &things.Holder{FieldDefault: full, FieldSized: full, FieldLinked: full, Choice: test.sent}
        want := &things.Holder{FieldDefault: full, FieldSized: sized, FieldLinked: linked, Choice: test.want}
        message, err := EncodeHolderResponse(context.Background(), things.NewViewedHolder(sent, "default"), &metadata.MD{}, &metadata.MD{})
        if err != nil { t.Fatal(err) }
        encoded, err := proto.Marshal(message.(proto.Message))
        if err != nil { t.Fatal(err) }
        response := new(pb.HolderResponse)
        if err := proto.Unmarshal(encoded, response); err != nil { t.Fatal(err) }
        got, err := client.DecodeHolderResponse(context.Background(), response, nil, nil)
        if err != nil { t.Fatal(err) }
        if !reflect.DeepEqual(got, want) {
            t.Errorf("%s branch: got %#v, want %#v", name, got, want)
        }
    }
}
`
