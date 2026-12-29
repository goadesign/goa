// This file checks that request metadata names cannot clash with the variables,
// packages, and flags that generated gRPC code already uses.
package codegen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestRequestMetadataLocalNamesCompile generates a service, reads every name
// used by its request decoders and payload constructors, then uses those names
// as metadata attributes of the same service. The names come from the generated
// code, so a variable added to a template is covered without changing this test.
//
// The test compiles one module, including the payload builders of the command-line
// client, which name one variable for each metadata value too. Only the Go
// compiler can prove that no declaration is repeated or hidden.
func TestRequestMetadataLocalNamesCompile(t *testing.T) {
	names := generatedNames(t, renderRequestNamesModule(t, nil), "server")
	for _, name := range []string{"ctx", "v", "md", "message", "ok", "err", "err2", "vals", "payload", "i", "rv", "pv", "goa", "goagrpc", "metadata", "namespb", "strconv", "utf8", "shared", "envelope", "body"} {
		require.Contains(t, names, name, "the first service must exercise every template branch")
	}
	compileProtobufDescriptorModule(t, renderRequestNamesModule(t, names))
}

// TestResponseMetadataLocalNamesCompile does the same for response headers and
// trailers, which client response decoders read and pass to result constructors.
func TestResponseMetadataLocalNamesCompile(t *testing.T) {
	names := generatedNames(t, renderResponseNamesModule(t, nil), "client")
	for _, name := range []string{"ctx", "v", "hdr", "trlr", "message", "ok", "err", "err2", "vals", "view", "res", "vres", "result", "i", "rv", "pv", "goa", "goagrpc", "metadata", "namespb", "namesviews", "strconv", "utf8", "shared"} {
		require.Contains(t, names, name, "the first service must exercise every template branch")
	}
	compileProtobufDescriptorModule(t, renderResponseNamesModule(t, names))
}

// TestRequestMetadataFlags checks the flag of each metadata attribute. A renamed
// server variable never changes it. A clash with the request message flag does,
// and the flag that another attribute already has stays in place.
func TestRequestMetadataFlags(t *testing.T) {
	cases := []struct {
		name      string
		metadata  []string
		message   bool
		variables []string
		flags     []string
	}{
		{"renamed variable", []string{"err", "topic"}, true, []string{"err2", "topic"}, []string{"message", "err", "topic"}},
		{"message", []string{"message"}, true, []string{"message2"}, []string{"message", "metadata-message"}},
		{"qualified flag is taken", []string{"message", "metadata_message"}, true, []string{"message2", "metadataMessage"}, []string{"message", "metadata-message2", "metadata-message"}},
		{"no request message", []string{"message"}, false, []string{"message"}, []string{"message"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := expr.RunDSL(t, func() {
				dsl.Service("names", func() {
					dsl.Method("add", func() {
						dsl.Payload(func() {
							for _, name := range c.metadata {
								dsl.Attribute(name, dsl.String)
							}
							if c.message {
								dsl.Field(1, "text", dsl.String)
							}
						})
						dsl.GRPC(func() {
							dsl.Metadata(func() {
								for _, name := range c.metadata {
									dsl.Attribute(name)
								}
							})
						})
					})
				})
			})
			endpoint := CreateGRPCServices(root).Get("names").Endpoint("add")
			variables := make([]string, len(endpoint.Request.Metadata))
			for index, metadata := range endpoint.Request.Metadata {
				variables[index] = metadata.VarName
			}
			data, _ := makeFlags(endpoint, endpoint.Request.CLIArgs, nil)
			flags := make([]string, len(data))
			for index, flag := range data {
				flags[index] = flag.Name
			}
			assert.Equal(t, c.variables, variables)
			assert.Equal(t, c.flags, flags)
		})
	}
}

// TestRequestMetadataConversionErrorKeepsAttributeName checks that a client that
// sends an invalid number is told the attribute name, not the server variable.
func TestRequestMetadataConversionErrorKeepsAttributeName(t *testing.T) {
	root := expr.RunDSL(t, func() {
		dsl.Service("names", func() {
			dsl.Method("add", func() {
				dsl.Payload(func() {
					dsl.Attribute("err", dsl.Int)
					dsl.Attribute("vals", dsl.ArrayOf(dsl.Int))
				})
				dsl.GRPC(func() {
					dsl.Metadata(func() {
						dsl.Attribute("err")
						dsl.Attribute("vals")
					})
				})
			})
		})
	})
	services := CreateGRPCServices(root)
	code := codegen.SectionsCode(t, serverEncodeDecode(root.API.GRPC.Services[0], services).Section("request-decoder"))
	assert.Contains(t, code, `goa.InvalidFieldTypeError("err", err3Raw, "integer")`)
	assert.Contains(t, code, `goa.InvalidFieldTypeError("vals", vals2Raw, "array of integers")`)
}

// renderRequestNamesModule writes a service whose methods together use every
// variable that a request decoder template can declare, and returns its module
// directory. Each method also reads one more metadata value for each extra name.
func renderRequestNamesModule(t *testing.T, extra []string) string {
	t.Helper()
	return renderNamesModule(t, expr.RunDSL(t, func() {
		// Only the payload constructor imports the package of this type.
		shared := dsl.Type("BaseShared", dsl.String, func() {
			dsl.Meta("struct:pkg:path", "shared")
		})
		dsl.Service("names", func() {
			for _, kind := range metadataNameKinds() {
				for _, request := range []string{"message", "metadata", "stream"} {
					dsl.Method(kind.name+"_"+request, func() {
						attributes := append([]string{"base_value"}, extra...)
						dsl.Payload(func() {
							for _, name := range attributes {
								dsl.Attribute(name, kind.dataType, kind.validation)
							}
							dsl.Attribute("base_shared", shared)
							if kind.required {
								dsl.Required(attributes...)
							}
							if request != "metadata" {
								dsl.Field(1, "base_text", dsl.String, func() {
									dsl.MinLength(1)
								})
							}
						})
						if request == "stream" {
							dsl.StreamingPayload(dsl.String)
							dsl.Meta("grpc:stream:compat", "v1")
						}
						dsl.GRPC(func() {
							dsl.Metadata(func() {
								for _, name := range attributes {
									dsl.Attribute(name)
								}
								dsl.Attribute("base_shared")
							})
						})
					})
				}
			}
		})
	}))
}

