// This file chooses the names of variables declared inside generated HTTP
// functions. Goa selects every name before it renders validation code,
// constructor arguments, or templates, so each use reads the same final name.
package codegen

import (
	"fmt"
	"path"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/cliflag"
	"goa.design/goa/v3/internal/localname"
)

type (
	// localNameUse describes one generated function that declares a design
	// variable.
	localNameUse struct {
		// scope holds the names already declared or imported in the function.
		scope *codegen.NameScope
		// temporaries lists the formats of the extra variables the function
		// derives from the design variable, for example "%sRaw".
		temporaries []string
	}

	// elementKey identifies one attribute read from a part of an HTTP message.
	elementKey struct {
		kind httpElementKind
		name string
	}

	// elementNamer returns the variable that holds an HTTP element.
	elementNamer func(kind httpElementKind, name string) string

	// cliArgument is a client payload constructor argument whose flag is named
	// after a payload attribute.
	cliArgument struct {
		// source is the prefix that qualifies the flag when it collides, for
		// example "query".
		source string
		arg    *InitArgData
	}

	// requestNames holds the variables shared by a server request decoder and
	// the payload constructor it calls.
	requestNames struct {
		// elements names the path, query, header, and cookie variables.
		elements map[elementKey]string
		// requestID names the variable that holds the JSON-RPC request ID.
		requestID string
		// constructor holds the names used by the payload constructor.
		constructor *codegen.NameScope
	}
)

// uniqueLocalName returns name, or name followed by the first number that makes
// it available, and reserves it in every function that uses it. A name is
// available only when the temporaries derived from it are available too.
func uniqueLocalName(name string, uses ...localNameUse) string {
	candidate := name
	for number := 2; !localNameAvailable(candidate, uses); number++ {
		candidate = fmt.Sprintf("%s%d", name, number)
	}
	for _, use := range uses {
		use.scope.Unique(candidate)
		for _, format := range use.temporaries {
			use.scope.Unique(fmt.Sprintf(format, candidate))
		}
	}
	return candidate
}

// localNameAvailable reports whether every function can declare name and the
// temporaries derived from it.
func localNameAvailable(name string, uses []localNameUse) bool {
	for _, use := range uses {
		if use.scope.PeekUnique(name) != name {
			return false
		}
		for _, format := range use.temporaries {
			temporary := fmt.Sprintf(format, name)
			if use.scope.PeekUnique(temporary) != temporary {
				return false
			}
		}
	}
	return true
}

// scopedElementNames names elements with a scope shared by the service.
func scopedElementNames(scope *codegen.NameScope) elementNamer {
	return func(_ httpElementKind, name string) string {
		return scope.Name(codegen.Goify(name, false))
	}
}

// responseElementNames keeps the header and cookie variables in one response
// clear of the imports used by its decoder, constructor, and stream readers.
func (sds *ServicesData) responseElementNames(sd *ServiceData, scope *codegen.NameScope, streamFiles ...string) elementNamer {
	imports := sds.importNames(sd, "client/encode_decode.go")
	imports = append(imports, sds.importNames(sd, "client/types.go")...)
	for _, file := range streamFiles {
		imports = append(imports, sds.importNames(sd, file)...)
	}
	use := localNameUse{scope: localname.Scope(imports...), temporaries: []string{"%sRaw"}}
	base := scopedElementNames(scope)
	return func(kind httpElementKind, name string) string {
		return uniqueLocalName(base(kind, name), use)
	}
}

// planCLIArgumentNames renames the authored arguments whose flags would replace
// an automatic flag.
func planCLIArgumentNames(authored []cliArgument, automatic []string) {
	arguments := make([]cliflag.Argument, len(authored))
	for index, argument := range authored {
		arguments[index] = cliflag.Argument{Source: argument.source, Name: argument.arg.VarName}
	}
	for index, name := range cliflag.Names(arguments, automatic...) {
		if arg := authored[index].arg; arg.VarName != name {
			arg.VarName = name
			arg.Ref = name
		}
	}
}

// functionScope returns a scope that holds the packages imported by the given
// generated files, the names Goa reserves in every HTTP function, and locals.
// Each file is relative to the service directory, for example
// "server/types.go".
func (sds *ServicesData) functionScope(sd *ServiceData, files []string, locals ...string) *codegen.NameScope {
	reserved := append([]string{"c", "v", "websocket", sd.Service.PkgName}, locals...)
	for _, file := range files {
		reserved = append(reserved, sds.importNames(sd, file)...)
	}
	return localname.Scope(reserved...)
}

