package expr_test

import (
	"errors"
	"strings"
	"testing"

	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/expr/testdata"
)

func TestHTTPRouteValidation(t *testing.T) {
	cases := []struct {
		Name  string
		DSL   func()
		Error string
	}{
		{"valid", testdata.ValidRouteDSL, ""},
		{"valid-mid-segment", testdata.ValidMidSegmentRouteDSL, ""},
		{"missing-mid-segment-route-param", testdata.MissingMidSegmentRouteParamDSL, `route POST "/{year}-{month}-{day}" of service "MissingMidSegmentRouteParam" HTTP endpoint "Method": Route param "month" not found in method payload
route POST "/{year}-{month}-{day}" of service "MissingMidSegmentRouteParam" HTTP endpoint "Method": Route param "day" not found in method payload
service "MissingMidSegmentRouteParam" HTTP endpoint "Method": Path parameter "month" not found in payload.
service "MissingMidSegmentRouteParam" HTTP endpoint "Method": Path parameter "day" not found in payload.`,
		},
		{"duplicate-mid-segment-wc-route", testdata.DuplicateMidSegmentWCRouteDSL, `route POST "/{year}-{year}" of service "DuplicateMidSegmentWCRoute" HTTP endpoint "Method": Wildcard "year" appears multiple times in full path "/{year}-{year}"`},
		{"duplicate-wc-route", testdata.DuplicateWCRouteDSL, `route POST "/{id}" of service "DuplicateWCRoute" HTTP endpoint "Method": Wildcard "id" appears multiple times in full path "/{id}/{id}"`},
		{"disallow-response-body", testdata.DisallowResponseBodyHeadDSL, `route HEAD "/" of service "DisallowResponseBody" HTTP endpoint "Method": HTTP status 200: Response body defined for HEAD method which does not allow response body.
route HEAD "/" of service "DisallowResponseBody" HTTP endpoint "Method": HTTP status 404: Response body defined for HEAD method which does not allow response body.`,
		},
		{"invalid", testdata.InvalidRouteDSL, "routes at the service level are only allowed for JSON-RPC services. Use method-level routes instead. in service \"InvalidRoute\""},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Error == "" {
				expr.RunDSL(t, c.DSL)
			} else {
				err := expr.RunInvalidDSL(t, c.DSL)
				got := stripValidationLocations(err.Error())
				if !strings.HasSuffix(got, c.Error) {
					t.Errorf("got error %q\nexpected %q", got, c.Error)
				}
			}
		})
	}
}

func TestHTTPEndpointPrepare(t *testing.T) {
	cases := map[string]struct {
		DSL     func()
		Headers []string
		Params  []string
		Cookies []string
		Error   string
	}{
		"valid": {
			DSL:    testdata.ValidRouteDSL,
			Params: []string{"base_id", "id"},
		},
		"with parent": {
			DSL:     testdata.EndpointWithParentDSL,
			Headers: []string{"pheader", "header"},
			Params:  []string{"pparam", "param"},
			Cookies: []string{"pcookie", "cookie"},
		},
		"with parent revert": {
			DSL:     testdata.EndpointWithParentRevertDSL,
			Headers: []string{"pheader", "header"},
			Params:  []string{"pparam", "param"},
			Cookies: []string{"pcookie", "cookie"},
		},
		"error": {
			DSL:   testdata.EndpointRecursiveParentDSL,
			Error: "service \"Parent\": Parent service Child is also child\nservice \"Child\": Parent service Parent is also child",
		},
	}
	for n, c := range cases {
		t.Run(n, func(t *testing.T) {
			if c.Error == "" {
				root := expr.RunDSL(t, c.DSL)
				e := root.API.HTTP.Services[len(root.API.HTTP.Services)-1].HTTPEndpoints[0]

				ht := expr.AsObject(e.Headers.Type)
				if len(*ht) != len(c.Headers) {
					t.Errorf("got %d headers, expected %d", len(*ht), len(c.Headers))
				} else {
					for _, n := range c.Headers {
						if ht.Attribute(n) == nil {
							t.Errorf("header %q is missing", n)
						}
					}
				}

				ct := expr.AsObject(e.Cookies.Type)
				if len(*ct) != len(c.Cookies) {
					t.Errorf("got %d cookies, expected %d", len(*ct), len(c.Cookies))
				} else {
					for _, n := range c.Cookies {
						if ct.Attribute(n) == nil {
							t.Errorf("cookie %q is missing", n)
						}
					}
				}

				pt := expr.AsObject(e.Params.Type)
				if len(*pt) != len(c.Params) {
					t.Errorf("got %d params, expected %d", len(*pt), len(c.Params))
				} else {
					for _, n := range c.Params {
						if pt.Attribute(n) == nil {
							t.Errorf("param %q is missing", n)
						}
					}
				}
			} else {
				err := expr.RunInvalidDSL(t, c.DSL)
				got := stripValidationLocations(err.Error())
				if got != c.Error {
					t.Errorf("got error %q, expected %q", got, c.Error)
				}
			}
		})
	}
}

