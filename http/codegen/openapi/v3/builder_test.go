// This file verifies OpenAPI v3 operation construction, body schemas, and
// examples produced from evaluated HTTP endpoint designs.
package openapiv3

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/require"
	"goa.design/goa/v3/codegen"
	dsl "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/http/codegen/openapi"
	"goa.design/goa/v3/http/codegen/openapi/v3/testdata/dsls"
	"gopkg.in/yaml.v3"
)

func TestBuildInfo(t *testing.T) {
	const (
		title        = "test title"
		description  = "test description"
		terms        = "test terms of service"
		version      = "test version"
		contactName  = "test contact name"
		contactEmail = "test contact email"
		contactURL   = "test contact URL"
		licenseName  = "test license name"
		licenseURL   = "test license URL"
	)
	cases := []struct {
		Name           string
		Title          string
		Description    string
		TermsOfService string
		Version        string
		ContactName    string
		ContactEmail   string
		ContactURL     string
		LicenseName    string
		LicenseURL     string
	}{{
		Name:           "simple",
		Title:          title,
		Description:    description,
		TermsOfService: terms,
		Version:        version,
		ContactName:    contactName,
		ContactEmail:   contactEmail,
		ContactURL:     contactURL,
		LicenseName:    licenseName,
		LicenseURL:     licenseURL,
	}, {
		Name:  "empty version",
		Title: title,
	}, {
		Name:    "empty title",
		Version: version,
	}}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			api := &expr.APIExpr{
				Name:           c.Name,
				Title:          c.Title,
				Description:    c.Description,
				TermsOfService: c.TermsOfService,
				Version:        c.Version,
				Contact:        &expr.ContactExpr{Name: contactName, Email: contactEmail, URL: contactURL},
				License:        &expr.LicenseExpr{Name: licenseName, URL: licenseURL},
			}

			info := buildInfo(api, openapi.Version30, openapi.Values{})

			expected := c.Title
			if api.Title == "" {
				expected = "Goa API"
			}
			if info.Title != expected {
				t.Errorf("got API title %q, expected %q", info.Title, expected)
			}

			if info.Description != c.Description {
				t.Errorf("got API description %q, expected %q", info.Description, c.Description)
			}

			if info.TermsOfService != c.TermsOfService {
				t.Errorf("got API terms of service %q, expected %q", info.TermsOfService, c.TermsOfService)
			}

			if info.Version != c.Version {
				t.Errorf("got API version %q, expected %q", info.Version, c.Version)
			}
		})
	}
}

func TestNewWithValues(t *testing.T) {
	root := codegen.RunDSL(t, localizedValuesDSL)
	service := root.Service("messages")
	method := service.Method("show")
	values := (openapi.Values{}).
		WithTitle(root.API, "Localized API").
		WithDescription(root.API, "Localized API description").
		WithDescription(service, "Localized service description").
		WithDescription(method, "Localized method description")

	spec := NewWithValues(
		root,
		openapi.Version30,
		expr.NewExampleGenerator(root.API.RandomizerFactory),
		values,
	)
	require.Equal(t, "Localized API", spec.Info.Title)
	require.Equal(t, "Localized API description", spec.Info.Description)
	require.Equal(t, "Localized method description", spec.Paths["/messages"].Get.Description)
	require.Contains(t, spec.Paths["/messages"].Get.Tags, "messages")
	require.Equal(t, "Original API", root.API.Title)
	require.Equal(t, "Original method description", method.Description)
}

var localizedValuesDSL = func() {
	dsl.API("messages", func() {
		dsl.Title("Original API")
		dsl.Description("Original API description")
	})
	dsl.Service("messages", func() {
		dsl.Description("Original service description")
		dsl.Method("show", func() {
			dsl.Description("Original method description")
			dsl.HTTP(func() {
				dsl.GET("/messages")
			})
		})
	})
}

func TestNoSecurityOverridesAPISecurity(t *testing.T) {
	root := codegen.RunDSL(t, noSecurityOverridesAPISecurityDSL)
	spec := New(root, openapi.Version30)

	cases := map[string]struct {
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		"json": {
			marshal:   json.Marshal,
			unmarshal: json.Unmarshal,
		},
		"yaml": {
			marshal:   yaml.Marshal,
			unmarshal: yaml.Unmarshal,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			data, err := tc.marshal(spec)
			require.NoError(t, err)

			var actual struct {
				Paths map[string]map[string]struct {
					Security []map[string][]string `json:"security" yaml:"security"`
				} `json:"paths" yaml:"paths"`
			}
			require.NoError(t, tc.unmarshal(data, &actual))

			require.NotEmpty(t, actual.Paths["/secure"]["get"].Security, "secure operation has no security requirements")
			security := actual.Paths["/public"]["get"].Security
			require.NotNil(t, security, "NoSecurity operation omitted the operation security override")
			require.Empty(t, security, "NoSecurity operation security expected empty override")
		})
	}
}

