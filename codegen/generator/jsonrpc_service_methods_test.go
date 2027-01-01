// This file checks that a JSON-RPC service needs a method only after plugins
// have prepared the design.
package generator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

// TestJSONRPCServiceRequiresMethod runs both commands on a service that
// declares a JSON-RPC route and gets its JSON-RPC method from the design, from
// a plugin, or not at all.
func TestJSONRPCServiceRequiresMethod(t *testing.T) {
	cases := []struct {
		name         string
		designMethod bool
		pluginMethod bool
		wantError    string
	}{
		{name: "design method", designMethod: true},
		{name: "plugin method", pluginMethod: true},
		{
			name:      "no method",
			wantError: `service "things": JSON-RPC configuration has no JSON-RPC methods. Add JSONRPC to a method or remove the service's JSONRPC block`,
		},
	}
	for _, command := range []string{"gen", "example"} {
		for _, tc := range cases {
			t.Run(command+"/"+tc.name, func(t *testing.T) {
				root := codegen.RunDSL(t, func() {
					dsl.Service("things", func() {
						dsl.JSONRPC(func() {
							dsl.POST("/rpc")
						})
						dsl.Method("read", func() {
							dsl.HTTP(func() {
								dsl.GET("/things")
							})
							if tc.designMethod {
								dsl.JSONRPC(func() {})
							}
						})
					})
				})
				registry := newDefaultRegistry()
				registry.registerPlugin("add-method", command, pluginNormal, func() Plugin {
					return Plugin{Prepare: func(_ string, roots []eval.Root) error {
						if tc.pluginMethod {
							return attachJSONRPCMethod(roots[0].(*expr.RootExpr), "things")
						}
						return nil
					}}
				})
				err := executeGeneration("generated.local/gen", []eval.Root{root}, command, registry)
				if tc.wantError != "" {
					require.Error(t, err)
					assert.Contains(t, err.Error(), tc.wantError)
					return
				}
				require.NoError(t, err)
			})
		}
	}
}

// attachJSONRPCMethod adds one JSON-RPC method to a service whose design
// declares only a JSON-RPC route.
func attachJSONRPCMethod(root *expr.RootExpr, name string) error {
	transport := root.API.JSONRPC.Service(name)
	service := transport.ServiceExpr
	method := &expr.MethodExpr{
		Name:    "added",
		Payload: &expr.AttributeExpr{Type: expr.Empty},
		Result:  &expr.AttributeExpr{Type: expr.String},
		Meta:    expr.MetaExpr{"jsonrpc": []string{}},
		Service: service,
	}
	endpoint := &expr.HTTPEndpointExpr{
		MethodExpr: method,
		Service:    transport,
		Body:       method.Payload,
		Params:     expr.NewEmptyMappedAttributeExpr(),
		Headers:    expr.NewEmptyMappedAttributeExpr(),
		Cookies:    expr.NewEmptyMappedAttributeExpr(),
		Meta:       expr.MetaExpr{"jsonrpc": []string{}},
	}
	endpoint.Routes = []*expr.RouteExpr{{Method: "POST", Path: "/rpc", Endpoint: endpoint}}
	service.Methods = append(service.Methods, method)
	transport.HTTPEndpoints = append(transport.HTTPEndpoints, endpoint)
	return root.EvaluateAttachedServices([]*expr.ServiceExpr{service})
}
