package expr

import (
	"fmt"
	"path"
	"strings"

	"github.com/dimfeld/httppath"
	"goa.design/goa/v3/eval"
)

type (
	// HTTPServiceExpr describes a HTTP service. It defines both a result
	// type and a set of endpoints that can be executed through HTTP
	// requests. HTTPServiceExpr embeds a ServiceExpr and adds HTTP specific
	// properties.
	HTTPServiceExpr struct {
		eval.DSLFunc
		// Root is the root HTTP expression.
		Root *HTTPExpr
		// ServiceExpr is the service expression that backs this
		// service.
		ServiceExpr *ServiceExpr
		// Common URL prefixes to all service endpoint HTTP requests
		Paths []string
		// Params defines the HTTP request path and query parameters
		// common to all the service endpoints.
		Params *MappedAttributeExpr
		// Headers defines the HTTP request headers common to all the
		// service endpoints.
		Headers *MappedAttributeExpr
		// Cookies defines the HTTP request cookies common to all the
		// service endpoints.
		Cookies *MappedAttributeExpr
		// Name of parent service if any
		ParentName string
		// Endpoint with canonical service path
		CanonicalEndpointName string
		// HTTPEndpoints is the list of service endpoints.
		HTTPEndpoints []*HTTPEndpointExpr
		// HTTPErrors lists HTTP errors that apply to all endpoints.
		HTTPErrors []*HTTPErrorExpr
		// FileServers is the list of static asset serving endpoints
		FileServers []*HTTPFileServerExpr
		// SSE defines the Server-Sent Events configuration for all streaming endpoints
		// in this service. If nil, streaming endpoints use WebSockets by default.
		SSE *HTTPSSEExpr
		// JSONRPCRoute is the route used for all JSON-RPC endpoints in this service.
		// Only applicable to JSON-RPC services.
		JSONRPCRoute *RouteExpr
		// Meta is a set of key/value pairs with semantic that is
		// specific to each generator.
		Meta MetaExpr
		// BodyFieldNames maps fields of exact named declarations to wire names
		// in this service's HTTP bodies. Other transports retain their names.
		BodyFieldNames map[UserType]map[string]string
		// mappedBodyOrigins gives copies of one declaration the same HTTP
		// identity within this service while keeping their attributes separate.
		mappedBodyOrigins map[UserType]UserType
	}
)

// Name of service (service)
func (svc *HTTPServiceExpr) Name() string {
	return svc.ServiceExpr.Name
}

// Description of service (service)
func (svc *HTTPServiceExpr) Description() string {
	return svc.ServiceExpr.Description
}

// Error returns the error contract available to service-level HTTP mappings.
// Service declarations take precedence over reusable API declarations.
func (svc *HTTPServiceExpr) Error(name string) *ErrorExpr {
	if serviceError := svc.ServiceExpr.Error(name); serviceError != nil {
		return serviceError
	}
	return svc.ServiceExpr.design.Error(name)
}

// Endpoint returns the service endpoint with the given name or nil if there
// isn't one.
func (svc *HTTPServiceExpr) Endpoint(name string) *HTTPEndpointExpr {
	for _, a := range svc.HTTPEndpoints {
		if a.Name() == name {
			return a
		}
	}
	return nil
}

// EndpointFor builds the endpoint for the given method.
func (svc *HTTPServiceExpr) EndpointFor(m *MethodExpr) *HTTPEndpointExpr {
	if e := svc.Endpoint(m.Name); e != nil {
		return e
	}
	e := &HTTPEndpointExpr{MethodExpr: m, Service: svc}
	svc.HTTPEndpoints = append(svc.HTTPEndpoints, e)
	return e
}

// CanonicalEndpoint returns the canonical endpoint of the service if any.
// The canonical endpoint is used to compute hrefs to services.
func (svc *HTTPServiceExpr) CanonicalEndpoint() *HTTPEndpointExpr {
	name := svc.CanonicalEndpointName
	if name == "" {
		name = "show"
	}
	return svc.Endpoint(name)
}

