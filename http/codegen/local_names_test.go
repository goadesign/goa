// This file checks that design names cannot clash with the variables and
// packages used inside generated HTTP server functions and command-line
// payload builders.
package codegen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestHTTPRequestLocalNamesCompile generates a service, reads every variable
// and package name found in its request decoders, payload constructors, and
// path helpers, then uses those names as attributes of a second service. The
// names come from the generated code, so a variable added to a template is
// covered without changing this test.
//
// The test compiles one server package. Only the Go compiler can prove that no
// declaration is repeated or hidden.
func TestHTTPRequestLocalNamesCompile(t *testing.T) {
	names := generatedLocalNames(t, localNamesServerFiles(t, nil))
	// The command-line planner rejects an attribute named "body" next to a
	// request body because both need a flag called "body".
	names = slices.DeleteFunc(names, func(name string) bool {
		return name == "body"
	})
	for _, name := range []string{"params", "qp", "pv", "rv", "keyRaw", "keyb", "userPtr", "formBytes", "basePathRawSlice", "baseEventValues", "goa", "strconv", "res"} {
		require.Contains(t, names, name, "the first service must exercise every template branch")
	}
	runGeneratedMixedSSECompile(t, localNamesServerFiles(t, names), "./gen/http/names/server")
}

// TestHTTPRequestLocalNamesKeepCommandFlags checks that neither a renamed server
// variable nor a credential called like a Go keyword changes the name of its
// command-line flag.
func TestHTTPRequestLocalNamesKeepCommandFlags(t *testing.T) {
	root := expr.RunDSL(t, func() {
		basic := dsl.BasicAuthSecurity("basic")
		dsl.Service("names", func() {
			dsl.Method("find", func() {
				dsl.Security(basic)
				dsl.Payload(func() {
					dsl.Attribute("params", dsl.String)
					dsl.Username("type", dsl.String)
					dsl.Password("func", dsl.String)
					dsl.Required("params", "type", "func")
				})
				dsl.HTTP(func() {
					dsl.GET("/{params}")
				})
			})
		})
	})
	plan := linkedHTTPPlanForRoot(t, root)
	data := plan.services.Get("names")
	endpoint := data.Endpoints[0]
	init := endpoint.Payload.Request.PayloadInit
	assert.Equal(t, "params2", init.ServerArgs[0].VarName)
	assert.Equal(t, "params", init.ClientArgs[0].VarName)
	flags, build := buildFlags(plan.services, data, endpoint)
	flagNames := make([]string, 0, len(flags))
	variables := make([]string, 0, len(build.Fields))
	for _, flag := range flags {
		flagNames = append(flagNames, flag.Name)
	}
	for _, field := range build.Fields {
		variables = append(variables, field.VarName)
	}
	assert.Equal(t, []string{"params", "type", "func"}, flagNames)
	assert.Equal(t, []string{"params", "type_", "func_"}, variables)
}

// TestPayloadBuilderVariablesAvoidImports checks that the packages imported by
// client/cli.go reach the code that names the variables of a payload builder.
// TestPayloadBuilderLocalNamesCompile owns the naming rule itself.
func TestPayloadBuilderVariablesAvoidImports(t *testing.T) {
	for _, jsonrpc := range []bool{false, true} {
		t.Run(fmt.Sprintf("jsonrpc=%t", jsonrpc), func(t *testing.T) {
			root := expr.RunDSL(t, func() {
				shared := dsl.Type("Shared", dsl.String, func() {
					dsl.Meta("struct:pkg:path", "types")
				})
				dsl.Service("names", func() {
					if jsonrpc {
						dsl.JSONRPC(func() {
							dsl.POST("/rpc")
						})
					}
					dsl.Method("find", func() {
						dsl.Payload(func() {
							dsl.Attribute("goa", dsl.Int, func() {
								dsl.Minimum(1)
							})
							dsl.Attribute("types", dsl.String)
							dsl.Attribute("kind", shared)
							dsl.Attribute("text", dsl.String)
						})
						transport := func() {
							dsl.Header("goa:X-Goa")
							dsl.Header("types:X-Types")
							dsl.Header("kind:X-Kind")
						}
						if jsonrpc {
							dsl.JSONRPC(transport)
							return
						}
						dsl.HTTP(func() {
							dsl.POST("/")
							transport()
						})
					})
				})
			})
			plan, generation, servicePlan := plannedHTTPPlan(t, root, jsonrpc)
			require.NoError(t, generation.Freeze())
			require.NoError(t, servicePlan.Link())
			require.NoError(t, plan.Link())
			data := plan.services.Get("names")
			flags, build := buildFlags(plan.services, data, data.Endpoints[0])
			flagNames := make([]string, len(flags))
			variables := make([]string, len(build.Fields))
			for index, flag := range flags {
				flagNames[index] = flag.Name
				variables[index] = build.Fields[index].VarName
			}
			assert.Equal(t, []string{"body", "goa", "types", "kind"}, flagNames)
			assert.Equal(t, []string{"body", "goa2", "types2", "kind"}, variables)
		})
	}
}