func TestNoSecurityOverridesServiceSecurity(t *testing.T) {
	root := codegen.RunDSL(t, noSecurityOverridesServiceSecurityDSL)
	spec := New(root, openapi.Version30)

	cases := map[string]struct {
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		"json": {
			marshal:   json.Marshal,
			unmarshal: json.Unmarshal,
		},
		"yaml": {
			marshal:   yaml.Marshal,
			unmarshal: yaml.Unmarshal,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			data, err := tc.marshal(spec)
			require.NoError(t, err)

			var actual struct {
				Paths map[string]map[string]struct {
					Security []map[string][]string `json:"security" yaml:"security"`
				} `json:"paths" yaml:"paths"`
			}
			require.NoError(t, tc.unmarshal(data, &actual))

			require.NotEmpty(t, actual.Paths["/service-secure"]["get"].Security, "secure operation has no security requirements")
			security := actual.Paths["/service-public"]["get"].Security
			require.NotNil(t, security, "NoSecurity operation omitted the operation security override")
			require.Empty(t, security, "NoSecurity operation security expected empty override")
		})
	}
}

// TestBearerTokenLocation checks that the document tells clients to send a
// bearer token where the server reads it.
func TestBearerTokenLocation(t *testing.T) {
	bearer := SecurityScheme{Type: "http", Scheme: "bearer"}
	jwt := SecurityScheme{Type: "http", Scheme: "bearer", BearerFormat: "JWT"}
	cases := map[string]struct {
		mapping func()
		bearer  SecurityScheme
		jwt     SecurityScheme
	}{
		"default":                  {func() {}, bearer, jwt},
		"authorization header":     {func() { dsl.Header("token:authorization") }, bearer, jwt},
		"other header":             {func() { dsl.Header("token:X-Token") }, apiKeyIn("header", "X-Token"), apiKeyIn("header", "X-Token")},
		"query":                    {func() { dsl.Param("token:access") }, apiKeyIn("query", "access"), apiKeyIn("query", "access")},
		"cookie":                   {func() { dsl.Cookie("token:session") }, apiKeyIn("cookie", "session"), apiKeyIn("cookie", "session")},
		"cookie not authorization": {func() { dsl.Cookie("token:Authorization") }, apiKeyIn("cookie", "Authorization"), apiKeyIn("cookie", "Authorization")},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := codegen.RunDSL(t, bearerTokenLocationDSL(tc.mapping))
			spec := New(root, openapi.Version30)
			for path, expected := range map[string]SecurityScheme{"/bearer": tc.bearer, "/jwt": tc.jwt} {
				operation := spec.Paths[path].Get
				require.Empty(t, operation.Parameters, "%s repeats the token as a parameter", path)
				require.Len(t, operation.Security, 1)
				require.Len(t, operation.Security[0], 1)
				for scheme, scopes := range operation.Security[0] {
					require.Empty(t, scopes)
					require.Equal(t, expected, *spec.Components.SecuritySchemes[scheme].Value, path)
				}
			}
		})
	}
}

// TestBearerTokenInPathAndQuery checks that a token in the URL path is not
// described as a query parameter, even when another endpoint reads the same
// scheme and name from the query string.
func TestBearerTokenInPathAndQuery(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		jwt := dsl.JWTSecurity("jwt")
		dsl.Service("tokens", func() {
			for _, route := range []string{"/path/{token}", "/query"} {
				dsl.Method(route, func() {
					dsl.Security(jwt)
					dsl.Payload(func() {
						dsl.Token("token", dsl.String)
						dsl.Required("token")
					})
					dsl.HTTP(func() {
						dsl.GET(route)
						dsl.Param("token")
					})
				})
			}
		})
	})
	spec := New(root, openapi.Version30)

	path := spec.Paths["/path/{token}"].Get
	require.Len(t, path.Parameters, 1)
	require.Equal(t, "path", path.Parameters[0].Value.In)
	require.Equal(t, SecurityRequirements{{"jwt_path_token": {}}}, path.Security)
	query := spec.Paths["/query"].Get
	require.Empty(t, query.Parameters)
	require.Equal(t, SecurityRequirements{{"jwt_query_token": {}}}, query.Security)

	require.Len(t, spec.Components.SecuritySchemes, 2)
	require.Equal(t, SecurityScheme{Type: "http", Scheme: "bearer", BearerFormat: "JWT"}, *spec.Components.SecuritySchemes["jwt_path_token"].Value)
	require.Equal(t, apiKeyIn("query", "token"), *spec.Components.SecuritySchemes["jwt_query_token"].Value)
}