// renderResponseNamesModule writes a service whose methods together use every
// variable that a response decoder template can declare, and returns its module
// directory. Each method also returns one more header or trailer for each extra
// name.
func renderResponseNamesModule(t *testing.T, extra []string) string {
	t.Helper()
	attribute := func(name string) {
		dsl.Attribute(name)
	}
	each := func(names []string, declare func(string)) func() {
		return func() {
			for _, name := range names {
				declare(name)
			}
		}
	}
	return renderNamesModule(t, expr.RunDSL(t, func() {
		type method struct {
			name              string
			result            any
			headers, trailers []string
		}
		var methods []method
		shared := dsl.Type("BaseShared", dsl.String, func() {
			dsl.Meta("struct:pkg:path", "shared")
		})
		text := func() {
			dsl.Field(1, "base_text", dsl.String, func() {
				dsl.MinLength(1)
			})
		}
		for _, kind := range metadataNameKinds() {
			names := append([]string{"base_value"}, extra...)
			values := each(names, func(name string) {
				dsl.Attribute(name, kind.dataType, kind.validation)
				if kind.required {
					dsl.Required(name)
				}
			})
			all := append([]string{"base_shared"}, names...)
			methods = append(methods,
				method{name: kind.name + "_header", headers: all, result: func() {
					values()
					text()
					dsl.Attribute("base_shared", shared)
				}},
				method{name: kind.name + "_trailer", trailers: all, result: func() {
					values()
					dsl.Attribute("base_shared", shared)
				}},
			)
			if kind.required {
				continue // Views do not support required headers.
			}
			// Headers and trailers are variables of the same function. Splitting
			// the sorted names checks that neighbors such as err and err2 do not
			// clash when one is a header and the other is a trailer.
			viewed := method{name: kind.name + "_viewed"}
			for index, name := range names {
				if index%2 == 0 {
					viewed.headers = append(viewed.headers, name)
				} else {
					viewed.trailers = append(viewed.trailers, name)
				}
			}
			viewed.result = dsl.ResultType("application/vnd.names."+kind.name, func() {
				dsl.Attributes(func() {
					values()
					text()
				})
				dsl.View("default", each(append([]string{"base_text"}, names...), attribute))
				dsl.View("tiny", each(names, attribute))
			})
			methods = append(methods, viewed)
		}
		dsl.Service("names", func() {
			for _, method := range methods {
				dsl.Method(method.name, func() {
					dsl.Result(method.result)
					dsl.GRPC(func() {
						dsl.Response(dsl.CodeOK, func() {
							if len(method.headers) > 0 {
								dsl.Headers(each(method.headers, attribute))
							}
							if len(method.trailers) > 0 {
								dsl.Trailers(each(method.trailers, attribute))
							}
						})
					})
				})
			}
		})
	}))
}

// metadataNameKind describes one way that generated code reads a metadata value.
type metadataNameKind struct {
	name       string
	dataType   any
	validation func()
	required   bool
}

// metadataNameKinds returns the kinds that together select every branch of the
// templates that read a metadata value.
func metadataNameKinds() []metadataNameKind {
	notEmpty := func() {
		dsl.MinLength(1)
	}
	positive := func() {
		dsl.Minimum(1)
	}
	return []metadataNameKind{
		{"text", dsl.String, notEmpty, true},
		{"optional_text", dsl.String, notEmpty, false},
		{"number", dsl.Int, positive, true},
		{"optional_number", dsl.Int, positive, false},
		{"numbers", dsl.ArrayOf(dsl.Int), notEmpty, true},
		{"texts", dsl.ArrayOf(dsl.String), notEmpty, false},
	}
}

// renderNamesModule writes every file generated for the only service of root and
// returns the module directory.
func renderNamesModule(t *testing.T, root *expr.RootExpr) string {
	t.Helper()
	generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
	plans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlans[0].Link())
	require.NoError(t, plans[0].Link())
	directory := renderProtobufMethodServer(t, plans[0], servicePlans)
	for _, file := range plans[0].ClientCLIFiles() {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	return directory
}

// generatedNames returns the sorted names that a design attribute can produce and
// that the decoders and constructors of the given side, client or server, use for
// a variable, parameter, or package.
func generatedNames(t *testing.T, directory, side string) []string {
	t.Helper()
	names := make(map[string]struct{})
	for _, file := range []string{"encode_decode.go", "types.go"} {
		path := filepath.Join(directory, codegen.Gendir, "grpc", "names", side, file)
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		require.NoError(t, err)
		ast.Inspect(parsed, func(node ast.Node) bool {
			identifier, ok := node.(*ast.Ident)
			// The first service already has the attributes that start with base.
			if ok && !strings.HasPrefix(identifier.Name, "base") && codegen.Goify(identifier.Name, false) == identifier.Name {
				names[identifier.Name] = struct{}{}
			}
			return true
		})
	}
	return slices.Sorted(maps.Keys(names))
}
