package codegen

import (
	"bytes"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/codegen/cli"
	"goa.design/goa/v3/codegen/testutil"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/grpc/codegen/testdata"
)

func TestClientCLIFiles(t *testing.T) {
	cases := []struct {
		Name string
		DSL  func()
	}{
		{"payload-with-validations", testdata.PayloadWithValidationsDSL},
		{"payload-with-message", testdata.PayloadWithMessageDSL},
	}

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			root := RunGRPCDSL(t, c.DSL)
			services := CreateGRPCServices(root)
			fs := clientCLIFiles(services)
			require.Greater(t, len(fs), 1, "expected at least 2 files")
			require.NotEmpty(t, fs[1].SectionTemplates)
			var buf bytes.Buffer
			for _, s := range fs[1].SectionTemplates {
				require.NoError(t, s.Write(&buf))
			}
			code := codegen.FormatTestCode(t, buf.String())
			testutil.AssertGo(t, "testdata/golden/client_cli_"+c.Name+".go.golden", code)
		})
	}
}

// TestClientCLIFlagPresenceGolden shows how generated gRPC commands preserve
// explicit empty metadata while applying every authored zero-valued default.
func TestClientCLIFlagPresenceGolden(t *testing.T) {
	root := RunGRPCDSL(t, func() {
		dsl.Service("FlagPresence", func() {
			dsl.Method("check", func() {
				dsl.Payload(func() {
					dsl.Field(1, "required", dsl.String)
					dsl.Field(2, "optional", dsl.String)
					dsl.Field(3, "empty", dsl.String, func() {
						dsl.Default("")
					})
					dsl.Field(4, "disabled", dsl.Boolean, func() {
						dsl.Default(false)
					})
					dsl.Field(5, "zero", dsl.Int, func() {
						dsl.Default(0)
					})
					dsl.Required("required")
				})
				dsl.GRPC(func() {
					dsl.Metadata(func() {
						dsl.Attribute("required")
						dsl.Attribute("optional")
						dsl.Attribute("empty")
						dsl.Attribute("disabled")
						dsl.Attribute("zero")
					})
				})
			})
		})
	})
	services := CreateGRPCServices(root)
	files := clientCLIFiles(services)
	require.Len(t, files, 2)

	parser := codegen.SectionsCode(t, files[0].Section("parse-endpoint-grpc"))
	testutil.AssertGo(t, "testdata/golden/client_cli_flag-presence-parse.go.golden", parser)
	builder := codegen.SectionsCode(t, files[1].Section("cli-build-payload"))
	testutil.AssertGo(t, "testdata/golden/client_cli_flag-presence-build.go.golden", builder)
}

// TestReleasedGRPCNamesMatchDeclarations verifies released plugins can read
// final method and validation names without choosing those names themselves.
func TestReleasedGRPCNamesMatchDeclarations(t *testing.T) {
	root := RunGRPCDSL(t, testdata.PayloadWithValidationsDSL)
	services := CreateGRPCServices(root)
	files := clientCLIFiles(services)
	require.Greater(t, len(files), 1)

	build, ok := files[1].SectionTemplates[1].Data.(*cli.BuildFunctionData)
	require.True(t, ok)
	servicePlan := services.servicePlans[0]
	declaration := services.cliPlan.builders[servicePlan.expression.GRPCEndpoints[0]]
	require.NotNil(t, declaration)
	require.Equal(t, declaration.Name(), build.Name)

	service := services.GRPCServices["PayloadWithValidation"]
	require.NotNil(t, service)
	require.NotEmpty(t, service.Endpoints)
	endpoint := service.Endpoints[0]
	require.Equal(t, endpoint.ProtoMethodName, endpoint.ClientMethodName)

	validationRoot := RunGRPCDSL(t, testdata.ElemValidationDSL)
	validationService := CreateGRPCServices(validationRoot).GRPCServices["ServiceElemValidation"]
	require.NotNil(t, validationService)
	require.NotEmpty(t, validationService.Endpoints)
	request := validationService.Endpoints[0].Request
	require.NotNil(t, request)
	require.NotNil(t, request.ServerConvert)
	validation := request.ServerConvert.Validation
	require.NotNil(t, validation)
	require.NotNil(t, validation.Declaration)
	require.Equal(t, validation.Declaration.Name(), validation.Name)
}