// apiKeyIn returns the scheme that names the header, query parameter or cookie
// carrying a credential.
func apiKeyIn(in, name string) SecurityScheme {
	return SecurityScheme{Type: "apiKey", In: in, Name: name}
}

// bearerTokenLocationDSL returns a design with a bearer method and a JWT method
// that both read their token as mapping says.
func bearerTokenLocationDSL(mapping func()) func() {
	return func() {
		bearer := dsl.BearerSecurity("bearer")
		jwt := dsl.JWTSecurity("jwt", func() {
			dsl.Scope("read")
		})
		dsl.Service("tokens", func() {
			dsl.Method("bearer", func() {
				dsl.Security(bearer)
				dsl.Payload(func() {
					dsl.BearerToken("token", dsl.String)
					dsl.Required("token")
				})
				dsl.HTTP(func() {
					dsl.GET("/bearer")
					mapping()
				})
			})
			dsl.Method("jwt", func() {
				dsl.Security(jwt, func() {
					dsl.Scope("read")
				})
				dsl.Payload(func() {
					dsl.Token("token", dsl.String)
					dsl.Required("token")
				})
				dsl.HTTP(func() {
					dsl.GET("/jwt")
					mapping()
				})
			})
		})
	}
}

func TestStreamingResponseStatusCodes(t *testing.T) {
	root := codegen.RunDSL(t, streamingResponseStatusDSL)
	spec := New(root, openapi.Version30)

	sseResponses := spec.Paths["/sse"].Get.Responses
	require.Contains(t, sseResponses, "200")
	require.NotContains(t, sseResponses, "101")
	require.Contains(t, sseResponses["200"].Value.Content, "text/event-stream")
	require.NotContains(t, sseResponses["200"].Value.Content, "application/json")

	websocketResponses := spec.Paths["/websocket"].Get.Responses
	require.Contains(t, websocketResponses, "101")
	require.NotContains(t, websocketResponses, "200")
	require.Nil(t, spec.Paths["/websocket"].Get.RequestBody)
}

// TestWebSocketStreamingPayload checks the schemas of the frames sent in each
// direction, and that every route of a method documents the same responses.
func TestWebSocketStreamingPayload(t *testing.T) {
	cases := []struct {
		name    string
		version openapi.Version
	}{
		{name: "openapi_3.0", version: openapi.Version30},
		{name: "openapi_3.2", version: openapi.Version32},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := codegen.RunDSL(t, func() {
				clientFrame := dsl.Type("ClientFrame", func() {
					dsl.Description("Client-to-server WebSocket frame.")
					dsl.Attribute("input", dsl.Bytes, "Raw terminal input bytes.")
					dsl.Required("input")
				})
				serverFrame := dsl.Type("ServerFrame", func() {
					dsl.Description("Server-to-client WebSocket frame.")
					dsl.Attribute("output", dsl.Bytes, "Raw terminal output bytes.")
					dsl.Required("output")
				})
				dsl.Service("terminal", func() {
					dsl.Method("attach", func() {
						dsl.Payload(func() {
							dsl.Attribute("role", dsl.String)
							dsl.Required("role")
						})
						dsl.StreamingPayload(clientFrame)
						dsl.StreamingResult(serverFrame)
						dsl.HTTP(func() {
							dsl.GET("/roles/{role}/terminal")
							dsl.GET("/terminals/{role}")
							dsl.Response(dsl.StatusOK)
						})
					})
				})
			})
			spec := New(root, tc.version)
			op := spec.Paths["/roles/{role}/terminal"].Get
			require.NotNil(t, op)
			require.Nil(t, op.RequestBody)
			ext, ok := op.Extensions["x-goa-streaming-payload"].(*openapi.Schema)
			require.True(t, ok)
			require.Equal(t, "#/components/schemas/AttachStreamingBody", ext.Ref)
			require.Empty(t, ext.Description)
			require.Contains(t, spec.Components.Schemas, "AttachStreamingBody")
			require.Equal(t, "#/components/schemas/ClientFrame", spec.Components.Schemas["AttachStreamingBody"].Ref)
			require.Contains(t, spec.Components.Schemas, "ClientFrame")
			require.Equal(t, "string", string(spec.Components.Schemas["ClientFrame"].Properties["input"].Type))
			require.Equal(t, "binary", spec.Components.Schemas["ClientFrame"].Properties["input"].Format)

			resp101 := op.Responses["101"]
			require.NotNil(t, resp101)
			respMedia := resp101.Value.Content["application/json"]
			require.NotNil(t, respMedia)
			require.Equal(t, "#/components/schemas/ServerFrame", respMedia.Schema.Ref)
			require.Contains(t, spec.Components.Schemas, "ServerFrame")
			require.Equal(t, op.Responses, spec.Paths["/terminals/{role}"].Get.Responses)

			raw, err := json.Marshal(spec)
			require.NoError(t, err)
			var docMap map[string]any
			require.NoError(t, json.Unmarshal(raw, &docMap))
			getOp := docMap["paths"].(map[string]any)["/roles/{role}/terminal"].(map[string]any)["get"].(map[string]any)
			require.NotContains(t, getOp, "requestBody")
			require.Equal(t, map[string]any{"$ref": "#/components/schemas/AttachStreamingBody"}, getOp["x-goa-streaming-payload"])
			if tc.version == openapi.Version30 {
				doc, err := openapi3.NewLoader().LoadFromData(raw)
				require.NoError(t, err)
				require.NoError(t, doc.Validate(context.Background()))
			}
		})
	}
}