// importNames returns the names of the packages imported by one generated file.
// The file is relative to the service directory, for example "client/cli.go".
func (sds *ServicesData) importNames(sd *ServiceData, file string) []string {
	directory := path.Join(sds.dir(), sd.Service.PathName, file)
	imports, ok := sds.fileImports[path.Join(codegen.Gendir, directory)]
	if !ok {
		panic(fmt.Sprintf("generated file %q has no planned imports", directory)) // bug
	}
	output := sds.generation.Package(path.Join(sds.GenPkg(), path.Dir(directory)))
	names := make([]string, len(imports))
	for index, spec := range imports {
		names[index] = output.ImportName(spec.Path)
	}
	return names
}

// pathNames returns the parameter names of the server and client helpers that
// build one route path. Both helpers are rendered from the same data.
func (sds *ServicesData) pathNames(sd *ServiceData, parameters *expr.Object, names []string) []string {
	scope := sds.functionScope(sd, []string{"server/paths.go", "client/paths.go"})
	result := make([]string, len(names))
	for index, name := range names {
		use := localNameUse{scope: scope}
		if expr.IsArray(parameters.Attribute(name).Type) {
			use.temporaries = []string{"%sSlice"}
		}
		result[index] = uniqueLocalName(codegen.Goify(name, false), use)
	}
	return result
}

// requestNames chooses the variables declared by the server request decoder of
// e. The payload constructor takes the same variables as parameters, so each
// name must be available in both functions.
func (sds *ServicesData) requestNames(e *expr.HTTPEndpointExpr, sd *ServiceData, hasBody bool) *requestNames {
	decoder := sds.functionScope(sd, []string{"server/encode_decode.go"}, requestDecoderLocals(e, hasBody)...)
	constructor := sds.functionScope(sd, []string{"server/types.go"}, payloadConstructorLocals(e, hasBody)...)
	names := &requestNames{
		elements:    make(map[elementKey]string),
		constructor: constructor,
	}
	add := func(kind httpElementKind, name string, attribute *expr.AttributeExpr) {
		names.elements[elementKey{kind: kind, name: name}] = uniqueLocalName(
			codegen.Goify(name, false),
			localNameUse{scope: decoder, temporaries: elementTemporaries(kind, attribute)},
			localNameUse{scope: constructor, temporaries: []string{"tmp%s"}},
		)
	}
	walkRequestElements(e, add)
	if policy := jsonRPCRequestIDPolicyFor(e); policy != nil && policy.attribute != nil {
		names.requestID = uniqueLocalName("requestID",
			localNameUse{scope: decoder},
			localNameUse{scope: constructor},
		)
	}
	return names
}

// element returns the variable that holds one request element.
func (n *requestNames) element(kind httpElementKind, name string) string {
	variable, ok := n.elements[elementKey{kind: kind, name: name}]
	if !ok {
		panic(fmt.Sprintf("%s element %q has no variable name", kind, name)) // bug
	}
	return variable
}

// credential returns the constructor parameter that receives one basic
// authentication credential. The decoder reads credentials into fixed
// variables, so the name must be available only in the constructor.
func (n *requestNames) credential(name string) string {
	return uniqueLocalName(codegen.Goify(name, false), localNameUse{scope: n.constructor})
}

// walkRequestElements calls add for each request value in the order the
// decoder declares it. A query map that holds the whole payload is called
// "query".
func walkRequestElements(e *expr.HTTPEndpointExpr, add func(httpElementKind, string, *expr.AttributeExpr)) {
	walk := func(kind httpElementKind, mapped *expr.MappedAttributeExpr) {
		// The callback never returns an error.
		codegen.WalkMappedAttr(mapped, func(name, _ string, _ bool, attribute *expr.AttributeExpr) error { // nolint: errcheck
			add(kind, name, attribute)
			return nil
		})
	}
	walk(pathElement, e.PathParams())
	walk(queryElement, e.QueryParams())
	walk(queryElement, mapQueryParams(e))
	walk(headerElement, e.Headers)
	walk(cookieElement, e.Cookies)
}