// localNamesServerFiles generates a service whose methods together use every
// variable that a request template can declare. When extra is not empty, each
// method also reads one more value for each extra name, and one method is added
// for each way of reading a value.
func localNamesServerFiles(t *testing.T, extra []string) []*codegen.File {
	t.Helper()
	reversed := slices.Clone(extra)
	slices.Reverse(reversed)
	root := expr.RunDSL(t, func() {
		alias := dsl.Type("Alias", dsl.Int)
		basic := dsl.BasicAuthSecurity("basic")
		numbers := dsl.ArrayOf(dsl.Int)
		nested := dsl.MapOf(dsl.Int, dsl.MapOf(dsl.Int, numbers))
		header := func(name string) {
			dsl.Header(name + ":X-" + name)
		}
		cookie := func(name string) {
			dsl.Cookie(name)
		}
		param := func(name string) {
			dsl.Param(name)
		}
		// method declares a method that reads each of names with bind. A nil
		// bind reads them from the path.
		method := func(name string, names []string, dataType any, bind func(string), payload, http func()) {
			dsl.Method(name, func() {
				switch name {
				case "mixed":
					dsl.Security(basic)
				case "event":
					dsl.StreamingResult(dsl.String)
				}
				dsl.Payload(func() {
					payload()
					for _, name := range names {
						dsl.Attribute(name, dataType)
					}
				})
				dsl.HTTP(func() {
					route := "/" + name + "/{base_path}/{base_kind}"
					for _, name := range names {
						if bind == nil {
							route += "/{" + name + "}"
						} else {
							bind(name)
						}
					}
					dsl.POST(route)
					http()
				})
			})
		}
		path := func() {
			dsl.Attribute("base_path", numbers)
			dsl.Attribute("base_kind", alias)
		}
		none := func() {}
		dsl.Service("names", func() {
			method("path", extra, dsl.Int, nil, path, none)
			method("mixed", extra, dsl.Int, param, func() {
				path()
				dsl.Username("base-login", dsl.String)
				dsl.Password("base-secret", dsl.String)
				dsl.Attribute("base_text", dsl.String, func() {
					dsl.Meta("struct:field:type", "uuid.UUID", "github.com/google/uuid")
				})
				dsl.Attribute("base_alias", alias)
				dsl.Attribute("base_list", numbers)
				dsl.Attribute("base_map", dsl.MapOf(dsl.Int, dsl.Int))
				dsl.Attribute("base_deep", dsl.MapOf(dsl.Int, dsl.MapOf(dsl.Int, dsl.Int)))
				dsl.Attribute("base_nested", nested)
				dsl.Attribute("base_header", dsl.Int)
				dsl.Attribute("base_cookie", dsl.Int)
				dsl.Attribute("base_body", dsl.ArrayOf(dsl.String))
			}, func() {
				dsl.Param("base_text")
				dsl.Param("base_alias")
				dsl.Param("base_list")
				dsl.Param("base_map")
				dsl.Param("base_deep")
				dsl.Param("base_nested")
				dsl.Header("base_header")
				dsl.Cookie("base_cookie")
				dsl.Body("base_body")
			})
			method("form", extra, dsl.Int, header, func() {
				path()
				dsl.Attribute("base_form", dsl.String)
			}, func() {
				dsl.FormRequest()
				dsl.Body(func() {
					dsl.Attribute("base_form")
				})
			})
			method("whole_query", extra, dsl.Int, header, func() {
				path()
				dsl.Attribute("base_query", dsl.MapOf(dsl.Int, numbers))
			}, func() {
				dsl.MapParams("base_query")
			})
			method("event", extra, dsl.Int, header, func() {
				path()
				dsl.Attribute("base_event", dsl.String)
			}, func() {
				dsl.ServerSentEvents(func() {
					dsl.SSERequestID("base_event")
				})
			})
			if len(extra) == 0 {
				return
			}
			for _, test := range []struct {
				name     string
				dataType any
				bind     func(string)
			}{
				{"path_list", numbers, nil},
				{"query", dsl.Int, param},
				{"query_alias", alias, param},
				{"query_list", numbers, param},
				{"query_map", dsl.MapOf(dsl.Int, dsl.Int), param},
				{"query_map_map", dsl.MapOf(dsl.Int, dsl.MapOf(dsl.Int, dsl.Int)), param},
				{"query_map_list", nested, param},
				{"query_text", dsl.String, param},
				{"header", dsl.Int, header},
				{"header_list", numbers, header},
				{"cookie", dsl.Int, cookie},
			} {
				method(test.name, extra, test.dataType, test.bind, path, none)
				// A variable and its temporary, such as key and keyRaw, must not
				// clash whichever is named first.
				method(test.name+"_reversed", reversed, test.dataType, test.bind, path, none)
			}
			dsl.Method("event_value", func() {
				dsl.Payload(func() {
					dsl.Attribute("value", dsl.String)
				})
				dsl.StreamingResult(dsl.String)
				dsl.HTTP(func() {
					dsl.GET("/event_value")
					dsl.ServerSentEvents(func() {
						dsl.SSERequestID("value")
					})
				})
			})
		})
	})
	plan := linkedHTTPPlanForRoot(t, root)
	files, err := service.Files(plan.servicePlan)
	require.NoError(t, err)
	files = append(files, plan.ServerFiles()...)
	files = append(files, plan.ServerTypeFiles()...)
	return append(files, plan.PathFiles()...)
}