func TestHTTPEndpointValidation(t *testing.T) {
	cases := map[string]struct {
		DSL   func()
		Error string
	}{
		"endpoint-body-as-payload-prop": {
			DSL: testdata.EndpointBodyAsPayloadProp,
		},
		"endpoint-body-as-missed-payload-prop": {
			DSL:   testdata.EndpointBodyAsMissedPayloadProp,
			Error: `Request type does not have an attribute named "name" in service "Service" HTTP endpoint "Method"`,
		},
		"endpoint-body-extend-payload": {
			DSL: testdata.EndpointBodyExtendPayload,
		},
		"endpoint-body-as-user-type": {
			DSL: testdata.EndpointBodyAsUserType,
		},
		"endpoint-map-params-scalar-payload": {
			DSL:   testdata.EndpointMapParamsScalarPayload,
			Error: `service "Service" HTTP endpoint "Method": MapParams is set but payload is not a map`,
		},
		"endpoint-map-params-scalar-payload-attribute": {
			DSL:   testdata.EndpointMapParamsScalarPayloadAttribute,
			Error: `service "Service" HTTP endpoint "Method": MapParams is set but payload has no attribute "filter"`,
		},
		"endpoint-map-params-referenced-attribute": {
			DSL: testdata.EndpointMapParamsReferencedAttribute,
			Error: `service "Service" HTTP endpoint "Map": MapParams is set but payload has no attribute "filter"
service "Service" HTTP endpoint "Object": MapParams is set but payload has no attribute "filter"`,
		},
		"endpoint-map-params-extended-attribute": {
			DSL: testdata.EndpointMapParamsExtendedAttribute,
		},
		"endpoint-map-params-not-map": {
			DSL:   testdata.EndpointMapParamsNotMap,
			Error: `service "Service" HTTP endpoint "Method": MapParams is set but payload attribute "filter" is not a map`,
		},
		"endpoint-map-params-nested-map": {
			DSL:   testdata.EndpointMapParamsNestedMap,
			Error: `service "Service" HTTP endpoint "Method": MapParams is set but payload attribute "filter" element type is not a primitive or an array of primitives`,
		},
		"endpoint-missing-token": {
			DSL:   testdata.EndpointMissingToken,
			Error: `service "Service" method "Method": payload of method "Method" of service "Service" does not define a JWT attribute, use Token to define one`,
		},
		"endpoint-missing-token-payload": {
			DSL:   testdata.EndpointMissingTokenPayload,
			Error: `service "Service" method "Method": payload of method "Method" of service "Service" does not define a JWT attribute, use Token to define one`,
		},
		"endpoint-missing-token-extend": {
			DSL: testdata.EndpointExtendToken,
		},
		"endpoint-has-parent": {
			DSL: testdata.EndpointHasParent,
		},
		"endpoint-has-parent-and-other": {
			DSL: testdata.EndpointHasParentAndOther,
		},
		"endpoint-has-skip-request-encode-and-payload-streaming": {
			DSL:   testdata.EndpointHasSkipRequestEncodeAndPayloadStreaming,
			Error: `service "Service" HTTP endpoint "Method": Endpoint cannot use SkipRequestBodyEncodeDecode when method defines a StreamingPayload.`,
		},
		"endpoint-has-skip-request-encode-and-result-streaming": {
			DSL:   testdata.EndpointHasSkipRequestEncodeAndResultStreaming,
			Error: `service "Service" HTTP endpoint "Method": Endpoint cannot use SkipRequestBodyEncodeDecode when method defines a StreamingResult. Use SkipResponseBodyEncodeDecode instead.`,
		},
		"endpoint-has-skip-response-encode-and-payload-streaming": {
			DSL:   testdata.EndpointHasSkipResponseEncodeAndPayloadStreaming,
			Error: `service "Service" HTTP endpoint "Method": Endpoint cannot use SkipResponseBodyEncodeDecode when method defines a StreamingPayload. Use SkipRequestBodyEncodeDecode instead.`,
		},
		"endpoint-has-skip-response-encode-and-result-streaming": {
			DSL: testdata.EndpointHasSkipResponseEncodeAndResultStreaming,
			Error: `service "Service" HTTP endpoint "Method": Endpoint cannot use SkipResponseBodyEncodeDecode when method defines a StreamingResult.
service "Service" HTTP endpoint "Method": HTTP endpoint response body must be empty when using SkipResponseBodyEncodeDecode. Make sure to define headers and cookies as needed.`,
		},
		"endpoint-has-skip-encode-and-grpc": {
			DSL:   testdata.EndpointHasSkipEncodeAndGRPC,
			Error: `service "Service" HTTP endpoint "Method": Endpoint cannot use SkipRequestBodyEncodeDecode and define a gRPC transport.`,
		},
		"endpoint-has-skip-encode-and-jsonrpc": {
			DSL:   testdata.EndpointHasSkipEncodeAndJSONRPC,
			Error: `service "Service" HTTP endpoint "Method": Endpoint cannot use SkipRequestBodyEncodeDecode and define a JSON-RPC transport.`,
		},
		"jsonrpc-endpoint-has-skip-encode": {
			DSL:   testdata.JSONRPCEndpointHasSkipEncode,
			Error: `service "Service" HTTP endpoint "Method": Endpoint cannot use SkipRequestBodyEncodeDecode and define a JSON-RPC transport.`,
		},
		"skip-encode-beside-jsonrpc-method": {
			DSL: testdata.SkipEncodeBesideJSONRPCMethod,
		},
		"endpoint-payload-missing-required": {
			DSL:   testdata.EndpointPayloadMissingRequired,
			Error: `service "Service" HTTP endpoint "Method": The following HTTP request body attribute is required but the corresponding method payload attribute is not: nonreq. Use 'Required' to make the attribute required in the method payload as well.`,
		},
		"endpoint-multipart-without-body": {
			DSL:   testdata.EndpointMultipartWithoutBody,
			Error: `service "Service" HTTP endpoint "Method": MultipartRequest requires a request body.`,
		},
		"two untagged success responses": {
			DSL: func() {
				dsl.Service("Service", func() {
					dsl.Method("Method", func() {
						dsl.Result(dsl.String)
						dsl.HTTP(func() {
							dsl.GET("/")
							dsl.Response(dsl.StatusOK)
							dsl.Response(dsl.StatusAccepted)
						})
					})
				})
			},
			Error: `HTTP response of service "Service" HTTP endpoint "Method": Multiple response definitions without a Tag`,
		},
		"tagged response and default response": {
			DSL: func() {
				dsl.Service("Service", func() {
					dsl.Method("Method", func() {
						dsl.Result(func() {
							dsl.Attribute("outcome", dsl.String)
						})
						dsl.HTTP(func() {
							dsl.GET("/")
							dsl.Response(dsl.StatusAccepted, func() {
								dsl.Tag("outcome", "accepted")
							})
							dsl.Response(dsl.StatusOK)
						})
					})
				})
			},
		},
		"streaming-endpoint-has-request-body": {
			DSL: testdata.StreamingEndpointRequestBody,
			Error: `service "Service" HTTP endpoint "MethodA": HTTP endpoint request body must be empty when the endpoint uses streaming. Payload attributes must be mapped to headers and/or params.
service "Service" HTTP endpoint "MethodB": HTTP endpoint request body must be empty when the endpoint uses streaming. Payload attributes must be mapped to headers and/or params.
service "Service" HTTP endpoint "MethodC": HTTP endpoint request body must be empty when the endpoint uses streaming. Payload attributes must be mapped to headers and/or params.`,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if c.Error == "" {
				expr.RunDSL(t, c.DSL)
			} else {
				var errs []error
				err := expr.RunInvalidDSL(t, c.DSL)
				if err != nil {
					var merr eval.MultiError
					if errors.As(err, &merr) {
						for _, e := range merr {
							errs = append(errs, e.GoError)
						}
					} else {
						errs = append(errs, err)
					}
				}
				if len(errs) > 1 || len(errs) == 0 {
					t.Errorf("got %d errors, expected 1", len(errs))
				} else if got := stripValidationLocations(errs[0].Error()); got != c.Error {
					t.Errorf("got `%s`, expected `%s`", got, c.Error)
				}
			}
		})
	}
}