// TestClientCLIMessageExampleProjectsDesignAttributeNames verifies that an
// Example authored inside a gRPC Message block with Goa design attribute names
// (without repeating Field declarations) renders protobuf field names in CLI
// help and payload builder hints.
func TestClientCLIMessageExampleProjectsDesignAttributeNames(t *testing.T) {
	root := RunGRPCDSL(t, func() {
		payload := dsl.Type("ListRecordsPayload", func() {
			dsl.Field(1, "TraceID", dsl.String)
			dsl.Field(2, "TenantID", dsl.String)
			dsl.Field(3, "PageSize", dsl.Int32)
		})
		dsl.Service("Catalog", func() {
			dsl.Method("List", func() {
				dsl.Payload(payload)
				dsl.GRPC(func() {
					dsl.Metadata(func() {
						dsl.Attribute("TraceID")
					})
					dsl.Message(func() {
						dsl.Example(dsl.Val{
							"TenantID": "tenant-42",
							"PageSize": 25,
						})
					})
				})
			})
		})
	})

	services := CreateGRPCServices(root)
	files := clientCLIFiles(services)
	require.Len(t, files, 2)

	var usageBuf bytes.Buffer
	for _, s := range files[0].SectionTemplates {
		require.NoError(t, s.Write(&usageBuf))
	}
	usageCode := usageBuf.String()
	require.Contains(t, usageCode, `\"tenant_id\": \"tenant-42\"`)
	require.Contains(t, usageCode, `\"page_size\": 25`)
	require.NotContains(t, usageCode, "TenantID")
	require.NotContains(t, usageCode, "PageSize")

	builderCode := codegen.SectionsCode(t, files[1].Section("cli-build-payload"))
	require.Contains(t, builderCode, `\"tenant_id\": \"tenant-42\"`)
	require.Contains(t, builderCode, `\"page_size\": 25`)
}

// TestClientCLINamedCollectionExamples checks that examples for collection
// entries wrapped in protobuf messages use the generated field names and
// preserve authored map keys.
func TestClientCLINamedCollectionExamples(t *testing.T) {
	cases := []struct {
		name       string
		collection func(expr.UserType) expr.DataType
		example    dsl.Val
		want       string
	}{
		{
			name: "map of named arrays",
			collection: func(item expr.UserType) expr.DataType {
				return dsl.MapOf(dsl.String, dsl.Type("Row", dsl.ArrayOf(item)))
			},
		},
		{
			name: "array of named maps",
			collection: func(item expr.UserType) expr.DataType {
				return dsl.ArrayOf(dsl.Type("Table", dsl.MapOf(dsl.String, item)))
			},
		},
		{
			name: "authored map key named field",
			collection: func(item expr.UserType) expr.DataType {
				return dsl.ArrayOf(dsl.Type("Table", dsl.MapOf(dsl.String, item)))
			},
			example: dsl.Val{"entries": []map[string]dsl.Val{{"field": {"ItemID": "explicit-id"}}}},
			want:    `{"entries":[{"field":{"field":{"item_id":"explicit-id"}}}]}`,
		},
		{
			name: "authored map of named arrays inside an array",
			collection: func(item expr.UserType) expr.DataType {
				row := dsl.Type("Row", dsl.ArrayOf(item))
				return dsl.ArrayOf(dsl.Type("Table", dsl.MapOf(dsl.String, row)))
			},
			example: dsl.Val{"entries": []map[string][]dsl.Val{{"field": {{"ItemID": "explicit-id"}}}}},
			want:    `{"entries":[{"field":{"field":{"field":[{"item_id":"explicit-id"}]}}}]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := RunGRPCDSL(t, func() {
				item := dsl.Type("RecordItem", func() {
					dsl.Field(1, "ItemID", dsl.String)
				})
				collection := tc.collection(item)
				dsl.Service("Catalog", func() {
					dsl.Method("List", func() {
						dsl.Payload(func() { dsl.Field(1, "entries", collection) })
						dsl.GRPC(func() {
							if tc.example != nil {
								dsl.Message(func() { dsl.Example(tc.example) })
							}
						})
					})
				})
			})

			files := clientCLIFiles(CreateGRPCServices(root))
			require.Len(t, files, 2)
			builder := codegen.SectionsCode(t, files[1].Section("cli-build-payload"))
			require.Contains(t, builder, "\\\"item_id\\\"")
			if tc.want != "" {
				var example bytes.Buffer
				require.NoError(t, json.Indent(&example, []byte(tc.want), "   ", "   "))
				require.Contains(t, builder, strconv.Quote("'"+example.String()+"'"))
			}
		})
	}
}

// TestClientCLINonObjectPayloadWithMessageExample checks both supported example
// forms for an explicit gRPC Message around a non-object payload.
func TestClientCLINonObjectPayloadWithMessageExample(t *testing.T) {
	itemsExample := []dsl.Val{{"ItemID": "i-1"}}
	for _, tc := range []struct {
		name    string
		example any
	}{
		{name: "service value", example: itemsExample},
		{name: "wrapped message", example: dsl.Val{"field": itemsExample}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := RunGRPCDSL(t, func() {
				item := dsl.Type("RecordItem", func() {
					dsl.Field(1, "ItemID", dsl.String)
				})
				items := dsl.ArrayOf(item)
				dsl.Service("Catalog", func() {
					dsl.Method("Batch", func() {
						dsl.Payload(items)
						dsl.GRPC(func() {
							dsl.Message(func() {
								dsl.Field(1, "items", items)
								dsl.Example(tc.example)
							})
						})
					})
				})
			})

			files := clientCLIFiles(CreateGRPCServices(root))
			require.Len(t, files, 2)

			builderCode := codegen.SectionsCode(t, files[1].Section("cli-build-payload"))
			var example bytes.Buffer
			require.NoError(t, json.Indent(&example, []byte(`{"field":[{"item_id":"i-1"}]}`), "   ", "   "))
			require.Contains(t, builderCode, strconv.Quote("'"+example.String()+"'"))
		})
	}
}