// FullPaths computes the base paths to the service endpoints concatenating the
// API and parent service base paths as needed.
func (svc *HTTPServiceExpr) FullPaths() []string {
	if len(svc.Paths) == 0 {
		return []string{path.Join(svc.Root.Path)}
	}
	var paths []string
	for _, p := range svc.Paths {
		if strings.HasPrefix(p, "//") {
			paths = append(paths, httppath.Clean(p))
			continue
		}
		var basePaths []string
		if p := svc.Parent(); p != nil {
			if ca := p.CanonicalEndpoint(); ca != nil {
				if routes := ca.Routes; len(routes) > 0 {
					// Note: all these tests should be true at code
					// generation time as DSL validation makes sure
					// that parent services have a canonical path.
					fullPaths := routes[0].FullPaths()
					basePaths = make([]string, len(fullPaths))
					for i, p := range fullPaths {
						basePaths[i] = path.Join(p)
					}
				}
			}
		} else {
			basePaths = []string{svc.Root.Path}
		}
		for _, base := range basePaths {
			v := httppath.Clean(path.Join(base, p))
			// path has trailing slash
			if strings.HasSuffix(p, "/") {
				v += "/"
			}
			paths = append(paths, v)
		}
	}
	return paths
}

// Parent returns the parent service if any, nil otherwise.
func (svc *HTTPServiceExpr) Parent() *HTTPServiceExpr {
	if svc.ParentName != "" {
		if parent := svc.Root.Service(svc.ParentName); parent != nil {
			return parent
		}
	}
	return nil
}

// HTTPError returns the service HTTP error with given name if any.
func (svc *HTTPServiceExpr) HTTPError(name string) *HTTPErrorExpr {
	for _, erro := range svc.HTTPErrors {
		if erro.Name == name {
			return erro
		}
	}
	return nil
}

// EvalName returns the generic definition name used in error messages.
func (svc *HTTPServiceExpr) EvalName() string {
	if svc.Name() == "" {
		return "unnamed service"
	}
	return fmt.Sprintf("service %#v", svc.Name())
}

// IsJSONRPC reports whether svc describes the JSON-RPC transport for its service.
func (svc *HTTPServiceExpr) IsJSONRPC() bool {
	return svc.ServiceExpr.Meta != nil && svc.ServiceExpr.Meta["jsonrpc:service"] != nil
}

// Prepare initializes the error responses.
func (svc *HTTPServiceExpr) Prepare() {
	// Create routes for JSON-RPC endpoints if needed
	if svc.IsJSONRPC() {
		svc.prepareJSONRPCRoutes()
	}

	// Lookup undefined HTTP errors in API.
	for _, err := range svc.ServiceExpr.Errors {
		found := false
		for _, herr := range svc.HTTPErrors {
			if err.Name == herr.Name {
				found = true
				break
			}
		}
		if !found {
			for _, herr := range svc.Root.Errors {
				if herr.Name == err.Name {
					svc.HTTPErrors = append(svc.HTTPErrors, herr.Dup())
				}
			}
		}
	}
	for _, er := range svc.HTTPErrors {
		er.Response.Prepare()
	}
}

// Validate makes sure the service is valid.
func (svc *HTTPServiceExpr) Validate() error {
	verr := new(eval.ValidationErrors)

	// Validate attributes
	svc.validateAttributes(verr)

	// Validate parent service
	svc.validateParent(verr)

	// Validate canonical endpoint
	svc.validateCanonicalEndpoint(verr)

	// Validate errors
	svc.validateErrors(verr)

	// Validate transport compatibility
	svc.validateTransports(verr)
	svc.validateBodyFieldNames(verr)

	return verr
}

// validateAttributes validates service parameters and headers
func (svc *HTTPServiceExpr) validateAttributes(verr *eval.ValidationErrors) {
	if svc.Params != nil {
		verr.Merge(svc.Params.Validate("parameters", svc))
	}
	if svc.Headers != nil {
		verr.Merge(svc.Headers.Validate("headers", svc))
	}
}

