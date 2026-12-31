package expr

import "goa.design/goa/v3/eval"

type (
	// JSONRPCExpr contains the API level JSON-RPC specific expressions.
	JSONRPCExpr struct {
		HTTPExpr
	}
)

// EvalName returns the name printed in case of evaluation error.
func (*JSONRPCExpr) EvalName() string {
	return "API JSON-RPC"
}

// Prepare copies shared HTTP request settings to the JSON-RPC API. JSON-RPC
// error mappings stay separate because their codes belong to JSON-RPC, not
// HTTP.
func (j *JSONRPCExpr) Prepare() {
	j.Path = Root.API.HTTP.Path
	j.Params = Root.API.HTTP.Params
	j.Headers = Root.API.HTTP.Headers
	j.Cookies = Root.API.HTTP.Cookies
	j.SSE = Root.API.HTTP.SSE
}

// Validate checks that each JSON-RPC service has an endpoint to mount.
func (j *JSONRPCExpr) Validate() error {
	var verr eval.ValidationErrors
	for _, service := range j.Services {
		if len(service.HTTPEndpoints) == 0 {
			verr.Add(service, "JSON-RPC configuration has no JSON-RPC methods. Add JSONRPC to a method or remove the service's JSONRPC block")
		}
	}
	return &verr
}
