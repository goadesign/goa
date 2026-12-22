// This file writes OpenAPI documents as JSON and YAML code generation files.
package openapi

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/expr"
)

var (
	yamlDatePrefix = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}(?:$|[Tt ].*)`)

	// yamlBigNumber matches hexadecimal, octal and binary integers and numbers
	// with an exponent. The yaml package quotes such strings itself, except
	// those that do not fit in 64 bits.
	yamlBigNumber = regexp.MustCompile(`^[-+]?(?:0x[0-9a-fA-F_]+|0o[0-7_]+|0b[01_]+|(?:[0-9]+\.?|[0-9]*\.[0-9]+)[eE][-+]?[0-9]+)$`)

	// yamlLineBreak matches what the yaml package counts as the end of a line.
	yamlLineBreak = regexp.MustCompile("\r\n|[\n\r\u0085\u2028\u2029]")
)

// Files returns the codegen files rendering the given OpenAPI document in
// JSON and YAML at gen/<path>.json and gen/<path>.yaml. section names the
// generated section templates and meta provides the JSON formatting options
// ("openapi:json:prefix" and "openapi:json:indent").
func Files(spec any, meta expr.MetaExpr, section, path string) []*codegen.File {
	jsonSection := &codegen.SectionTemplate{
		Name:    section,
		FuncMap: template.FuncMap{"toJSON": toJSON(meta)},
		Source:  "{{ toJSON .}}",
		Data:    spec,
	}
	yamlSection := &codegen.SectionTemplate{
		Name:    section,
		FuncMap: template.FuncMap{"toYAML": toYAML},
		Source:  "{{ toYAML .}}",
		Data:    spec,
	}
	return []*codegen.File{
		{
			Path:             filepath.Join(codegen.Gendir, filepath.FromSlash(path)+".json"),
			SectionTemplates: []*codegen.SectionTemplate{jsonSection},
		},
		{
			Path:             filepath.Join(codegen.Gendir, filepath.FromSlash(path)+".yaml"),
			SectionTemplates: []*codegen.SectionTemplate{yamlSection},
		},
	}
}

// toJSON returns a template function encoding its argument in JSON, honoring
// the "openapi:json:prefix" and "openapi:json:indent" formatting meta.
func toJSON(meta expr.MetaExpr) func(any) string {
	prefix, p := meta.Last("openapi:json:prefix")
	indent, i := meta.Last("openapi:json:indent")
	marshal := json.Marshal
	if p || i {
		marshal = func(v any) ([]byte, error) {
			return json.MarshalIndent(v, prefix, indent)
		}
	}
	return func(d any) string {
		b, err := marshal(d)
		if err != nil {
			panic("openapi: " + err.Error()) // bug
		}
		return string(b)
	}
}

// toYAML encodes its argument in YAML.
func toYAML(d any) string {
	b, err := yaml.Marshal(d)
	if err != nil {
		panic("openapi: " + err.Error()) // bug
	}
	return quoteAmbiguousYAMLStrings(string(b))
}

// quoteAmbiguousYAMLStrings quotes the unquoted strings of source that other
// YAML readers do not read as strings. The yaml package leaves a string
// unquoted when its own reader keeps it as text, which includes dates with an
// invalid month or day and numbers that are too big for it. Some readers reject
// the former and others turn the latter into numbers, before they can see that
// the OpenAPI schema declares a string. The same text inside a longer string is
// left as it is.
func quoteAmbiguousYAMLStrings(source string) string {
	// The yaml package writes texts that start with a tab but cannot read them
	// back. A character of the same width keeps every position.
	readable := strings.ReplaceAll(source, "\t", "x")
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(readable), &document); err != nil {
		// A few other texts cannot be read back either, such as some that
		// start with an empty line. Keep what the yaml package wrote.
		return source
	}
	lineStarts := []int{0}
	for _, lineBreak := range yamlLineBreak.FindAllStringIndex(source, -1) {
		lineStarts = append(lineStarts, lineBreak[1])
	}
	var quoted strings.Builder
	written := 0
	for _, scalar := range ambiguousYAMLStrings(&document) {
		start := lineStarts[scalar.Line-1]
		for range scalar.Column - 1 {
			_, size := utf8.DecodeRuneInString(source[start:])
			start += size
		}
		end := start + len(scalar.Value)
		quoted.WriteString(source[written:start])
		quoted.WriteString(strconv.Quote(source[start:end]))
		written = end
	}
	quoted.WriteString(source[written:])
	return quoted.String()
}

// ambiguousYAMLStrings returns the unquoted scalars of node that
// quoteAmbiguousYAMLStrings must quote, in the order they are written.
func ambiguousYAMLStrings(node *yaml.Node) []*yaml.Node {
	if node.Kind == yaml.ScalarNode && node.Style == 0 &&
		(yamlDatePrefix.MatchString(node.Value) ||
			node.Tag == "!!str" && yamlBigNumber.MatchString(node.Value)) {
		return []*yaml.Node{node}
	}
	var scalars []*yaml.Node
	for _, child := range node.Content {
		scalars = append(scalars, ambiguousYAMLStrings(child)...)
	}
	return scalars
}