// mapQueryParams returns the map that MapParams reads from the whole query
// string, in the form used for every other query parameter. The result is empty
// when the endpoint does not use MapParams. A map that is the whole payload is
// always required.
func mapQueryParams(e *expr.HTTPEndpointExpr) *expr.MappedAttributeExpr {
	if e.MapQueryParams == nil {
		return expr.NewEmptyMappedAttributeExpr()
	}
	payload := e.MethodExpr.Payload
	name, attribute, required := "query", payload, true
	if *e.MapQueryParams != "" {
		name = *e.MapQueryParams
		attribute = payload.Find(name)
		required = payload.IsRequired(name)
	}
	params := &expr.AttributeExpr{Type: &expr.Object{{Name: name, Attribute: attribute}}}
	if required {
		params.Validation = &expr.ValidationExpr{Required: []string{name}}
	}
	return expr.NewShallowMappedAttributeExpr(params)
}

// wholePayloadParam returns the path or query parameter that carries an entire
// array or map payload, with the Go type used by the request decoder. It
// returns nil when the endpoint has no such parameter.
func wholePayloadParam(e *expr.HTTPEndpointExpr) *expr.AttributeExpr {
	for _, params := range []*expr.MappedAttributeExpr{e.Params, mapQueryParams(e)} {
		if fields := *expr.AsObject(params.Type); len(fields) > 0 {
			return WireAttribute(fields[0].Attribute)
		}
	}
	return nil
}

// elementTemporaries returns the formats of the variables that the request
// decoder derives from one element. Temporaries declared in a block that uses
// no other element, such as "%sRawSlice", cannot clash and are not listed.
func elementTemporaries(kind httpElementKind, attribute *expr.AttributeExpr) []string {
	temporaries := []string{"%sRaw"}
	if kind == headerElement && preservesEmptyHeader(attribute) {
		temporaries = append(temporaries, "%sValues", "%sPresent")
	}
	return temporaries
}

// preservesEmptyHeader reports whether an empty header value differs from a
// missing header.
func preservesEmptyHeader(attribute *expr.AttributeExpr) bool {
	_, ok := attribute.Meta["sse:last-event-id"]
	return ok
}

// requestDecoderLocals returns the variables that the templates of a server
// request decoder declare for e. A variable declared in an inner block is
// listed only when that block also uses a design variable. Names used only by
// some designs are listed only for those designs so that other generated code
// keeps its names.
// TestHTTPRequestLocalNamesCompile reads the generated functions and fails if a
// template declares a variable that is missing here.
func requestDecoderLocals(e *expr.HTTPEndpointExpr, hasBody bool) []string {
	locals := []string{"mux", "r", "payload", "err"}
	if hasBody {
		locals = append(locals, "body", "formBytes", "readErr")
	}
	if e.IsJSONRPC() {
		locals = append(locals, "req", "param", "paramErr", "decodedID", "decodeErr")
	}
	if !e.PathParams().IsEmpty() {
		locals = append(locals, "params")
	}
	queries := 0
	walkRequestElements(e, func(kind httpElementKind, _ string, attribute *expr.AttributeExpr) {
		if kind == queryElement {
			queries++
		}
		if kind == headerElement && preservesEmptyHeader(attribute) {
			locals = append(locals, "value")
		}
		switch {
		case expr.IsArray(attribute.Type):
			locals = append(locals, "i", "rv", "err2")
		case expr.IsMap(attribute.Type):
			// Reserving keyRaw and valRaw also keeps design variables from
			// being called key or val, whose temporaries have those names.
			locals = append(locals, "keyRaw", "valRaw", "keya", "keyb", "vala", "valb")
		case needConversion(attribute.Type) || isStringMetaType(WireAttribute(attribute)):
			locals = append(locals, "err2", "pv")
		}
	})
	if queries > 1 {
		locals = append(locals, "qp")
	}
	for _, requirement := range e.Requirements {
		for _, scheme := range requirement.Schemes {
			if scheme.Kind == expr.BasicAuthKind {
				locals = append(locals, "user", "pass", "ok", "userPtr", "passPtr")
			}
		}
	}
	return locals
}

// payloadConstructorLocals returns the variables that the server payload
// constructor for e declares besides its element parameters.
func payloadConstructorLocals(e *expr.HTTPEndpointExpr, hasBody bool) []string {
	if !needInit(e.MethodExpr.Payload.Type) {
		return nil
	}
	locals := []string{"res"}
	if hasBody {
		locals = append(locals, "body")
	}
	return locals
}