// TestSSEItemSchemaMatchesDataContract verifies OpenAPI describes the same
// presence and encoding used by generated SSE clients and servers.
func TestSSEItemSchemaMatchesDataContract(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		count := dsl.Type("EventCount", dsl.Int)
		dsl.Service("Events", func() {
			dsl.Method("Optional", func() {
				dsl.StreamingResult(func() {
					dsl.Attribute("value", dsl.String)
				})
				dsl.HTTP(func() {
					dsl.GET("/optional")
					dsl.ServerSentEvents("value")
				})
			})
			dsl.Method("RequiredAlias", func() {
				dsl.StreamingResult(func() {
					dsl.Attribute("value", count)
					dsl.Required("value")
				})
				dsl.HTTP(func() {
					dsl.GET("/required-alias")
					dsl.ServerSentEvents("value")
				})
			})
			dsl.Method("Structured", func() {
				dsl.StreamingResult(func() {
					dsl.Attribute("value", func() {
						dsl.Attribute("message", dsl.String)
					})
					dsl.Required("value")
				})
				dsl.HTTP(func() {
					dsl.GET("/structured")
					dsl.ServerSentEvents("value")
				})
			})
		})
	})
	spec := New(root, openapi.Version32)

	optional := spec.Paths["/optional"].Get.Responses["200"].Value.Content["text/event-stream"].ItemSchema
	require.NotContains(t, optional.Required, "data")
	require.Equal(t, openapi.Type(openapi.String), optional.Properties["data"].Type)
	require.Empty(t, optional.Properties["data"].ContentMediaType)

	requiredAlias := spec.Paths["/required-alias"].Get.Responses["200"].Value.Content["text/event-stream"].ItemSchema
	require.Contains(t, requiredAlias.Required, "data")
	require.Empty(t, requiredAlias.Properties["data"].ContentMediaType)

	structured := spec.Paths["/structured"].Get.Responses["200"].Value.Content["text/event-stream"].ItemSchema
	require.Contains(t, structured.Required, "data")
	require.Equal(t, "application/json", structured.Properties["data"].ContentMediaType)
	require.NotNil(t, structured.Properties["data"].ContentSchema)
}

func TestOperationSecurityMarshal(t *testing.T) {
	securityCases := map[string]struct {
		operation Operation
		expected  map[string]any
	}{
		"nil security is omitted": {
			operation: Operation{Responses: map[string]*ResponseRef{}},
			expected:  map[string]any{"responses": map[string]any{}},
		},
		"empty security is emitted": {
			operation: Operation{
				Responses: map[string]*ResponseRef{},
				Security:  SecurityRequirements{},
			},
			expected: map[string]any{"responses": map[string]any{}, "security": []any{}},
		},
	}
	cases := map[string]struct {
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		"json": {
			marshal:   json.Marshal,
			unmarshal: json.Unmarshal,
		},
		"yaml": {
			marshal:   yaml.Marshal,
			unmarshal: yaml.Unmarshal,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			for securityName, securityTC := range securityCases {
				t.Run(securityName, func(t *testing.T) {
					data, err := tc.marshal(securityTC.operation)
					require.NoError(t, err)

					var actual map[string]any
					require.NoError(t, tc.unmarshal(data, &actual))
					require.Equal(t, securityTC.expected, actual)
				})
			}
		})
	}
}

func TestSecuritySchemesIncludeVisibleOperationsOnly(t *testing.T) {
	root := codegen.RunDSL(t, visibleSecuritySchemesDSL)
	spec := New(root, openapi.Version30)

	visible := root.Service("visible").Method("read").Requirements[0].Schemes[0].Hash()
	hiddenMethod := root.Service("mixed").Method("hidden").Requirements[0].Schemes[0].Hash()
	hiddenService := root.Service("hidden").Method("read").Requirements[0].Schemes[0].Hash()
	require.Contains(t, spec.Components.SecuritySchemes, visible)
	require.NotContains(t, spec.Components.SecuritySchemes, hiddenMethod)
	require.NotContains(t, spec.Components.SecuritySchemes, hiddenService)
}

