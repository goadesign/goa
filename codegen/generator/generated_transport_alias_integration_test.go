// This file checks that generated files use the exact package names assigned
// before the files are written.
package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

type (
	httpHelperCollisionOrder string
	jsonRPCSharedPackageMode uint8
)

const (
	jsonRPCUnary jsonRPCSharedPackageMode = iota
	jsonRPCSSE
)

// ComparePackageName orders names added by the collision test.
func (o httpHelperCollisionOrder) ComparePackageName(other codegen.PackageNameOrder) int {
	return strings.Compare(string(o), string(other.(httpHelperCollisionOrder)))
}

// TestGeneratedTransportPackagesCompileWithServiceAliasCollisions proves that
// client, server, protobuf, command-line, and service imports still name the
// service they belong to when service names match other imports or CLI locals.
func TestGeneratedTransportPackagesCompileWithServiceAliasCollisions(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		interceptor := dsl.Interceptor("Trace", func() {})
		for _, name := range []string{"Foo", "Fooc", "Foosvr", "Foojssvr"} {
			dsl.Service(name, func() {
				if name == "Foo" {
					dsl.ClientInterceptor(interceptor)
				}
				dsl.Method("Read", func() {
					dsl.Payload(dsl.String)
					dsl.Result(dsl.String)
					dsl.HTTP(func() { dsl.POST("/" + strings.ToLower(name)) })
					dsl.GRPC(func() {})
				})
				dsl.Method("ReadJSON", func() {
					dsl.Payload(dsl.String)
					dsl.Result(dsl.String)
					dsl.JSONRPC(func() {})
				})
			})
		}
		dsl.Service("data", func() {
			dsl.Method("Watch", func() {
				dsl.StreamingResult(dsl.String)
				dsl.HTTP(func() {
					dsl.GET("/data")
					dsl.ServerSentEvents()
				})
				dsl.GRPC(func() {})
			})
		})
	})

	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planExampleData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	transport, err := testTransportFiles(plan)
	require.NoError(t, err)
	files = append(files, transport...)
	exampleFiles, err := assembleExampleFilesForTest(plan)
	require.NoError(t, err)
	files = append(files, exampleFiles...)

	dir := t.TempDir()
	writeGeneratedModule(t, dir, "generated.local")
	for _, file := range files {
		_, err := file.Render(dir)
		require.NoError(t, err)
	}
	runGeneratedTests(t, dir)
}

// TestGeneratedTransportServiceQualifiersAvoidLocals compiles each transport's
// client and server when a service name matches a fixed local in its code.
func TestGeneratedTransportServiceQualifiersAvoidLocals(t *testing.T) {
	cases := []struct {
		transport string
		services  []string
		configure func(string)
	}{
		{"HTTP", []string{"encoder", "body", "ordinary"}, func(name string) {
			dsl.HTTP(func() {
				dsl.POST("/" + name)
			})
		}},
		{"JSON-RPC", []string{"endpoint", "params", "ordinary"}, func(string) {
			dsl.JSONRPC(func() {
				dsl.Param("text")
			})
		}},
		{"gRPC", []string{"message", "md", "ordinary"}, func(string) {
			dsl.GRPC(func() {
				dsl.Metadata(func() {
					dsl.Attribute("text")
				})
			})
		}},
	}
	for _, c := range cases {
		t.Run(c.transport, func(t *testing.T) {
			root := codegen.RunDSL(t, func() {
				for _, name := range c.services {
					dsl.Service(name, func() {
						dsl.Method("Read", func() {
							dsl.Payload(func() {
								dsl.Field(1, "text", dsl.String)
								dsl.Field(2, "other", dsl.String)
							})
							dsl.Result(func() {
								dsl.Field(1, "value", dsl.String)
							})
							c.configure(name)
						})
					})
				}
			})
			plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planServiceData, planTransportData)
			files, err := testServiceFiles(plan)
			require.NoError(t, err)
			transport, err := testTransportFiles(plan)
			require.NoError(t, err)
			dir := t.TempDir()
			writeGeneratedModule(t, dir, "generated.local")
			renderGeneratedFiles(t, dir, append(files, transport...))
			runGeneratedTests(t, dir)
		})
	}
}