func TestHTTPWebSocketViewedResultValidation(t *testing.T) {
	tests := []struct {
		name           string
		collection     bool
		collectionView string
		method         func(*expr.ResultTypeExpr)
		err            string
	}{
		{
			name: "client stream with caller-selected view",
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.Result(result)
			},
			err: `service "Service" HTTP endpoint "Method": Endpoint cannot choose a result view at runtime when the method defines StreamingPayload because the WebSocket connection starts before the result view is known. Select a view in Result or StreamingResult.`,
		},
		{
			name: "bidirectional stream with caller-selected view",
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.StreamingResult(result)
			},
			err: `service "Service" HTTP endpoint "Method": Endpoint cannot choose a result view at runtime when the method defines StreamingPayload because the WebSocket connection starts before the result view is known. Select a view in Result or StreamingResult.`,
		},
		{
			name:       "client stream with caller-selected collection view",
			collection: true,
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.Result(result)
			},
			err: `service "Service" HTTP endpoint "Method": Endpoint cannot choose a result view at runtime when the method defines StreamingPayload because the WebSocket connection starts before the result view is known. Select a view in Result or StreamingResult.`,
		},
		{
			name: "client stream with fixed view",
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.Result(result, func() {
					dsl.View("tiny")
				})
			},
		},
		{
			name: "bidirectional stream with fixed view",
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.StreamingResult(result, func() {
					dsl.View("tiny")
				})
			},
		},
		{
			name:       "client stream with fixed collection view",
			collection: true,
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.Result(result, func() {
					dsl.View("tiny")
				})
			},
		},
		{
			name:           "client stream with view fixed by collection type",
			collection:     true,
			collectionView: "tiny",
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.Result(result)
			},
		},
		{
			name: "server stream with caller-selected view",
			method: func(result *expr.ResultTypeExpr) {
				dsl.StreamingResult(result)
			},
		},
		{
			name: "client stream without views",
			method: func(*expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.Result(dsl.String)
			},
		},
		{
			name: "bidirectional stream without views",
			method: func(*expr.ResultTypeExpr) {
				dsl.StreamingPayload(dsl.String)
				dsl.StreamingResult(dsl.String)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			design := httpWebSocketViewedResultDSL(test.collection, test.collectionView, test.method)
			if test.err == "" {
				expr.RunDSL(t, design)
				return
			}
			err := expr.RunInvalidDSL(t, design)
			if got := stripValidationLocations(err.Error()); got != test.err {
				t.Errorf("got %q, expected %q", got, test.err)
			}
		})
	}
}