func TestBuildServersKeepsVariableValuesSeparate(t *testing.T) {
	root := codegen.RunDSL(t, serverVariablesDSL)
	servers := buildServers(root.API.Servers, openapi.Version30, openapi.Values{})
	require.Len(t, servers, 1)

	region := servers[0].Variables["region"]
	require.Equal(t, []any{"west", "east"}, region.Enum)
	require.Equal(t, "west", region.Default)
	require.Equal(t, "Deployment region", region.Description)

	stage := servers[0].Variables["stage"]
	require.Equal(t, []any{"test", "production"}, stage.Enum)
	require.Equal(t, "production", stage.Default)
	require.Equal(t, "Deployment stage", stage.Description)
}

type param struct {
	Name        string
	In          string
	Description string
	Style       string
	Required    bool
	Type        typ
}

var visibleSecuritySchemesDSL = func() {
	var (
		VisibleAuth       = dsl.JWTSecurity("visible_auth")
		HiddenMethodAuth  = dsl.JWTSecurity("hidden_method_auth")
		HiddenServiceAuth = dsl.JWTSecurity("hidden_service_auth")
	)

	dsl.Service("visible", func() {
		dsl.Method("read", func() {
			dsl.Security(VisibleAuth)
			dsl.Payload(func() {
				dsl.Token("token", dsl.String)
			})
			dsl.HTTP(func() {
				dsl.GET("/visible")
			})
		})
	})
	dsl.Service("mixed", func() {
		dsl.Method("hidden", func() {
			dsl.Meta("openapi:generate", "false")
			dsl.Security(HiddenMethodAuth)
			dsl.Payload(func() {
				dsl.Token("token", dsl.String)
			})
			dsl.HTTP(func() {
				dsl.GET("/hidden-method")
			})
		})
	})
	dsl.Service("hidden", func() {
		dsl.Meta("openapi:generate", "false")
		dsl.Method("read", func() {
			dsl.Security(HiddenServiceAuth)
			dsl.Payload(func() {
				dsl.Token("token", dsl.String)
			})
			dsl.HTTP(func() {
				dsl.GET("/hidden-service")
			})
		})
	})
}

var serverVariablesDSL = func() {
	dsl.API("server variables", func() {
		dsl.Server("public", func() {
			dsl.Host("production", func() {
				dsl.URI("https://{region}.{stage}.example.com")
				dsl.Variable("region", dsl.String, "Deployment region", func() {
					dsl.Default("west")
					dsl.Enum("west", "east")
				})
				dsl.Variable("stage", dsl.String, "Deployment stage", func() {
					dsl.Default("production")
					dsl.Enum("test", "production")
				})
			})
		})
	})
	dsl.Service("status", func() {
		dsl.Method("read", func() {
			dsl.HTTP(func() {
				dsl.GET("/status")
			})
		})
	})
}

type requestBody struct {
	Description string
	Type        typ
	Required    bool
}

type response struct {
	Description string
	Type        typ
	Headers     map[string]param
}

type responses map[string]response