// TestGeneratedHTTPExternalParamTypesUseFrozenAliases compiles public path
// helpers, request codecs, and CLI flags using a custom Go type for both parameters.
func TestGeneratedHTTPExternalParamTypesUseFrozenAliases(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		dsl.Service("catalog", func() {
			dsl.Method("Show", func() {
				dsl.Payload(func() {
					for _, name := range []string{"rawPath", "filter"} {
						dsl.Attribute(name, dsl.String, func() {
							dsl.Meta("struct:field:type", "data.ID", "generated.local/data")
						})
					}
					dsl.Required("rawPath")
				})
				dsl.HTTP(func() {
					dsl.GET("/items/{id}")
					dsl.Param("rawPath:id")
					dsl.Param("filter")
					dsl.Response(dsl.StatusNoContent)
				})
			})
		})
	})
	// Force the two transport packages to select different aliases.
	reserve := func(plan *Plan) error {
		pkg, err := plan.Generation().ClaimPackage("generated.local/gen/http/catalog/server")
		if err != nil {
			return err
		}
		return pkg.ReserveImportLocals("data2")
	}
	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planServiceData, reserve, planTransportData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	transport, err := testTransportFiles(plan)
	require.NoError(t, err)
	dir := t.TempDir()
	writeGeneratedModule(t, dir, "generated.local")
	data := filepath.Join(dir, "data")
	require.NoError(t, os.Mkdir(data, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(data, "id.go"), []byte(`package data

type ID string

func (id *ID) UnmarshalText(text []byte) error {
	*id = ID(text)
	return nil
}

func (id ID) MarshalText() ([]byte, error) {
	return []byte(id), nil
}
`), 0o600))
	renderGeneratedFiles(t, dir, append(files, transport...))
	runGeneratedTests(t, dir)
}

// TestGeneratedTransformQualifiersAvoidLocals compiles transport conversions
// that reference a service package from a union branch or streaming payload.
func TestGeneratedTransformQualifiersAvoidLocals(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		dsl.Service("actual", func() {
			dsl.Method("Convert", func() {
				dsl.Payload(func() {
					dsl.OneOf("choice", func() {
						dsl.Field(1, "text", dsl.String)
						dsl.Field(2, "number", dsl.Int)
					})
					dsl.Required("choice")
				})
				dsl.HTTP(func() {
					dsl.POST("/convert")
					dsl.Response(dsl.StatusNoContent)
				})
			})
		})
		token := dsl.Type("Token", dsl.String)
		dsl.Service("spayload", func() {
			dsl.Method("Convert", func() {
				dsl.StreamingPayload(func() {
					dsl.Field(1, "token", token)
				})
				dsl.StreamingResult(dsl.String)
				dsl.GRPC(func() {})
			})
		})
	})
	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planServiceData, planTransportData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	transport, err := testTransportFiles(plan)
	require.NoError(t, err)
	dir := t.TempDir()
	writeGeneratedModule(t, dir, "generated.local")
	renderGeneratedFiles(t, dir, append(files, transport...))
	runGeneratedTests(t, dir)
}

// TestGeneratedStreamingAndRawServiceQualifiersAvoidLocals compiles
// generated handlers and viewed clients with colliding service names.
func TestGeneratedStreamingAndRawServiceQualifiersAvoidLocals(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		for _, name := range []string{"endpoint", "upgrader", "configurer", "cancel"} {
			dsl.Service(name, func() {
				dsl.Method("Socket", func() {
					dsl.StreamingPayload(dsl.String)
					dsl.StreamingResult(dsl.String)
					dsl.HTTP(func() {
						dsl.GET("/" + name + "/socket")
					})
				})
				if name == "endpoint" {
					dsl.Method("Events", func() {
						dsl.StreamingResult(dsl.String)
						dsl.HTTP(func() {
							dsl.GET("/" + name + "/events")
							dsl.ServerSentEvents()
						})
					})
					dsl.Method("Raw", func() {
						dsl.HTTP(func() {
							dsl.POST("/" + name + "/raw")
							dsl.SkipRequestBodyEncodeDecode()
						})
					})
				}
			})
		}
		result := dsl.ResultType("application/vnd.qualifier", func() {
			dsl.Attributes(func() {
				dsl.Field(1, "value", dsl.String)
				dsl.Field(2, "label", dsl.String)
			})
			dsl.View("default", func() {
				dsl.Attribute("value")
				dsl.Attribute("label")
			})
			dsl.View("tiny", func() {
				dsl.Attribute("value")
			})
		})
		for _, name := range []string{"viewed", "projected"} {
			dsl.Service(name, func() {
				dsl.Method("Events", func() {
					dsl.StreamingResult(result)
					dsl.HTTP(func() {
						dsl.GET("/" + name + "/events")
						dsl.ServerSentEvents()
					})
				})
				if name == "viewed" {
					dsl.Method("Notifications", func() {
						dsl.StreamingResult(result)
						dsl.JSONRPC(func() {
							dsl.ServerSentEvents(func() {})
						})
					})
				}
			})
		}
		dsl.Service("data", func() {
			dsl.Method("Upload", func() {
				dsl.Payload(func() {
					dsl.Attribute("contentType", dsl.String)
				})
				dsl.HTTP(func() {
					dsl.POST("/data/upload")
					dsl.Header("contentType:Content-Type")
					dsl.SkipRequestBodyEncodeDecode()
					dsl.SkipResponseBodyEncodeDecode()
					dsl.Response(dsl.StatusOK)
				})
			})
		})
		dsl.Service("proj", func() {
			dsl.Method("Watch", func() {
				dsl.StreamingResult(result)
				dsl.GRPC(func() {
					dsl.Response(dsl.CodeOK)
				})
			})
		})
	})
	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planServiceData, planTransportData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	transport, err := testTransportFiles(plan)
	require.NoError(t, err)
	dir := t.TempDir()
	writeGeneratedModule(t, dir, "generated.local")
	renderGeneratedFiles(t, dir, append(files, transport...))
	runGeneratedTests(t, dir)
}

