// This file chooses the names of variables that hold request metadata, response
// headers, and response trailers inside generated gRPC functions. Goa selects
// every name before it renders validation code, constructor arguments, or
// templates, so each use reads the same final name.
package codegen

import (
	"slices"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/cliflag"
	"goa.design/goa/v3/internal/localname"
)

// requestMessageVar names the variable that holds the protobuf request in
// server request decoders, payload constructors, and command-line builders. The
// command-line flag that carries the request has the same name.
const requestMessageVar = "message"

// requestMetadataScope returns a scope holding the names that metadata
// variables must avoid in a server request decoder. The payload constructor
// called by the decoder takes the same variables as parameters, so the scope
// covers both functions. The decoder's import plan also lists every package
// that the constructor uses. hasMessage reports whether both functions receive
// a protobuf request.
func (d *ServicesData) requestMetadataScope(sd *ServiceData, metadata *expr.MappedAttributeExpr, hasMessage bool) *codegen.NameScope {
	reserved := requestMetadataLocals(d.metadataPlans[metadata], hasMessage)
	return localname.Scope(append(reserved, d.importNames(sd, "server/encode_decode.go")...)...)
}

// requestMetadataLocals returns the variables that the templates of a server
// request decoder and its payload constructor declare next to the metadata
// variables. A variable declared in an inner block is listed only when that
// block also uses a metadata variable. Names used only by some designs are
// listed only for those designs so that other generated code keeps its names.
// TestRequestMetadataLocalNamesCompile reads the generated functions and fails
// if a template declares a variable that is missing here.
func requestMetadataLocals(metadata []*grpcMetadataPlan, hasMessage bool) []string {
	locals := append([]string{"ctx", "v", "md", "err", "vals", "payload"}, metadataConversionLocals(metadata)...)
	if hasMessage {
		locals = append(locals, requestMessageVar, "ok")
	}
	return locals
}

// responseMetadataScope returns a scope holding the names that header and
// trailer variables must avoid in a client response decoder. The result
// constructor called by the decoder takes the same variables as parameters, so
// the scope covers both functions, and headers and trailers share it. viewed
// reports whether the method returns a result type.
func (d *ServicesData) responseMetadataScope(sd *ServiceData, response *expr.GRPCResponseExpr, viewed bool) *codegen.NameScope {
	metadata := slices.Concat(d.metadataPlans[response.Headers], d.metadataPlans[response.Trailers])
	reserved := responseMetadataLocals(metadata, viewed)
	return localname.Scope(append(reserved, d.importNames(sd, "client/encode_decode.go")...)...)
}

// responseMetadataLocals returns the variables that the templates of a client
// response decoder and its result constructor declare next to the header and
// trailer variables. It follows the same rules as requestMetadataLocals, and
// TestResponseMetadataLocalNamesCompile checks it the same way.
func responseMetadataLocals(metadata []*grpcMetadataPlan, viewed bool) []string {
	locals := append([]string{"ctx", "v", "hdr", "trlr", "err", "vals", "message", "ok", "res", "result"}, metadataConversionLocals(metadata)...)
	if viewed {
		locals = append(locals, "view", "vres")
	}
	return locals
}

// metadataConversionLocals returns the variables declared by the templates that
// convert metadata text to the types of the given fields.
func metadataConversionLocals(metadata []*grpcMetadataPlan) []string {
	var locals []string
	for _, field := range metadata {
		switch {
		case expr.IsArray(field.wire.Type):
			locals = append(locals, "i", "rv", "err2")
		case field.wire.Type.Kind() != expr.StringKind:
			locals = append(locals, "err2", "pv")
		}
	}
	return locals
}

// metadataCLIArgs returns the command-line arguments that carry request
// metadata. Each flag has the attribute name, except that a flag that would
// replace the request message flag is qualified as metadata. hasMessage reports
// whether the command has a request message flag.
func metadataCLIArgs(metadata []*MetadataData, hasMessage bool) []*InitArgData {
	var automatic []string
	if hasMessage {
		automatic = append(automatic, requestMessageVar)
	}
	arguments := make([]cliflag.Argument, len(metadata))
	for index, data := range metadata {
		arguments[index] = cliflag.Argument{Source: "metadata", Name: data.DisplayName}
	}
	args := argsFromMetadata(metadata)
	for index, name := range cliflag.Names(arguments, automatic...) {
		args[index].Name = name
		args[index].Ref = name
	}
	return args
}
