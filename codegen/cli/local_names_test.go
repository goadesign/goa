// This file checks that attribute names cannot clash with the variables,
// parameters, and packages used inside generated payload builders.
package cli

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/expr"
)

// builderImports are the packages imported by the builders in these tests.
var builderImports = []*codegen.ImportSpec{
	codegen.SimpleImport("encoding/json"),
	codegen.SimpleImport("fmt"),
	codegen.SimpleImport("strconv"),
	codegen.SimpleImport("unicode/utf8"),
	codegen.GoaImport(""),
}

// TestPayloadBuilderLocalNamesCompile generates payload builders, reads every
// variable, parameter, and package name found in them, then adds arguments with
// those names to the same builders. The names come from the generated code, so a
// variable added to a template is covered without changing this test.
func TestPayloadBuilderLocalNamesCompile(t *testing.T) {
	file, _ := renderPayloadBuilders(t, nil)
	names := builderNames(t, file)
	for _, name := range []string{"err", "v", "val", "res", "fmt", "goa", "json", "strconv", "utf8", "namesPlainBase"} {
		require.Contains(t, names, name, "the first builders must exercise every template branch")
	}
	file, flags := renderPayloadBuilders(t, names)
	for _, name := range names {
		assert.Contains(t, flags, codegen.KebabCase(name), "a renamed variable must not change its flag")
	}
	parsed, fileSet := parseBuilders(t, file)
	// The importer reads package sources. Without cgo it needs no C compiler.
	cgoEnabled := build.Default.CgoEnabled
	build.Default.CgoEnabled = false
	t.Cleanup(func() {
		build.Default.CgoEnabled = cgoEnabled
	})
	config := types.Config{Importer: importer.ForCompiler(fileSet, "source", nil)}
	_, err := config.Check("client", fileSet, []*ast.File{parsed}, nil)
	assert.NoError(t, err)
}

// TestPayloadBuilderRenamedVariable checks that only the variable changes name:
// the flag, its parameter, and the error text keep the argument name, and the
// caller's data is left alone. The initialization code reads an argument without
// a field name, so that argument keeps its variable too.
func TestPayloadBuilderRenamedVariable(t *testing.T) {
	plan := NewFlagPlan(&expr.AttributeExpr{Type: expr.Int}, "int", "int", nil)
	init := &PayloadInitData{
		Code:           "v := &Payload{Text: val}",
		ReturnTypeName: "Payload",
		ReturnIsStruct: true,
		Args: []*codegen.InitArgData{
			{Name: "err", FieldName: "Err", Type: expr.Int, FieldType: expr.Int},
			{Name: "val", Type: expr.Int},
		},
	}
	flags, builder := MakeFlags(
		"Service",
		&service.MethodData{Name: "Method", VarName: "Method"},
		[]*FlagArgData{
			{Name: "err", FieldName: "Err", TypeName: "int", TypeRef: "int", Plan: plan, Required: true},
			{Name: "val", TypeName: "int", TypeRef: "int", Plan: plan, Required: true},
		},
		&expr.Object{},
		"*Payload",
		init,
	)
	assert.Equal(t, "err", flags[0].Name)
	assert.Equal(t, []string{"serviceMethodErr", "serviceMethodVal"}, builder.FormalParams)
	assert.Equal(t, "err", builder.Fields[0].Name)
	assert.Equal(t, "err2", builder.Fields[0].VarName)
	assert.Contains(t, builder.Fields[0].Init, "invalid value for err, must be INT")
	assert.Equal(t, "err2", builder.PayloadInit.Args[0].Name)
	assert.Equal(t, "err", init.Args[0].Name)
	assert.Equal(t, "val", builder.Fields[1].VarName)
	assert.Equal(t, "val", builder.PayloadInit.Args[1].Name)
}