// TestGeneratedCLICompilesWhenImportsMatchLocalNames verifies that endpoint
// parsers keep using package imports when a generated local prefers the same name.
func TestGeneratedCLICompilesWhenImportsMatchLocalNames(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		trace := dsl.Interceptor("Trace", func() {})
		message := dsl.Type("Message", func() {
			dsl.Field(1, "value", dsl.String)
		})
		dsl.Service("C", func() {
			dsl.Method("Read", func() {
				dsl.Payload(message)
				dsl.StreamingResult(message)
				dsl.GRPC(func() {})
			})
		})
		dsl.Service("Data", func() {
			dsl.ClientInterceptor(trace)
			dsl.Method("Read", func() {
				dsl.HTTP(func() { dsl.GET("/data") })
			})
		})
	})

	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planServiceData, planTransportData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	transportFiles, err := testTransportFiles(plan)
	require.NoError(t, err)
	files = append(files, transportFiles...)

	directory := t.TempDir()
	writeGeneratedModule(t, directory, "generated.local")
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	runGeneratedTests(t, directory)
}

// TestGRPCOnlyExamplesCompile checks that a server with no HTTP service does
// not refer to an HTTP command-line flag.
func TestGRPCOnlyExamplesCompile(t *testing.T) {
	root := codegen.RunDSL(t, func() {
		dsl.Service("Echo", func() {
			dsl.Method("Read", func() {
				dsl.Payload(dsl.String)
				dsl.Result(dsl.String)
				dsl.GRPC(func() {})
			})
		})
	})
	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planExampleData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	transportFiles, err := testTransportFiles(plan)
	require.NoError(t, err)
	files = append(files, transportFiles...)
	exampleFiles, err := assembleExampleFilesForTest(plan)
	require.NoError(t, err)
	files = append(files, exampleFiles...)

	dir := t.TempDir()
	writeGeneratedModule(t, dir, "generated.local")
	for _, file := range files {
		_, err := file.Render(dir)
		require.NoError(t, err)
	}
	runGeneratedTests(t, dir)
}

// TestGeneratedHTTPHelpersCompileWithPackageNameCollisions checks that file and
// mixed-result stream helpers use their chosen names in definitions and calls.
func TestGeneratedHTTPHelpersCompileWithPackageNameCollisions(t *testing.T) {
	root := httpHelperCollisionRoot(t, "Foo Bar", "First")
	reserve := func(plan *Plan) error {
		pkg, err := plan.Generation().ClaimPackage("generated.local/gen/http/foo_bar/server")
		if err != nil {
			return err
		}
		declarations := []*codegen.NameDeclaration{
			codegen.NewPreferredName(codegen.NameType, "appendFS", codegen.UnexportedName, httpHelperCollisionOrder("append-fs")),
			codegen.NewPreferredName(codegen.NameFunction, "appendPrefix", codegen.UnexportedName, httpHelperCollisionOrder("append-prefix")),
			codegen.NewPreferredName(codegen.NameType, "discardCreateServerStream", codegen.UnexportedName, httpHelperCollisionOrder("discard-stream")),
		}
		for _, declaration := range declarations {
			if err := pkg.DeclareName(declaration); err != nil {
				return err
			}
		}
		return nil
	}
	plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planServiceData, reserve, planTransportData)
	files, err := testServiceFiles(plan)
	require.NoError(t, err)
	protocolFiles, err := testTransportFiles(plan)
	require.NoError(t, err)
	files = append(files, protocolFiles...)
	dir := t.TempDir()
	writeGeneratedModule(t, dir, "generated.local")
	for _, file := range files {
		_, err := file.Render(dir)
		require.NoError(t, err)
	}
	runGeneratedTests(t, dir)
}