// httpWebSocketViewedResultDSL defines a result with two response shapes and
// lets each test choose how the method streams it.
func httpWebSocketViewedResultDSL(collection bool, collectionView string, method func(*expr.ResultTypeExpr)) func() {
	return func() {
		result := dsl.ResultType("application/vnd.websocket-view", func() {
			dsl.Attribute("name", dsl.String)
			dsl.View("tiny", func() {
				dsl.Attribute("name")
			})
		})
		if collection {
			if collectionView == "" {
				result = dsl.CollectionOf(result)
			} else {
				result = dsl.CollectionOf(result, func() {
					dsl.View(collectionView)
				})
			}
		}
		dsl.Service("Service", func() {
			dsl.Method("Method", func() {
				method(result)
				dsl.HTTP(func() {
					dsl.GET("/")
				})
			})
		})
	}
}

func TestHTTPEndpointParentRequired(t *testing.T) {
	root := expr.RunDSL(t, testdata.EndpointHasParent)
	svc := root.Service("Child")
	if svc == nil {
		t.Fatal(`unexpected error, service "Child" not found`)
	}
	m := svc.Method("Method")
	if m == nil || m.Payload == nil {
		t.Fatal(`unexpected error, method "Method" or its payload not found`)
	}
	if !m.Payload.IsRequired("ancestor_id") {
		t.Errorf(`expected "ancestor_id" is required, but not so`)
	}
	if !m.Payload.IsRequired("parent_id") {
		t.Errorf(`expected "parent_id" is required, but not so`)
	}
}