func TestBuildOperation(t *testing.T) {
	const svcName = "test service"
	cases := []struct {
		Name string
		DSL  func()

		ExpectedDescription string
		ExpectedDeprecated  bool
		ExpectedParameters  []param
		ExpectedRequestBody *requestBody
		ExpectedResponses   map[string]response
	}{{
		Name: "desc_only",
		DSL:  dsls.DescOnly(svcName, "desc_only", "desc"),

		ExpectedDescription: "desc",
		ExpectedDeprecated:  false,
		ExpectedResponses:   responses{"204": {Description: "No Content response."}},
	}, {
		Name:               "deprecated_only",
		DSL:                dsls.DeprecatedOnly(svcName, "deprecated_only"),
		ExpectedDeprecated: true,
		ExpectedResponses:  responses{"204": {Description: "No Content response."}},
	}, {
		Name: "request_string_body",
		DSL:  dsls.RequestStringBody(svcName, "request_string_body"),

		ExpectedDeprecated:  false,
		ExpectedRequestBody: &requestBody{"body", tstring, true},
		ExpectedResponses:   responses{"204": {Description: "No Content response."}},
	}, {
		Name: "request_object_body",
		DSL:  dsls.RequestObjectBody(svcName, "request_object_body"),

		ExpectedDeprecated:  false,
		ExpectedRequestBody: &requestBody{"Request body for request_object_body.", tobj("name", tstring), true},
		ExpectedResponses:   responses{"204": {Description: "No Content response."}},
	}, {
		Name: "request_streaming_string_body",
		DSL:  dsls.RequestObjectBody(svcName, "request_streaming_string_body"),

		ExpectedDeprecated:  false,
		ExpectedRequestBody: &requestBody{"Request body for request_streaming_string_body.", tobj("name", tstring), true},
		ExpectedResponses:   responses{"204": {Description: "No Content response."}},
	}, {
		Name: "request_map_params",
		DSL:  dsls.RequestMapParams(svcName, "request_map_params"),

		ExpectedDeprecated: false,
		ExpectedParameters: []param{{Name: "param", In: "query", Description: "Query parameters", Style: "deepObject", Type: tobj()}},
		ExpectedResponses:  responses{"204": {Description: "No Content response."}},
	}, {
		Name: "response_array_of_string",
		DSL:  dsls.ResponseArrayOfString(svcName, "response_array_of_string"),

		ExpectedDeprecated: false,
		ExpectedResponses:  responses{"200": {"OK response.", tobj("result", tobj("children", tarray)), nil}},
	}, {
		Name: "response_recursive_user_type",
		DSL:  dsls.ResponseRecursiveUserType(svcName, "response_recursive_user_type"),

		ExpectedDeprecated: false,
		ExpectedResponses:  responses{"200": {"OK response.", tobj("recursive", tobj()), nil}},
	}, {
		Name: "response_recursive_array_user_type",
		DSL:  dsls.ResponseRecursiveArrayUserType(svcName, "response_recursive_array_user_type"),

		ExpectedDeprecated: false,
		ExpectedResponses:  responses{"200": {"OK response.", tobj("result", tobj("children", tarray)), nil}},
	}, {
		Name: "response_skip_response_body_encode_decode",
		DSL:  dsls.ResponseSkipResponseBodyEncodeDecode(svcName, "response_skip_response_body_encode_decode"),

		ExpectedDeprecated: false,
		ExpectedResponses:  responses{"200": {"OK response.", tbinary, nil}},
	}}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			root := codegen.RunDSL(t, c.DSL)

			var bodies *EndpointBodies
			var types map[string]*openapi.Schema
			{
				var bds map[string]map[string]*EndpointBodies
				bds, types = buildBodyTypes(root.API, root.Types, root.ResultTypes, openapi.Version30, expr.NewExampleGenerator(root.API.RandomizerFactory), openapi.Values{})
				if svc, ok := bds[svcName]; ok {
					bodies, ok = svc[c.Name]
					if !ok {
						t.Error("bodies does not contain method details")
						return
					}
				}
			}

			var route *expr.RouteExpr
			if len(root.API.HTTP.Services) == 0 {
				t.Error("no HTTP service created from DSL")
			}
			for _, s := range root.API.HTTP.Services {
				if s.Name() == svcName {
					for _, e := range s.HTTPEndpoints {
						if e.Name() == c.Name {
							route = e.Routes[0]
							break
						}
					}
				}
				if route != nil {
					break
				}
			}
			if route == nil {
				t.Error("could not find route")
				return
			}

			generator := expr.NewExampleGenerator(expr.NewFakerRandomizerFactory(c.Name))
			op := buildOperation(c.Name, route, bodies, generator, root.API.Meta, openapi.Version30, openapi.Values{})

			if op.Description != c.ExpectedDescription {
				t.Errorf("got description %q for method %q, expected %q", op.Description, c.Name, c.ExpectedDescription)
			}
			if len(op.Parameters) != len(c.ExpectedParameters) {
				t.Errorf("got %d parameters, expected %d", len(op.Parameters), len(c.ExpectedParameters))
				return
			}

			if op.Deprecated != c.ExpectedDeprecated {
				t.Errorf("got %t deprecated, expected %t", op.Deprecated, c.ExpectedDeprecated)
			}

			for i, p := range op.Parameters {
				matchesParameter(t, p, types, c.ExpectedParameters[i])
			}
			matchesRequestBody(t, op.RequestBody, types, c.ExpectedRequestBody)
			if len(op.Responses) != len(c.ExpectedResponses) {
				t.Errorf("got %d responses, expected %d", len(op.Responses), len(c.ExpectedResponses))
				return
			}
			for s, r := range op.Responses {
				matchesResponse(t, r, types, c.ExpectedResponses[s])
			}
		})
	}
}