// TestGeneratedJSONRPCPackagesCompileAcrossSharedPackageRoots checks that each
// generated client and server uses the names chosen for its own declarations
// when two designs write files into the same Go packages.
func TestGeneratedJSONRPCPackagesCompileAcrossSharedPackageRoots(t *testing.T) {
	tests := []struct {
		name string
		mode jsonRPCSharedPackageMode
	}{
		{name: "ordinary", mode: jsonRPCUnary},
		{name: "server sent events", mode: jsonRPCSSE},
	}
	rootDir := t.TempDir()
	writeGeneratedModule(t, rootDir, "generated.local")
	for caseIndex, test := range tests {
		slug := fmt.Sprintf("case%d", caseIndex)
		first := jsonRPCSharedPackageRoot(t, "Shared", "First", test.mode)
		second := jsonRPCSharedPackageRoot(t, "Shared", "Second", test.mode)
		plan := mustTestPlan(t, "generated.local/"+slug+"/gen", []eval.Root{first, second}, planTransportData)
		files, err := testServiceFiles(plan)
		require.NoError(t, err)
		for _, root := range []*expr.RootExpr{first, second} {
			jsonPlan := plan.jsonrpc[root]
			files = append(files, jsonPlan.ServerFiles()...)
			files = append(files, jsonPlan.ClientFiles()...)
			files = append(files, jsonPlan.ServerTypeFiles()...)
			files = append(files, jsonPlan.ClientTypeFiles()...)
			files = append(files, jsonPlan.PathFiles()...)
		}
		files, err = mergeFilesByPath(files)
		require.NoError(t, err)
		dir := filepath.Join(rootDir, slug)
		renderGeneratedFiles(t, dir, files)
	}
	runGeneratedTests(t, rootDir)
}

// jsonRPCSharedPackageRoot returns one design whose service name controls the
// generated directory. typePrefix keeps its service types separate from the
// other design that writes into the same directory. Every design uses the Call
// method, so their stream types and constructors request the same Go names.
func jsonRPCSharedPackageRoot(t *testing.T, serviceName, typePrefix string, mode jsonRPCSharedPackageMode) *expr.RootExpr {
	t.Helper()
	return expr.RunDSL(t, func() {
		dsl.API(typePrefix, func() {})
		payload := dsl.Type(typePrefix+"Payload", func() {
			dsl.Attribute("value", dsl.String)
		})
		result := dsl.Type(typePrefix+"Result", func() {
			dsl.Attribute("value", dsl.String)
		})
		dsl.Service(serviceName, func() {
			dsl.Method("Call", func() {
				switch mode {
				case jsonRPCUnary:
					dsl.Payload(payload)
					dsl.Result(result)
					dsl.JSONRPC(func() {})
				case jsonRPCSSE:
					dsl.Payload(payload)
					dsl.StreamingResult(result)
					dsl.JSONRPC(func() { dsl.ServerSentEvents() })
				default:
					panic("unknown JSON-RPC test mode")
				}
			})
		})
	})
}

// httpHelperCollisionRoot returns one design with mixed HTTP results and a
// mapped file. serviceName controls the output directory and typePrefix keeps
// the service types distinct when two designs share that directory.
func httpHelperCollisionRoot(t *testing.T, serviceName, typePrefix string) *expr.RootExpr {
	t.Helper()
	return expr.RunDSL(t, func() {
		payload := dsl.Type(typePrefix+"Payload", func() {
			dsl.Attribute("value", dsl.String)
		})
		result := dsl.Type(typePrefix+"Result", func() {
			dsl.Attribute("value", dsl.String)
		})
		event := dsl.Type(typePrefix+"Event", func() {
			dsl.Attribute("value", dsl.String)
		})
		dsl.Service(serviceName, func() {
			dsl.Method("Create", func() {
				dsl.Payload(payload)
				dsl.Result(result)
				dsl.StreamingResult(event)
				dsl.HTTP(func() {
					dsl.POST("/create")
					dsl.ServerSentEvents()
				})
			})
			dsl.Files("/asset.json", "/embedded/file.json")
		})
	})
}