// renderPayloadBuilders returns a Go file with one builder for each way of
// returning the payload, and the names of the flags that all builders share.
// Each builder has one argument of every kind for each name, and one base
// argument.
func renderPayloadBuilders(t *testing.T, names []string) (string, []string) {
	t.Helper()
	alias := &expr.UserTypeExpr{AttributeExpr: &expr.AttributeExpr{Type: expr.Int}, TypeName: "Alias"}
	array := &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}
	kinds := []struct {
		dataType   expr.DataType
		typeName   string
		required   bool
		validation string
	}{
		{expr.String, "string", true, "if utf8.RuneCountInString(%[1]s) < 2 {\nerr = goa.MergeErrors(err, goa.InvalidLengthError(%[2]q, %[1]s, 0, 2, true))\n}"},
		{expr.String, "string", false, "if utf8.RuneCountInString(%[1]s) < 2 {\nerr = goa.MergeErrors(err, goa.InvalidLengthError(%[2]q, %[1]s, 0, 2, true))\n}"},
		{expr.Int, "int", true, ""},
		{expr.Int, "int", false, "if %[1]s < 1 {\nerr = goa.MergeErrors(err, goa.InvalidRangeError(%[2]q, %[1]s, 1, true))\n}"},
		{alias, "Alias", false, ""},
		{expr.Boolean, "bool", false, ""},
		{expr.Bytes, "[]byte", true, ""},
		{array, "[]string", true, ""},
	}
	shapes := []struct {
		name string
		body string
		init PayloadInitData
	}{
		{"plain", "", PayloadInitData{}},
		{"body", "string", PayloadInitData{Code: "v := body", ReturnTypeAttribute: "Body"}},
		{"optional", "*string", PayloadInitData{Code: "v := *body", ReturnTypeAttribute: "Body", OptionalBody: true}},
	}
	packages := make([]string, len(builderImports))
	for index, spec := range builderImports {
		packages[index] = spec.Name
		if spec.Name == "" {
			packages[index] = path.Base(spec.Path)
		}
	}
	var (
		declarations strings.Builder
		flagNames    []string
		data         = &CommandData{}
	)
	declarations.WriteString("\ntype Alias int\n")
	for _, shape := range shapes {
		for index, kind := range kinds {
			method := shape.name
			if index > 0 {
				method += strconv.Itoa(index)
			}
			init := shape.init
			init.ReturnIsStruct = true
			init.ReturnTypeName = codegen.Goify(method, true) + "Payload"
			init.Packages = packages
			var args []*FlagArgData
			fmt.Fprintf(&declarations, "\ntype %s struct {\n", init.ReturnTypeName)
			if shape.body != "" {
				args = append(args, &FlagArgData{
					Name:     "body",
					TypeName: "string",
					TypeRef:  shape.body,
					Plan:     NewFlagPlan(&expr.AttributeExpr{Type: expr.String}, "string", "string", nil),
					Required: !init.OptionalBody,
				})
				init.Args = append(init.Args, &codegen.InitArgData{Name: "body", Type: expr.String})
				declarations.WriteString("Body string\n")
			}
			for _, name := range append([]string{"base"}, names...) {
				if name == "body" && shape.body != "" {
					continue
				}
				field := codegen.Goify(name, true)
				typeRef := kind.typeName
				if !kind.required {
					typeRef = "*" + typeRef
				}
				attribute := &expr.AttributeExpr{Type: kind.dataType}
				args = append(args, &FlagArgData{
					Name:      name,
					FieldName: field,
					TypeName:  kind.typeName,
					TypeRef:   typeRef,
					Required:  kind.required,
					Plan: NewFlagPlan(attribute, kind.typeName, kind.typeName, func(target string) string {
						if kind.validation == "" {
							return ""
						}
						return fmt.Sprintf(kind.validation, target, name)
					}),
				})
				init.Args = append(init.Args, &codegen.InitArgData{
					Name:         name,
					Pointer:      !kind.required,
					FieldName:    field,
					FieldPointer: !kind.required,
					FieldTypeRef: kind.typeName,
					FieldType:    kind.dataType,
					Type:         kind.dataType,
				})
				fmt.Fprintf(&declarations, "%s %s\n", field, typeRef)
			}
			declarations.WriteString("}\n")
			flags, builder := MakeFlags(
				"names",
				&service.MethodData{Name: method, VarName: codegen.Goify(method, true)},
				args,
				&expr.Object{},
				"*"+init.ReturnTypeName,
				&init,
			)
			flagNames = flagNames[:0]
			for _, flag := range flags {
				flagNames = append(flagNames, flag.Name)
			}
			data.Subcommands = append(data.Subcommands, &SubcommandData{BuildFunction: builder})
		}
	}
	var code strings.Builder
	for _, section := range PayloadBuildersFile("cli.go", "test", builderImports, data).SectionTemplates {
		require.NoError(t, section.Write(&code))
	}
	return code.String() + declarations.String(), flagNames
}

// builderNames returns the sorted names that the payload builders in file
// declare or import. The base argument is already part of every builder.
func builderNames(t *testing.T, file string) []string {
	t.Helper()
	parsed, _ := parseBuilders(t, file)
	found := make(map[string]struct{})
	add := func(name string) {
		if name != "base" {
			found[name] = struct{}{}
		}
	}
	for _, spec := range parsed.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		require.NoError(t, err)
		name := path.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		add(name)
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch actual := node.(type) {
		case *ast.AssignStmt:
			if actual.Tok == token.DEFINE {
				for _, expression := range actual.Lhs {
					add(expression.(*ast.Ident).Name)
				}
			}
		case *ast.ValueSpec:
			for _, name := range actual.Names {
				add(name.Name)
			}
		case *ast.FuncType:
			for _, field := range actual.Params.List {
				for _, name := range field.Names {
					add(name.Name)
				}
			}
		}
		return true
	})
	return slices.Sorted(maps.Keys(found))
}

// parseBuilders parses a generated file.
func parseBuilders(t *testing.T, file string) (*ast.File, *token.FileSet) {
	t.Helper()
	fileSet := token.NewFileSet()
	parsed, err := parser.ParseFile(fileSet, "cli.go", file, 0)
	require.NoError(t, err, file)
	return parsed, fileSet
}
