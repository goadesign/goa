// This file writes OpenAPI documents as JSON and YAML code generation files.
package openapi

import (
	"encoding"
	"encoding/json"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/expr"
)

// quotedYAMLString is a string that is always written in double quotes. It is
// not a yaml.Node, so that the yaml package sorts it with the other keys of a
// map.
type quotedYAMLString string

var (
	yamlDatePrefix = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}(?:[Tt ].*)?$`)

	// yamlBigNumber matches hexadecimal, octal and binary integers and numbers
	// with an exponent. The yaml package quotes such strings itself, except
	// those that do not fit in 64 bits.
	yamlBigNumber = regexp.MustCompile(`^[-+]?(?:0x[0-9a-fA-F_]+|0o[0-7_]+|0b[01_]+|(?:[0-9]+\.?|[0-9]*\.[0-9]+)[eE][-+]?[0-9]+)$`)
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

// MarshalYAML returns the double-quoted scalar for s.
func (s quotedYAMLString) MarshalYAML() (any, error) {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: string(s)}, nil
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
	quoted, _ := quoteAmbiguousYAMLStrings(reflect.ValueOf(d))
	b, err := yaml.Marshal(quoted.Interface())
	if err != nil {
		panic("openapi: " + err.Error()) // bug
	}
	return string(b)
}

// quoteAmbiguousYAMLStrings returns a copy of v in which the strings that other
// YAML readers do not read as strings are always quoted, and whether there are
// any. Without such strings it returns v itself.
//
// The yaml package leaves a string unquoted when its own reader keeps it as
// text, which includes dates with an invalid month or day and numbers that are
// too big for it. Some readers reject the former and others turn the latter
// into numbers, before they can see that the OpenAPI schema declares a string.
func quoteAmbiguousYAMLStrings(v reflect.Value) (reflect.Value, bool) {
	if !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil() {
		return v, false
	}
	// Look at the value the yaml package writes in place of v.
	switch typed := v.Interface().(type) {
	case yaml.Node:
		return quoteYAMLNodeValue(v, &typed)
	case *yaml.Node:
		return quoteYAMLNodeValue(v, typed)
	case yaml.Marshaler:
		value, err := typed.MarshalYAML()
		if err != nil {
			panic("openapi: " + err.Error()) // bug
		}
		return quoteReplacedYAMLStrings(v, value)
	case encoding.TextMarshaler:
		text, err := typed.MarshalText()
		if err != nil {
			panic("openapi: " + err.Error()) // bug
		}
		return quoteReplacedYAMLStrings(v, string(text))
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if quoted, ok := quoteAmbiguousYAMLStrings(v.Elem()); ok {
			return quoted, true
		}
	case reflect.String:
		if text := v.String(); isAmbiguousYAMLString(text) {
			return reflect.ValueOf(quotedYAMLString(text)), true
		}
	case reflect.Slice, reflect.Array:
		return quoteYAMLList(v)
	case reflect.Map:
		return quoteYAMLMap(v)
	case reflect.Struct:
		return quoteYAMLStruct(v)
	}
	return v, false
}

// isAmbiguousYAMLString reports whether some YAML readers do not read text as a
// string unless it is quoted.
func isAmbiguousYAMLString(text string) bool {
	// The yaml package writes invalid UTF-8 as binary data.
	return utf8.ValidString(text) && (yamlDatePrefix.MatchString(text) || yamlBigNumber.MatchString(text))
}

// quoteYAMLNodeValue quotes the strings of node, which is the value of v. It
// returns v if there is nothing to quote.
func quoteYAMLNodeValue(v reflect.Value, node *yaml.Node) (reflect.Value, bool) {
	if quoted, ok := quoteYAMLNode(node); ok {
		return reflect.ValueOf(quoted), true
	}
	return v, false
}

// quoteYAMLNode returns a copy of node in which the ambiguous strings are
// quoted, and whether there are any. Without such strings it returns node.
func quoteYAMLNode(node *yaml.Node) (*yaml.Node, bool) {
	const textStyles = yaml.DoubleQuotedStyle | yaml.SingleQuotedStyle | yaml.LiteralStyle | yaml.FoldedStyle
	if node.Kind == yaml.ScalarNode {
		if node.Style&textStyles != 0 || node.ShortTag() != "!!str" || !isAmbiguousYAMLString(node.Value) {
			return node, false
		}
		quoted := *node
		quoted.Style |= yaml.DoubleQuotedStyle
		return &quoted, true
	}
	var content []*yaml.Node
	for i, child := range node.Content {
		quoted, ok := quoteYAMLNode(child)
		if !ok {
			continue
		}
		if content == nil {
			content = slices.Clone(node.Content)
		}
		content[i] = quoted
	}
	if content == nil {
		return node, false
	}
	quoted := *node
	quoted.Content = content
	return &quoted, true
}

// quoteReplacedYAMLStrings quotes the strings of value, which the yaml package
// writes in place of v. It returns v if there is nothing to quote.
func quoteReplacedYAMLStrings(v reflect.Value, value any) (reflect.Value, bool) {
	if quoted, ok := quoteAmbiguousYAMLStrings(reflect.ValueOf(value)); ok {
		return quoted, true
	}
	return v, false
}

// quoteYAMLList quotes the strings of a slice or an array.
func quoteYAMLList(v reflect.Value) (reflect.Value, bool) {
	list := make([]any, v.Len())
	changed := false
	for i := range list {
		value, ok := quoteAmbiguousYAMLStrings(v.Index(i))
		list[i] = yamlElement(value)
		changed = changed || ok
	}
	if !changed {
		return v, false
	}
	return reflect.ValueOf(list), true
}

// quoteYAMLMap quotes the strings in the keys and values of a map.
func quoteYAMLMap(v reflect.Value) (reflect.Value, bool) {
	entries := make(map[any]any, v.Len())
	changed := false
	for k, value := range v.Seq2() {
		key, keyOK := quoteAmbiguousYAMLStrings(k)
		value, valueOK := quoteAmbiguousYAMLStrings(value)
		entries[key.Interface()] = yamlElement(value)
		changed = changed || keyOK || valueOK
	}
	if !changed {
		return v, false
	}
	return reflect.ValueOf(entries), true
}

// yamlElement returns v as an element of a list or map of any. A nil pointer
// becomes nil and a node becomes a pointer, because the yaml package panics on
// a nil pointer with methods and on a yaml.Node that are held by an interface.
func yamlElement(v reflect.Value) any {
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return nil
	}
	element := v.Interface()
	if node, ok := element.(yaml.Node); ok {
		return &node
	}
	return element
}

// quoteYAMLStruct quotes the strings in the fields of a struct. The copy has
// the same fields in the same order, with the same tags. A struct with inlined
// fields, which only an example value can have, is left as it is.
func quoteYAMLStruct(v reflect.Value) (reflect.Value, bool) {
	var fields []reflect.StructField
	var values []reflect.Value
	changed := false
	for field, value := range v.Fields() {
		tag := field.Tag.Get("yaml")
		if strings.Contains(tag, ",inline") {
			return v, false
		}
		// The yaml package does not write these fields.
		if !field.IsExported() || tag == "-" || strings.Contains(tag, ",omitempty") && value.IsZero() {
			continue
		}
		value, ok := quoteAmbiguousYAMLStrings(value)
		fields = append(fields, reflect.StructField{Name: field.Name, Type: value.Type(), Tag: field.Tag})
		values = append(values, value)
		changed = changed || ok
	}
	if !changed {
		return v, false
	}
	quoted := reflect.New(reflect.StructOf(fields)).Elem()
	for i, value := range values {
		quoted.Field(i).Set(value)
	}
	return quoted, true
}