func TestBuildOperationID(t *testing.T) {
	const svcName = "test service"

	cases := []struct {
		Name string
		DSL  func()

		ExpectedOperationIDs []string
	}{
		{
			Name:                 "template_in_method",
			DSL:                  dsls.OperationIDMethod(svcName, "template_in_method", "{method}"),
			ExpectedOperationIDs: []string{"template_in_method"},
		}, {
			Name:                 "template_in_service",
			DSL:                  dsls.OperationIDService(svcName, "template_in_service", "{service}"),
			ExpectedOperationIDs: []string{"test service"},
		}, {
			Name:                 "template_in_api",
			DSL:                  dsls.OperationIDAPI(svcName, "template_in_api", defaultOperationIDFormat),
			ExpectedOperationIDs: []string{"test service#template_in_api"},
		}, {
			Name:                 "multiple_routes",
			DSL:                  dsls.OperationIDMultipleRoutes(svcName, "multiple_routes", defaultOperationIDFormat),
			ExpectedOperationIDs: []string{"test service#multiple_routes", "test service#multiple_routes#1"},
		}, {
			Name:                 "multiple_routes_custom_separator",
			DSL:                  dsls.OperationIDMultipleRoutes(svcName, "multiple_routes_custom_separator", "{service}.{method}(.{routeIndex})"),
			ExpectedOperationIDs: []string{"test service.multiple_routes_custom_separator", "test service.multiple_routes_custom_separator.1"},
		}, {
			Name:                 "multiple_routes_custom_separator_without_routeIndex",
			DSL:                  dsls.OperationIDMultipleRoutes(svcName, "multiple_routes_custom_separator_without_routeIndex", "{service}.{method}"),
			ExpectedOperationIDs: []string{"test service.multiple_routes_custom_separator_without_routeIndex", "test service.multiple_routes_custom_separator_without_routeIndex#1"},
		}, {
			Name:                 "multiple_routes_no_routeIndex_separator",
			DSL:                  dsls.OperationIDMultipleRoutes(svcName, "multiple_routes_no_routeIndex_separator", "{service}.{method}({routeIndex})"),
			ExpectedOperationIDs: []string{"test service.multiple_routes_no_routeIndex_separator", "test service.multiple_routes_no_routeIndex_separator1"},
		}, {
			Name:                 "multiple_routes_long_separator",
			DSL:                  dsls.OperationIDMultipleRoutes(svcName, "multiple_routes_long_separator", "{service}.{method}(someWordsHere and maybe some spaces{routeIndex})"),
			ExpectedOperationIDs: []string{"test service.multiple_routes_long_separator", "test service.multiple_routes_long_separatorsomeWordsHere and maybe some spaces1"},
		}, {
			Name:                 "custom_static_operation_id",
			DSL:                  dsls.OperationIDMethod(svcName, "custom_static_operation_id", "listThings"),
			ExpectedOperationIDs: []string{"listThings"},
		},
	}

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			api := codegen.RunDSL(t, c.DSL).API

			if len(api.HTTP.Services) == 0 {
				t.Error("no HTTP service created from DSL")
			}

			for _, s := range api.HTTP.Services {
				if s.Name() == svcName {
					for _, e := range s.HTTPEndpoints {
						for i, r := range e.Routes {
							generator := expr.NewExampleGenerator(expr.NewFakerRandomizerFactory(c.Name))
							op := buildOperation(c.Name, r, &EndpointBodies{}, generator, api.Meta, openapi.Version30, openapi.Values{})

							if len(c.ExpectedOperationIDs) == 0 {
								t.Error("no expected operation IDs")
								return
							}

							if op.OperationID != c.ExpectedOperationIDs[i] {
								t.Errorf("got operation ID %q, expected %q", op.OperationID, c.ExpectedOperationIDs[i])
								return
							}
						}
					}
				}
			}
		})
	}
}

func matchesParameter(t *testing.T, p *ParameterRef, types map[string]*openapi.Schema, expected param) {
	matchesParameterHeader(t, p, types, expected, "parameter")
}
func matchesParameterHeader(t *testing.T, p *ParameterRef, types map[string]*openapi.Schema, expected param, title string) {
	if p.Value == nil {
		t.Errorf("no value for %s", title)
		return
	}
	if p.Ref != "" {
		t.Errorf("got ref %q for %s %q, expected none", p.Ref, title, p.Value.Name)
	}
	v := p.Value
	if v.Name != expected.Name {
		t.Errorf("got %s name %q, expected %q", title, v.Name, expected.Name)
	}
	if v.In != expected.In {
		t.Errorf("got %s in %q, expected %q", title, v.In, expected.In)
	}
	if v.Description != expected.Description {
		t.Errorf("got %s description %q, expected %q", title, v.Description, expected.Description)
	}
	if v.Style != expected.Style {
		t.Errorf("got %s style %q, expected %q", title, v.Style, expected.Style)
	}
	if v.Required != expected.Required {
		t.Errorf("got %s required %v, expected %v", title, v.Required, expected.Required)
	}
	matchesSchema(t, fmt.Sprintf("%s %q", title, v.Name), v.Schema, types, expected.Type)
	if v.Content != nil {
		t.Errorf("got content %#v, expected none", v.Content)
	}
}