// generatedLocalNames returns the sorted names that a design attribute can
// produce and that the request functions in files declare or import.
func generatedLocalNames(t *testing.T, files []*codegen.File) []string {
	t.Helper()
	directory := t.TempDir()
	found := make(map[string]struct{})
	// Names derived from these attributes, such as basePathRaw, are kept.
	baseAttribute := regexp.MustCompile("^base(_?[A-Z]?[a-z]+)$")
	add := func(expression ast.Expr) {
		identifier, ok := expression.(*ast.Ident)
		// The attributes of the first service are already part of the second.
		if ok && !baseAttribute.MatchString(identifier.Name) && codegen.Goify(identifier.Name, false) == identifier.Name {
			found[identifier.Name] = struct{}{}
		}
	}
	for _, file := range files {
		if !strings.Contains(filepath.ToSlash(file.Path), "/server/") || filepath.Base(file.Path) == "server.go" {
			continue
		}
		rendered, err := file.Render(directory)
		require.NoError(t, err)
		parsed, err := parser.ParseFile(token.NewFileSet(), rendered, nil, 0)
		require.NoError(t, err)
		for _, spec := range parsed.Imports {
			if spec.Name != nil {
				add(spec.Name)
				continue
			}
			importPath, err := strconv.Unquote(spec.Path.Value)
			require.NoError(t, err)
			add(ast.NewIdent(filepath.Base(importPath)))
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch actual := node.(type) {
			case *ast.AssignStmt:
				if actual.Tok == token.DEFINE {
					for _, expression := range actual.Lhs {
						add(expression)
					}
				}
			case *ast.RangeStmt:
				add(actual.Key)
				add(actual.Value)
			case *ast.ValueSpec:
				for _, name := range actual.Names {
					add(name)
				}
			case *ast.FuncType:
				for _, field := range actual.Params.List {
					for _, name := range field.Names {
						add(name)
					}
				}
			}
			return true
		})
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
