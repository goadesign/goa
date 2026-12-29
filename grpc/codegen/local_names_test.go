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
	names := generatedServerNames(t, renderMetadataNamesModule(t, nil))
	for _, name := range []string{"ctx", "v", "md", "message", "ok", "err", "err2", "vals", "payload", "i", "rv", "pv", "goa", "goagrpc", "metadata", "namespb", "strconv", "utf8", "shared", "envelope", "body"} {
		require.Contains(t, names, name, "the first service must exercise every template branch")
	}
	compileProtobufDescriptorModule(t, renderMetadataNamesModule(t, names))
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

// renderMetadataNamesModule writes a service whose methods together use every
// variable that a request decoder template can declare, and returns its module
// directory. Each method also reads one more metadata value for each extra name.
func renderMetadataNamesModule(t *testing.T, extra []string) string {
	t.Helper()
	root := expr.RunDSL(t, func() {
		// Only the payload constructor imports the package of this type.
		shared := dsl.Type("BaseShared", dsl.String, func() {
			dsl.Meta("struct:pkg:path", "shared")
		})
		notEmpty := func() {
			dsl.MinLength(1)
		}
		positive := func() {
			dsl.Minimum(1)
		}
		dsl.Service("names", func() {
			for _, kind := range []struct {
				name       string
				dataType   any
				validation func()
				required   bool
			}{
				{"text", dsl.String, notEmpty, true},
				{"optional_text", dsl.String, notEmpty, false},
				{"number", dsl.Int, positive, true},
				{"optional_number", dsl.Int, positive, false},
				{"numbers", dsl.ArrayOf(dsl.Int), notEmpty, true},
				{"texts", dsl.ArrayOf(dsl.String), notEmpty, false},
			} {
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
								dsl.Field(1, "base_text", dsl.String, notEmpty)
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
	})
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

// generatedServerNames returns the sorted names that a design attribute can
// produce and that the request decoders and payload constructors in directory
// use for a variable, parameter, or package.
func generatedServerNames(t *testing.T, directory string) []string {
	t.Helper()
	names := make(map[string]struct{})
	for _, file := range []string{"encode_decode.go", "types.go"} {
		path := filepath.Join(directory, codegen.Gendir, "grpc", "names", "server", file)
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
