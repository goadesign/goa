package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
)

func TestRejectInvalidGRPCMapKeys(t *testing.T) {
	tests := []struct {
		name   string
		method func()
		grpc   func()
		path   string
		key    string
	}{
		{
			name: "request bytes alias inside an array",
			method: func() {
				dsl.Payload(dsl.ArrayOf(dsl.MapOf("RawKey", dsl.String), func() {
					dsl.MinLength(1)
				}))
			},
			path: "request[]",
			key:  "RawKey",
		},
		{
			name: "request array key",
			method: func() {
				dsl.Payload(dsl.MapOf(dsl.ArrayOf(dsl.String), dsl.String))
			},
			path: "request",
			key:  "array",
		},
		{
			name: "request any key",
			method: func() {
				dsl.Payload(dsl.MapOf(dsl.Any, dsl.String, func() {
					dsl.Key(func() { dsl.Example(map[string]any{"name": "example"}) })
				}))
			},
			path: "request",
			key:  "any",
		},
		{
			name: "response empty key",
			method: func() {
				dsl.Result(dsl.MapOf(dsl.Empty, dsl.String))
			},
			path: "response",
			key:  "object",
		},
		{
			name: "streaming request overridden float key",
			method: func() {
				dsl.StreamingPayload(dsl.MapOf(dsl.Float64, dsl.String, func() {
					dsl.Key(func() { dsl.Meta("struct:field:proto", "int64") })
				}))
			},
			path: "streaming request",
			key:  "float64",
		},
		{
			name: "streaming response invalid overridden key",
			method: func() {
				dsl.StreamingResult(dsl.MapOf(dsl.String, dsl.String, func() {
					dsl.Key(func() { dsl.Meta("struct:field:proto", "bytes") })
				}))
			},
			path: "streaming response",
			key:  "bytes",
		},
		{
			name: "inherited nested custom error field",
			method: func() {
				dsl.Error("bad", "Fault")
			},
			grpc: func() { dsl.Response("bad", dsl.CodeInvalidArgument) },
			path: `error "bad".details[].byKey`,
			key:  "NamedObject",
		},
		{
			name: "mapped use of a generated declaration",
			method: func() {
				dsl.Payload(func() {
					dsl.Field(1, "mapped", "Detail", func() {
						dsl.Meta("struct:field:proto", "google.protobuf.Struct", "google/protobuf/struct.proto",
							"Struct", "google.golang.org/protobuf/types/known/structpb")
					})
				})
			},
			path: "request.mapped.byKey",
			key:  "NamedObject",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := codegen.RunDSL(t, func() {
				dsl.Type("RawKey", dsl.Bytes)
				named := dsl.Type("NamedObject", func() {
					dsl.Field(1, "name", dsl.String)
				})
				base := dsl.Type("Base", func() {
					dsl.Field(1, "byKey", dsl.MapOf(named, dsl.String))
				})
				detail := dsl.Type("Detail", func() { dsl.Extend(base) })
				dsl.Type("Fault", func() {
					dsl.Field(1, "details", dsl.ArrayOf(detail))
				})
				dsl.Service("maps", func() {
					dsl.Method("check", func() {
						test.method()
						dsl.GRPC(func() {
							if test.grpc != nil {
								test.grpc()
							}
						})
					})
				})
			})
			var err error
			require.NotPanics(t, func() {
				_, err = Transport("generated.local/gen", []eval.Root{root})
			})
			require.ErrorContains(t, err, `service "maps" method "check"`)
			require.ErrorContains(t, err, test.path)
			require.ErrorContains(t, err, test.key)
		})
	}
}

func TestGenerateValidGRPCMapKeys(t *testing.T) {
	codegen.RunDSL(t, func() {
		signed := dsl.Type("Signed", dsl.Int64)
		unsigned := dsl.Type("Unsigned", dsl.UInt64)
		recursive := dsl.Type("Recursive", func() {
			dsl.Field(1, "next", "Recursive")
			dsl.Field(2, "signed", dsl.MapOf(signed, dsl.String, func() {
				dsl.Key(func() { dsl.Meta("struct:field:proto", "sfixed64") })
			}))
			dsl.Field(3, "unsigned", dsl.MapOf(unsigned, dsl.String, func() {
				dsl.Key(func() { dsl.Meta("struct:field:proto", "fixed64") })
			}))
			dsl.Field(4, "boolean", dsl.MapOf(dsl.Boolean, dsl.String))
			dsl.Field(5, "text", dsl.MapOf(dsl.String, dsl.String))
		})
		dsl.Service("maps", func() {
			dsl.Method("check", func() {
				dsl.Payload(recursive)
				dsl.Result(recursive)
				dsl.GRPC(func() {})
			})
		})
	})
	moduleDir := filepath.Join(t.TempDir(), codegen.Gendir)
	writeGeneratedModule(t, moduleDir, "generated.local/gen")
	_, err := Generate(filepath.Dir(moduleDir), "gen", false)
	require.NoError(t, err)
	files, err := filepath.Glob(filepath.Join(moduleDir, "grpc", "maps", "pb", "*.proto"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	source, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.Contains(t, string(source), "map<sfixed64, string> signed")
	require.Contains(t, string(source), "map<fixed64, string> unsigned")
	require.Contains(t, string(source), "map<bool, string> boolean")
	require.Contains(t, string(source), "map<string, string> text")
	runGeneratedTests(t, moduleDir)
}
