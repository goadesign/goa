// This file tests design-time validation of authored Example values across
// types, result types, errors, methods, HTTP bodies, and gRPC messages.
package expr_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	. "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

func TestExampleObjectKeyValidation(t *testing.T) {
	t.Run("valid examples", func(t *testing.T) {
		cases := []struct {
			name string
			dsl  func()
		}{
			{
				name: "partial object example omits required and optional fields",
				dsl: func() {
					Type("ListFilter", func() {
						Field(1, "TenantID", String)
						Field(2, "PageSize", Int32)
						Field(3, "Cursor", String)
						Required("TenantID", "PageSize")
						Example(Val{"TenantID": "org-1"})
					})
				},
			},
			{
				name: "extended base fields and nested collections and Any",
				dsl: func() {
					base := Type("BaseScope", func() {
						Attribute("TenantID", String)
					})
					item := Type("RecordItem", func() {
						Attribute("ItemID", String)
					})
					rt := ResultType("application/vnd.record", func() {
						Attributes(func() {
							Attribute("RecordID", String)
						})
					})
					Type("Envelope", func() {
						Extend(base)
						Attribute("Items", ArrayOf(item))
						Attribute("ByRegion", MapOf(String, item))
						Attribute("Results", CollectionOf(rt))
						Attribute("Context", Any)
						Attribute("Labels", MapOf(String, Any))
						Example(Val{
							"TenantID": "org-1",
							"Items":    []Val{{"ItemID": "i-1"}},
							"ByRegion": map[string]Val{"us-west": {"ItemID": "i-2"}},
							"Results":  []Val{{"RecordID": "a-1"}},
							"Context":  Val{"arbitrary_key": 123},
							"Labels":   Val{"env": Val{"nested_freeform": true}},
						})
					})
				},
			},
			{
				name: "tagged and flattened OneOf object branches",
				dsl: func() {
					Type("ChoiceHolder", func() {
						OneOf("Choice", func() {
							Attribute("ByID", func() {
								Attribute("RecordID", String)
							})
							Attribute("Raw", String)
						})
						OneOf("FlatChoice", func() {
							Meta("oneof:json:flatten")
							Attribute("ByOrg", func() {
								Attribute("TenantID", String)
							})
						})
						Example(Val{
							"Choice":     Val{"type": "ByID", "value": Val{"RecordID": "a-1"}},
							"FlatChoice": Val{"type": "ByOrg", "TenantID": "org-1"},
						})
					})
				},
			},
			{
				name: "HTTP mapped body uses design attribute names",
				dsl: func() {
					item := Type("BodyItem", func() {
						Attribute("ItemID", String)
					})
					Service("Catalog", func() {
						Method("Create", func() {
							Payload(func() {
								Attribute("TenantID", String)
								Attribute("Items", ArrayOf(item))
							})
							HTTP(func() {
								POST("/records")
								Body(func() {
									Attribute("TenantID:tenant_id")
									Attribute("Items:items")
									Example(Val{
										"TenantID": "org-1",
										"Items":    []Val{{"ItemID": "i-1"}},
									})
								})
							})
						})
					})
				},
			},
			{
				name: "gRPC Message example without repeating fields",
				dsl: func() {
					payload := Type("ListCatalogPayload", func() {
						Field(1, "TenantID", String)
						Field(2, "PageSize", Int32)
					})
					result := Type("ListCatalogResult", func() {
						Field(1, "NextToken", String)
					})
					Service("Catalog", func() {
						Method("List", func() {
							Payload(payload)
							Result(result)
							GRPC(func() {
								Message(func() {
									Example(Val{"TenantID": "org-1", "PageSize": 50})
								})
								Response(CodeOK, func() {
									Message(func() {
										Example(Val{"NextToken": "tok-2"})
									})
								})
							})
						})
					})
				},
			},
			{
				name: "gRPC Message example with explicit security field alongside inherited payload fields",
				dsl: func() {
					jwt := JWTSecurity("jwt")
					Service("Catalog", func() {
						Security(jwt)
						Method("List", func() {
							Payload(func() {
								TokenField(1, "Token", String)
								Field(2, "TenantID", String)
								Field(3, "PageSize", Int32)
							})
							GRPC(func() {
								Message(func() {
									Attribute("Token")
									Example(Val{"Token": "eyJ...", "TenantID": "org-1", "PageSize": 25})
								})
							})
						})
					})
				},
			},
			{
				name: "gRPC non-object Payload with single-field Message accepts direct or field-wrapped example",
				dsl: func() {
					item := Type("RecordItem", func() {
						Field(1, "ItemID", String)
					})
					items := ArrayOf(item)
					Service("Catalog", func() {
						Method("BatchDirect", func() {
							Payload(items)
							GRPC(func() {
								Message(func() {
									Field(1, "items", items)
									Example([]Val{{"ItemID": "i-1"}})
								})
							})
						})
						Method("BatchWrapped", func() {
							Payload(items)
							GRPC(func() {
								Message(func() {
									Field(1, "items", items)
									Example(Val{"field": []Val{{"ItemID": "i-1"}}})
								})
							})
						})
					})
				},
			},
			{
				name: "cyclic Reference declarations with mapped Body do not recurse infinitely",
				dsl: func() {
					var a, b expr.UserType
					a = Type("RefA", func() {
						Attribute("TenantID", String)
					})
					b = Type("RefB", func() {
						Reference(a)
						Attribute("TenantID")
					})
					a.Attribute().References = append(a.Attribute().References, b)
					Service("Catalog", func() {
						Method("Check", func() {
							Payload(b)
							HTTP(func() {
								POST("/check")
								Body(func() {
									Attribute("TenantID:tenant_id")
									Example(Val{"TenantID": "org-1"})
								})
							})
						})
					})
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				expr.RunDSL(t, tc.dsl)
			})
		}
	})

	t.Run("invalid examples", func(t *testing.T) {
		cases := []struct {
			name   string
			dsl    func()
			errors []string
		}{
			{
				name: "gRPC request Message example with protobuf snake_case keys and no explicit fields",
				dsl: func() {
					payload := Type("ListCatalogPayload", func() {
						Field(1, "TenantID", String)
						Field(2, "PageSize", Int32)
					})
					Service("Catalog", func() {
						Method("List", func() {
							Payload(payload)
							GRPC(func() {
								Message(func() {
									Example(Val{"tenant_id": "org-1", "page_size": 50})
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" gRPC endpoint "List": gRPC request message - example value contains unknown field "page_size"`,
					`service "Catalog" gRPC endpoint "List": gRPC request message - example value contains unknown field "tenant_id"`,
				},
			},
			{
				name: "gRPC request Message example with explicit fields and unknown key",
				dsl: func() {
					Service("Catalog", func() {
						Method("List", func() {
							Payload(func() {
								Field(1, "TenantID", String)
								Field(2, "PageSize", Int32)
							})
							GRPC(func() {
								Message(func() {
									Attribute("TenantID")
									Example(Val{"TenantID": "org-1", "page_size": 50})
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" gRPC endpoint "List": gRPC request message - example value contains unknown field "page_size"`,
				},
			},
			{
				name: "gRPC request Message example includes metadata or implicit security field",
				dsl: func() {
					jwt := JWTSecurity("jwt")
					Service("Catalog", func() {
						Security(jwt)
						Method("List", func() {
							Payload(func() {
								TokenField(1, "Token", String)
								Field(2, "TraceID", String)
								Field(3, "TenantID", String)
							})
							GRPC(func() {
								Metadata(func() {
									Attribute("TraceID")
								})
								Message(func() {
									Example(Val{"TenantID": "org-1", "Token": "jwt", "TraceID": "tr-1"})
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" gRPC endpoint "List": gRPC request message - example value contains unknown field "Token"`,
					`service "Catalog" gRPC endpoint "List": gRPC request message - example value contains unknown field "TraceID"`,
				},
			},
			{
				name: "gRPC request Message example without method Payload",
				dsl: func() {
					Service("Catalog", func() {
						Method("Ping", func() {
							GRPC(func() {
								Message(func() {
									Example(Val{"TenantID": "org-1"})
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" gRPC endpoint "Ping": Request message is defined but Payload is not defined in method`,
				},
			},
			{
				name: "gRPC response and error Message examples with unknown keys",
				dsl: func() {
					errType := Type("BadRequestError", func() {
						Field(1, "MessageText", String)
					})
					Service("Catalog", func() {
						Error("bad_request", errType)
						Method("List", func() {
							Result(func() {
								Field(1, "HeaderVal", String)
								Field(2, "NextToken", String)
							})
							GRPC(func() {
								Response(CodeOK, func() {
									Headers(func() {
										Attribute("HeaderVal")
									})
									Message(func() {
										Example(Val{"HeaderVal": "h", "next_token": "t"})
									})
								})
								Response("bad_request", CodeInvalidArgument, func() {
									Message(func() {
										Example(Val{"message_text": "bad"})
									})
								})
							})
						})
					})
				},
				errors: []string{
					`gRPC response of service "Catalog" gRPC endpoint "List": gRPC response message - example value contains unknown field "HeaderVal"`,
					`gRPC response of service "Catalog" gRPC endpoint "List": gRPC response message - example value contains unknown field "next_token"`,
					`gRPC response of service "Catalog" gRPC endpoint "List": gRPC response message - example value contains unknown field "message_text"`,
				},
			},
			{
				name: "shared Type and ResultType and Error report unknown field once",
				dsl: func() {
					shared := Type("SharedPayload", func() {
						Attribute("TenantID", String)
						Example(Val{"tenant_id": "bad"})
					})
					res := ResultType("application/vnd.shared", func() {
						Attributes(func() {
							Attribute("RecordID", String)
							Example(Val{"record_id": "bad"})
						})
					})
					API("Catalog", func() {
						Error("api_err", func() {
							Attribute("Detail", String)
							Example(Val{"detail": "bad"})
						})
					})
					Service("Catalog", func() {
						Error("api_err")
						Method("One", func() {
							Payload(shared)
							Result(res)
						})
						Method("Two", func() {
							Payload(shared)
							Result(res)
						})
					})
				},
				errors: []string{
					`type "SharedPayload": type "SharedPayload" - example value contains unknown field "tenant_id"`,
					`type "Shared": result type "Shared" - example value contains unknown field "record_id"`,
					`attribute: error "api_err" - example value contains unknown field "detail"`,
				},
			},
			{
				name: "Reference does not admit unreferenced fields into example",
				dsl: func() {
					full := Type("FullRecord", func() {
						Attribute("ID", String)
						Attribute("Secret", String)
					})
					Type("PublicRecord", func() {
						Reference(full)
						Attribute("ID")
						Example(Val{"ID": "1", "Secret": "nope"})
					})
				},
				errors: []string{
					`type "PublicRecord": type "PublicRecord" - example value contains unknown field "Secret"`,
				},
			},
			{
				name: "nested array map and OneOf unknown object fields",
				dsl: func() {
					item := Type("NestedItem", func() {
						Attribute("ItemID", String)
					})
					Service("Catalog", func() {
						Method("Save", func() {
							Payload(func() {
								Attribute("Items", ArrayOf(item))
								Attribute("Lookup", MapOf(String, item))
								OneOf("Target", func() {
									Attribute("Scoped", func() {
										Attribute("TenantID", String)
									})
								})
								OneOf("FlatTarget", func() {
									Meta("oneof:json:flatten")
									Attribute("Scoped", func() {
										Attribute("TenantID", String)
									})
								})
								Example(Val{
									"Items":      []Val{{"item_id": "1"}},
									"Lookup":     map[string]Val{"k": {"item_id": "2"}},
									"Target":     Val{"type": "Scoped", "value": Val{"tenant_id": "3"}, "extra": true},
									"FlatTarget": Val{"type": "Scoped", "tenant_id": "4"},
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" method "Save": payload - example value field "FlatTarget" OneOf branch "Scoped" contains unknown field "tenant_id"`,
					`service "Catalog" method "Save": payload - example value field "Items" element 0 contains unknown field "item_id"`,
					`service "Catalog" method "Save": payload - example value field "Lookup" map value for "k" contains unknown field "item_id"`,
					`service "Catalog" method "Save": payload - example value field "Target" contains unknown field "extra"`,
					`service "Catalog" method "Save": payload - example value field "Target" OneOf branch "Scoped" contains unknown field "tenant_id"`,
				},
			},
			{
				name: "HTTP mapped Body rejects wire name in Example",
				dsl: func() {
					item := Type("BodyItem", func() {
						Attribute("ItemID", String)
					})
					Service("Catalog", func() {
						Method("Create", func() {
							Payload(func() {
								Attribute("TenantID", String)
								Attribute("Items", ArrayOf(item))
							})
							HTTP(func() {
								POST("/records")
								Body(func() {
									Attribute("TenantID:tenant_id")
									Attribute("Items:items")
									Example(Val{
										"tenant_id": "org-1",
										"Items":     []Val{{"item_id": "i-1"}},
									})
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" HTTP endpoint "Create": HTTP body - example value field "Items" element 0 contains unknown field "item_id"`,
					`service "Catalog" HTTP endpoint "Create": HTTP body - example value contains unknown field "tenant_id"`,
				},
			},
			{
				name: "API and service and endpoint transport error examples reject unknown keys once",
				dsl: func() {
					errType := Type("TransportProblem", func() {
						Field(1, "Detail", String)
						ErrorName("Name", String)
						Field(2, "Name", String)
						Required("Name")
					})
					API("Catalog", func() {
						Error("api_problem", errType)
						HTTP(func() {
							Response("api_problem", StatusBadRequest, func() {
								Body(func() {
									Attribute("Detail:detail")
									Example(Val{"detail": "wrong"})
								})
							})
						})
						GRPC(func() {
							Response("api_problem", CodeInvalidArgument, func() {
								Message(func() {
									Example(Val{"detail": "wrong"})
								})
							})
						})
					})
					Service("Catalog", func() {
						Error("api_problem")
						Error("svc_problem", errType)
						Error("ep_problem", errType)
						HTTP(func() {
							Response("svc_problem", StatusConflict, func() {
								Body(func() {
									Attribute("Detail:detail")
									Example(Val{"detail": "wrong"})
								})
							})
						})
						GRPC(func() {
							Response("svc_problem", CodeAlreadyExists, func() {
								Message(func() {
									Example(Val{"detail": "wrong"})
								})
							})
						})
						Method("List", func() {
							HTTP(func() {
								GET("/records")
								Response("ep_problem", StatusUnprocessableEntity, func() {
									Body(func() {
										Attribute("Detail:detail")
										Example(Val{"detail": "wrong"})
									})
								})
							})
							GRPC(func() {
								Response("ep_problem", CodeFailedPrecondition, func() {
									Message(func() {
										Example(Val{"detail": "wrong"})
									})
								})
							})
						})
					})
				},
				errors: []string{
					`HTTP response of design: HTTP error response body - example value contains unknown field "detail"`,
					`gRPC response of API GRPC: gRPC response message - example value contains unknown field "detail"`,
					`HTTP response of service "Catalog": HTTP error response body - example value contains unknown field "detail"`,
					`HTTP response of service "Catalog" HTTP endpoint "List": HTTP error response body - example value contains unknown field "detail"`,
					`gRPC response of service "Catalog": gRPC response message - example value contains unknown field "detail"`,
					`gRPC response of service "Catalog" gRPC endpoint "List": gRPC response message - example value contains unknown field "detail"`,
				},
			},
			{
				name: "struct example descends into nested map fields",
				dsl: func() {
					type nestedStructExample struct {
						TenantID string
						Child    Val
					}
					Type("StructExampleHolder", func() {
						Attribute("tenant_id", String)
						Attribute("child", func() {
							Attribute("ItemID", String)
						})
						Example(nestedStructExample{
							TenantID: "org-1",
							Child:    Val{"item_id": "bad"},
						})
					})
				},
				errors: []string{
					`type "StructExampleHolder": type "StructExampleHolder" - example value field "child" contains unknown field "item_id"`,
				},
			},
			{
				name: "shared Type nested OneOf and CollectionOf and RemoveMeta report invalid examples once",
				dsl: func() {
					shared := Type("SharedNested", func() {
						OneOf("Target", func() {
							Attribute("Scoped", func() {
								Meta("openapi:typename", "ScopedBranch")
								Attribute("Child", func() {
									Attribute("TenantID", String)
									Example(Val{"tenant_id": "bad"})
								})
							})
						})
					})
					stripped := Type("StrippedMeta", func() {
						RemoveMeta("openapi:typename")
						Attribute("TenantID", String)
						Example(Val{"tenant_id": "bad"})
					})
					record := ResultType("application/vnd.record", func() {
						Attributes(func() {
							Attribute("RecordID", String)
						})
					})
					records := CollectionOf(record, func() {
						Attributes(func() {
							Example([]Val{{"record_id": "bad"}})
						})
					})
					Service("Catalog", func() {
						Method("One", func() {
							Payload(shared)
							Result(records, func() {
								View("default")
							})
						})
						Method("Two", func() {
							Payload(shared)
							StreamingPayload(stripped)
						})
						Method("Three", func() {
							Payload(stripped)
						})
					})
				},
				errors: []string{
					`type "SharedNested": type "SharedNested" field "Target" OneOf branch "Scoped" field "Child" - example value contains unknown field "tenant_id"`,
					`attribute: type "StrippedMeta" - example value contains unknown field "tenant_id"`,
					`attribute: result type "RecordCollection" - example value element 0 contains unknown field "record_id"`,
				},
			},
			{
				name: "nested OneOf malformed discriminators and unknown branches fail validation",
				dsl: func() {
					Service("Catalog", func() {
						Method("Notify", func() {
							Payload(func() {
								Field(1, "TenantID", String)
								OneOf("ProtoStyle", func() {
									Field(2, "ByRecord", func() {
										Field(1, "RecordID", String)
									})
								})
								OneOf("UnknownBranch", func() {
									Field(3, "ByRecord", func() {
										Field(1, "RecordID", String)
									})
								})
								OneOf("MissingVal", func() {
									Field(4, "ByRecord", String)
								})
								OneOf("UntaggedChoice", func() {
									Meta("oneof:json:untagged")
									Field(5, "Text", String)
								})
								Example(Val{
									"TenantID":       "org-1",
									"ProtoStyle":     Val{"by_record": Val{"record_id": "a-1"}},
									"UnknownBranch":  Val{"type": "by_record", "value": Val{"RecordID": "a-1"}},
									"MissingVal":     Val{"type": "ByRecord"},
									"UntaggedChoice": 42,
								})
							})
							GRPC(func() {})
						})
					})
				},
				errors: []string{
					`service "Catalog" method "Notify": payload - example value field "MissingVal" is missing the value for OneOf branch "ByRecord"`,
					`service "Catalog" method "Notify": payload - example value field "ProtoStyle" is missing OneOf discriminator "type"`,
					`service "Catalog" method "Notify": payload - example value field "UnknownBranch" selects unknown OneOf branch "by_record"`,
					`service "Catalog" method "Notify": payload - example value field "UntaggedChoice" does not identify exactly one untagged OneOf branch`,
				},
			},
			{
				name: "gRPC Message example rejects implicit security field inherited through Extend",
				dsl: func() {
					jwt := JWTSecurity("jwt")
					authBase := Type("AuthBase", func() {
						TokenField(1, "Token", String)
					})
					listPayload := Type("ListPayload", func() {
						Extend(authBase)
						Field(2, "TenantID", String)
					})
					Service("Catalog", func() {
						Security(jwt)
						Method("List", func() {
							Payload(listPayload)
							GRPC(func() {
								Message(func() {
									Example(Val{"TenantID": "org-1", "Token": "jwt"})
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" gRPC endpoint "List": gRPC request message - example value contains unknown field "Token"`,
				},
			},
			{
				name: "gRPC non-object Payload with single-field Message rejects non-field wrapper key",
				dsl: func() {
					item := Type("RecordItem", func() {
						Field(1, "ItemID", String)
					})
					items := ArrayOf(item)
					Service("Catalog", func() {
						Method("Batch", func() {
							Payload(items)
							GRPC(func() {
								Message(func() {
									Field(1, "items", items)
									Example(Val{"items": []Val{{"ItemID": "i-1"}}})
								})
							})
						})
					})
				},
				errors: []string{
					`service "Catalog" gRPC endpoint "Batch": gRPC request message - example value contains unknown field "items"`,
				},
			},
			{
				name: "gRPC error Response Message child field examples and HTTP Empty error Body examples reject unknown keys",
				dsl: func() {
					metaType := Type("ProblemMeta", func() {
						Field(1, "TenantID", String)
					})
					errType := Type("ProblemError", func() {
						Field(1, "Meta", metaType)
					})
					Service("Catalog", func() {
						Error("bad_request", errType)
						Method("List", func() {
							HTTP(func() {
								GET("/records")
								Response("bad_request", StatusBadRequest, func() {
									Body(Empty, func() {
										Example(Val{"detail": "wrong"})
									})
								})
							})
							GRPC(func() {
								Response("bad_request", CodeInvalidArgument, func() {
									Message(func() {
										Attribute("Meta", func() {
											Example(Val{"tenant_id": "wrong"})
										})
									})
								})
							})
						})
					})
				},
				errors: []string{
					`HTTP response of service "Catalog" HTTP endpoint "List": HTTP error response body - example value contains unknown field "detail"`,
					`gRPC response of service "Catalog" gRPC endpoint "List": gRPC response message - field "Meta" - example value contains unknown field "tenant_id"`,
				},
			},
			{
				name: "ResultType View and explicit View selection reject omitted or unknown fields without duplicating Attributes examples",
				dsl: func() {
					metaType := Type("ViewMeta", func() {
						Attribute("TenantID", String)
					})
					record := ResultType("application/vnd.record", func() {
						Attributes(func() {
							Field(1, "RecordID", String)
							Field(2, "Secret", String)
							Field(3, "Meta", metaType, func() {
								Example(Val{"tenant_id": "bad-once"})
							})
							OneOf("Choice", func() {
								Field(4, "ByID", func() {
									Field(1, "ItemID", String)
								})
							})
						})
						View("tiny", func() {
							Attribute("RecordID")
							Attribute("Meta")
							Attribute("Choice")
							Example(Val{
								"record_id": "rec-1",
								"Secret":    "excluded",
								"Choice":    Val{"by_id": Val{"item_id": "i-1"}},
							})
						})
					})
					records := CollectionOf(record)
					Service("Catalog", func() {
						Method("Show", func() {
							Result(record, func() {
								View("tiny")
								Example(Val{"RecordID": "rec-1", "Secret": "excluded"})
							})
						})
						Method("List", func() {
							Result(records, func() {
								View("tiny")
								Example([]Val{{"RecordID": "rec-1", "Secret": "excluded"}})
							})
						})
					})
				},
				errors: []string{
					`type "Record": result type "Record" field "Meta" - example value contains unknown field "tenant_id"`,
					`view "tiny" of type "Record": result type "Record" view "tiny" - example value field "Choice" is missing OneOf discriminator "type"`,
					`view "tiny" of type "Record": result type "Record" view "tiny" - example value contains unknown field "Secret"`,
					`view "tiny" of type "Record": result type "Record" view "tiny" - example value contains unknown field "record_id"`,
					`service "Catalog" method "Show": result - example value contains unknown field "Secret"`,
					`service "Catalog" method "List": result - example value element 0 contains unknown field "Secret"`,
				},
			},
			{
				name: "Error and alias Type referencing shared Type and renamed CollectionOf and shared ArrayOf in gRPC Message report once",
				dsl: func() {
					problemMeta := Type("ProblemMeta", func() {
						Field(1, "TenantID", String)
					})
					problemErr := Type("ProblemError", func() {
						Field(1, "Meta", problemMeta, func() {
							Example(Val{"tenant_id": "bad"})
						})
					})
					_ = Type("AliasProblem", problemErr)
					record := ResultType("application/vnd.record", func() {
						Attributes(func() {
							Attribute("RecordID", String)
						})
					})
					records := CollectionOf(record, func() {
						TypeName("RecordList")
						Attributes(func() {
							Example([]Val{{"record_id": "bad"}})
						})
					})
					item := Type("RecordItem", func() {
						Field(1, "ItemID", String)
					})
					items := ArrayOf(item, func() {
						Example(Val{"item_id": "bad"})
					})
					Service("Catalog", func() {
						Error("bad_request", problemErr)
						Method("One", func() {
							Payload(items)
							Result(records, func() {
								View("default")
							})
							GRPC(func() {
								Message(func() {
									Field(1, "items", items)
								})
							})
						})
						Method("Two", func() {
							Payload(Int)
							GRPC(func() {
								Message(func() {
									Example(Val{"field": nil})
								})
							})
						})
					})
				},
				errors: []string{
					`type "ProblemError": type "ProblemError" field "Meta" - example value contains unknown field "tenant_id"`,
					`attribute: result type "RecordList" - example value element 0 contains unknown field "record_id"`,
					`attribute: payload -  - example value contains unknown field "item_id"`,
					`service "Catalog" gRPC endpoint "Two": gRPC request message - example value field "field" must not be nil`,
				},
			},
			{
				name: "non-string map key on object example",
				dsl: func() {
					Type("BadKeyObject", func() {
						Attribute("TenantID", String)
						Example(map[int]string{1: "org-1"})
					})
				},
				errors: []string{
					`type "BadKeyObject": type "BadKeyObject" - example value object key has type int, expected string`,
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := expr.RunInvalidDSL(t, tc.dsl)
				require.Error(t, err)
				got := collectValidationErrorLines(err)
				assert.Equal(t, tc.errors, got)
			})
		}
	})
}

func collectValidationErrorLines(err error) []string {
	var merr eval.MultiError
	var lines []string
	if errors.As(err, &merr) {
		for _, item := range merr {
			for line := range strings.SplitSeq(stripValidationLocations(item.GoError.Error()), "\n") {
				if line != "" {
					lines = append(lines, line)
				}
			}
		}
		return lines
	}
	for line := range strings.SplitSeq(stripValidationLocations(err.Error()), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