func TestHTTPEndpointFinalization(t *testing.T) {
	cases := map[string]struct {
		DSL          func()
		ExpectedBody expr.DataType
	}{
		"body-as-extend-type": {
			DSL:          testdata.FinalizeEndpointBodyAsExtendedTypeDSL,
			ExpectedBody: testdata.FinalizeEndpointBodyAsExtendedType,
		},
		"body-as-prop-with-extend-type": {
			DSL:          testdata.FinalizeEndpointBodyAsPropWithExtendedTypeDSL,
			ExpectedBody: testdata.FinalizeEndpointBodyAsPropWithExtendedType,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := expr.RunDSL(t, tc.DSL)
			e := root.API.HTTP.Services[0].HTTPEndpoints[0]

			if tc.ExpectedBody != nil {
				if e.Body == nil {
					t.Errorf("got endpoint without body, expected endpoint with body")
					return
				}
				bodyObj := *expr.AsObject(e.Body.Type)
				expectedBodyObj := *expr.AsObject(tc.ExpectedBody)
				if len(bodyObj) != len(expectedBodyObj) {
					t.Errorf("got %d, expected %d attribute(s) in endpoint body", len(bodyObj), len(expectedBodyObj))
				} else {
					for i := range expectedBodyObj {
						if bodyObj[i].Name != expectedBodyObj[i].Name {
							t.Errorf("got %q, expected %q attribute in endpoint body", bodyObj[i].Name, expectedBodyObj[i].Name)
						}
					}
				}
			}
		})
	}
}

func TestHTTPAuthorizationMapping(t *testing.T) {
	cases := []struct {
		Name           string
		DSL            func()
		ExpectedHeader string
	}{{
		Name:           "explicit",
		DSL:            testdata.ExplicitAuthHeaderDSL,
		ExpectedHeader: "token",
	}, {
		Name:           "implicit",
		DSL:            testdata.ImplicitAuthHeaderDSL,
		ExpectedHeader: "Authorization",
	},
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			root := expr.RunDSL(t, tc.DSL)
			e := root.API.HTTP.Services[0].HTTPEndpoints[0]
			if e.Headers == nil {
				t.Errorf("got endpoint without header, expected endpoint with HTTP header")
				return
			}
			if len(*expr.AsObject(e.Headers.Type)) != 1 {
				t.Errorf("got %d, expected 1 attribute in endpoint headers", len(*expr.AsObject(e.Headers.Type)))
				return
			}
			n := e.Headers.ElemName("token")
			if n != tc.ExpectedHeader {
				t.Errorf("got %q, expected %q attribute in endpoint headers", n, tc.ExpectedHeader)
			}
		})
	}
}