func matchesRequestBody(t *testing.T, b *RequestBodyRef, types map[string]*openapi.Schema, expected *requestBody) {
	if b == nil {
		if expected != nil {
			t.Error("request body is nil")
		}
		return
	}
	if b.Value == nil {
		t.Error("no value for request body")
		return
	}
	if b.Ref != "" {
		t.Errorf("got ref %q for request body, expected none", b.Ref)
	}
	v := b.Value
	if v.Description != expected.Description {
		t.Errorf("got request body description %q, expected %q", v.Description, expected.Description)
	}
	if v.Required != expected.Required {
		t.Errorf("got request body required %v, expected %v", v.Required, expected.Required)
	}
	ct, ok := v.Content["application/json"]
	if !ok {
		t.Error("missing request content, expected application/json")
		return
	}
	matchesSchema(t, "request body", ct.Schema, types, expected.Type)
}

func matchesResponse(t *testing.T, r *ResponseRef, types map[string]*openapi.Schema, expected response) {
	if r.Value == nil {
		t.Error("no value for response")
		return
	}
	if r.Ref != "" {
		t.Errorf("got ref %q for response, expected none", r.Ref)
	}
	v := r.Value
	if v.Description == nil && expected.Description != "" {
		t.Errorf("got no response description, expected %q", expected.Description)
	} else if *v.Description != expected.Description {
		t.Errorf("got response description %q, expected %q", *v.Description, expected.Description)
	}
	if len(v.Headers) != len(expected.Headers) {
		t.Errorf("got %d response header(s), expected %d", len(v.Headers), len(expected.Headers))
		return
	}
	for n, h := range v.Headers {
		exp, ok := expected.Headers[n]
		if !ok {
			t.Errorf("response header %q not expected", n)
		}
		matchesHeader(t, h, types, exp)
	}
	if expected.Type.Type != "" {
		ct, ok := v.Content["application/json"]
		if !ok {
			t.Error("missing response content, expected application/json")
			return
		}
		matchesSchema(t, "response body", ct.Schema, types, expected.Type)
	}
}

func matchesHeader(t *testing.T, h *HeaderRef, types map[string]*openapi.Schema, expected param) {
	if h.Value == nil {
		t.Error("no value for header")
		return
	}
	if h.Ref != "" {
		t.Errorf("got ref %q for header, expected none", h.Ref)
	}
	v := h.Value
	par := &ParameterRef{Value: &Parameter{
		Description:     v.Description,
		Style:           v.Style,
		Explode:         v.Explode,
		AllowEmptyValue: v.AllowEmptyValue,
		AllowReserved:   v.AllowReserved,
		Deprecated:      v.Deprecated,
		Required:        v.Required,
		Schema:          v.Schema,
		Example:         v.Example,
		Examples:        v.Examples,
		Content:         v.Content,
		Extensions:      v.Extensions,
		In:              "header",
	}}
	matchesParameterHeader(t, par, types, expected, "header")
}

var noSecurityOverridesAPISecurityDSL = func() {
	var JWTAuth = dsl.JWTSecurity("jwt")

	dsl.API("test", func() {
		dsl.Security(JWTAuth)
	})

	dsl.Service("test", func() {
		dsl.Method("secure", func() {
			dsl.Payload(func() {
				dsl.Token("token", dsl.String)
				dsl.Required("token")
			})
			dsl.HTTP(func() {
				dsl.GET("/secure")
			})
		})
		dsl.Method("public", func() {
			dsl.NoSecurity()
			dsl.HTTP(func() {
				dsl.GET("/public")
			})
		})
	})
}

var noSecurityOverridesServiceSecurityDSL = func() {
	var JWTAuth = dsl.JWTSecurity("jwt")

	dsl.API("test", func() {})

	dsl.Service("test", func() {
		dsl.Security(JWTAuth)
		dsl.Method("service-secure", func() {
			dsl.Payload(func() {
				dsl.Token("token", dsl.String)
				dsl.Required("token")
			})
			dsl.HTTP(func() {
				dsl.GET("/service-secure")
			})
		})
		dsl.Method("service-public", func() {
			dsl.NoSecurity()
			dsl.HTTP(func() {
				dsl.GET("/service-public")
			})
		})
	})
}

var streamingResponseStatusDSL = func() {
	dsl.Service("streaming", func() {
		dsl.Method("sse", func() {
			dsl.StreamingResult(dsl.String)
			dsl.HTTP(func() {
				dsl.GET("/sse")
				dsl.ServerSentEvents()
			})
		})
		dsl.Method("websocket", func() {
			dsl.StreamingResult(dsl.String)
			dsl.HTTP(func() {
				dsl.GET("/websocket")
			})
		})
	})
}