// validateParent validates parent service configuration
func (svc *HTTPServiceExpr) validateParent(verr *eval.ValidationErrors) {
	n := svc.ParentName
	if n == "" {
		return
	}

	p := svc.Root.Service(n)
	if p == nil {
		verr.Add(svc, "Parent service %s not found", n)
		return
	}

	if p.CanonicalEndpoint() == nil {
		verr.Add(svc, "Parent service %s has no canonical endpoint", n)
	}
	if p.ParentName == svc.Name() {
		verr.Add(svc, "Parent service %s is also child", n)
	}
}

// validateCanonicalEndpoint validates canonical endpoint configuration
func (svc *HTTPServiceExpr) validateCanonicalEndpoint(verr *eval.ValidationErrors) {
	n := svc.CanonicalEndpointName
	if n != "" && svc.Endpoint(n) == nil {
		verr.Add(svc, "Unknown canonical endpoint %s", n)
	}
}

// validateErrors validates HTTP errors
func (svc *HTTPServiceExpr) validateErrors(verr *eval.ValidationErrors) {
	for _, er := range svc.HTTPErrors {
		verr.Merge(er.Validate())
		if er.Response != nil && er.Response.Parent == svc && er.Response.Body != nil {
			verr.Merge(er.Response.Body.Validate("HTTP error response body", er.Response))
		}
	}
	for _, er := range svc.Root.Errors {
		// This may result in the same error being validated multiple
		// times however service is the top level expression being
		// walked and errors cannot be walked until all expressions have
		// run. Another solution could be to append a new dynamically
		// generated root that the eval engine would process after. Keep
		// things simple for now.
		verr.Merge(er.Validate())
	}
}

// validateTransports validates JSON-RPC route constraints.
func (svc *HTTPServiceExpr) validateTransports(verr *eval.ValidationErrors) {
	if svc.IsJSONRPC() {
		svc.validateJSONRPCRoutes(verr)
	}
}

// Finalize initializes the path and discards temporary mapped identities made
// during validation so endpoint finalization starts with its own declarations.
func (svc *HTTPServiceExpr) Finalize() {
	svc.mappedBodyOrigins = nil
	if len(svc.Paths) == 0 {
		svc.Paths = []string{"/"}
	}
}

// prepareJSONRPCRoutes creates routes for all JSON-RPC endpoints.
// All JSON-RPC methods share the same route.
func (svc *HTTPServiceExpr) prepareJSONRPCRoutes() {
	// Check if service has JSON-RPC endpoints
	hasJSONRPC := false
	for _, e := range svc.HTTPEndpoints {
		if e.IsJSONRPC() {
			hasJSONRPC = true
			break
		}
	}

	if !hasJSONRPC {
		return
	}

	// Determine route from service-level configuration
	var route *RouteExpr

	if svc.JSONRPCRoute != nil {
		// Use explicitly defined JSON-RPC route
		route = svc.JSONRPCRoute
	} else {
		// Create default route
		path := "/"
		if len(svc.Paths) > 0 {
			path = svc.Paths[0]
		}

		route = &RouteExpr{
			Method: "POST",
			Path:   path,
		}
	}

	// Set the same route on all JSON-RPC endpoints
	for _, e := range svc.HTTPEndpoints {
		if e.IsJSONRPC() {
			e.Routes = []*RouteExpr{{
				Method:   route.Method,
				Path:     route.Path,
				Endpoint: e,
			}}
		}
	}
}

// validateJSONRPCRoutes checks that every JSON-RPC route uses POST.
func (svc *HTTPServiceExpr) validateJSONRPCRoutes(verr *eval.ValidationErrors) {
	for _, e := range svc.HTTPEndpoints {
		if e.IsJSONRPC() {
			for _, r := range e.Routes {
				if r.Method != "POST" {
					verr.Add(r, "JSON-RPC endpoint must use POST method, got %q", r.Method)
				}
			}
		}
	}
}
