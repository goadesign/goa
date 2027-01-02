// This file verifies the final JSON and YAML text written for OpenAPI files.
package openapi

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// yamlMarshaler is written as the value it holds.
type yamlMarshaler struct{ value any }

// panicMarshaler must not be written.
type panicMarshaler struct{}

func (m yamlMarshaler) MarshalYAML() (any, error) { return m.value, nil }

func (panicMarshaler) MarshalYAML() (any, error) { panic("ignored field was written") }

func TestToYAMLStrings(t *testing.T) {
	const address = "0xf47261b0000000000000000000000000e41d2489571d322189246dafa5ebde1f4699f498"
	cases := []struct {
		Name  string
		Value string
		Want  string
	}{
		{"invalid date", "3117-95-58", `value: "3117-95-58"`},
		{"invalid date and time", "3117-95-58T01:02:03Z", `value: "3117-95-58T01:02:03Z"`},
		{"long hexadecimal", address, `value: "` + address + `"`},
		{"long signed hexadecimal", "-" + address, `value: "-` + address + `"`},
		{"long octal", "0o7777777777777777777777777", `value: "0o7777777777777777777777777"`},
		{"long binary", "0b" + strings.Repeat("1", 65), `value: "0b` + strings.Repeat("1", 65) + `"`},
		{"exponent too big for a number", "12345e678", `value: "12345e678"`},
		{"decimal with an exponent too big for a number", "-1.5E+999", `value: "-1.5E+999"`},
		{"date after a colon", "History: 2024-01-01 first version", `value: 'History: 2024-01-01 first version'`},
		{"date after a dash", "- 2024-01-01", `value: '- 2024-01-01'`},
		{"date in several lines", "Changes\nReleased: 2024-01-01\n- 2024-02-01 fixed", "value: |-\n    Changes\n    Released: 2024-01-01\n    - 2024-02-01 fixed"},
		{"date at the start of several lines", "2024-01-01 first\nsecond", "value: |-\n    2024-01-01 first\n    second"},
		{"hexadecimal in a sentence", "0xff is the mask", "value: 0xff is the mask"},
		{"plain text", "text", "value: text"},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			encoded := toYAML(map[string]any{"value": c.Value})
			require.Equal(t, c.Want+"\n", encoded)

			var decoded map[string]any
			require.NoError(t, yaml.Unmarshal([]byte(encoded), &decoded))
			require.Equal(t, c.Value, decoded["value"])
		})
	}
}

func TestToYAMLQuotesNestedStrings(t *testing.T) {
	encoded := toYAML(map[string]any{
		"examples": []any{"3117-95-58", map[string]any{"3117-95-59": "3117-95-60"}},
		"été":      "3117-95-61",
		"note":     "a\u2028b",
		"zone":     "3117-95-62",
	})
	require.Equal(t, "examples:\n    - \"3117-95-58\"\n    - \"3117-95-59\": \"3117-95-60\"\nnote: 'a\u2028    b'\nzone: \"3117-95-62\"\nété: \"3117-95-61\"\n", encoded)
}

func TestToYAMLQuotesStringsInSchemas(t *testing.T) {
	schema := &Schema{
		Type:        String,
		Description: "3117-95-58",
		Properties: map[string]*Schema{
			"item10":     {Example: "3117-95-59"},
			"item2":      {Example: time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)},
			"3117-95-60": {Description: "text"},
		},
	}
	want := `type: string
properties:
    "3117-95-60":
        description: text
    item2:
        example: "2024-01-01T00:00:00Z"
    item10:
        example: "3117-95-59"
description: "3117-95-58"
`
	require.Equal(t, want, toYAML(schema))

	schema.Extensions = map[string]any{"x-date": "3117-95-61"}
	encoded := toYAML(schema)
	require.Contains(t, encoded, "x-date: \"3117-95-61\"\n")
	require.Contains(t, encoded, "description: \"3117-95-58\"\n")
}

// Next to a string that needs quotes, the yaml package still decides how the
// other values are written and which fields are left out.
func TestToYAMLKeepsValuesNextToQuotedStrings(t *testing.T) {
	type base struct {
		Name string `yaml:"name"`
	}
	const date = "3117-95-58"
	cases := []struct {
		Name  string
		Value any
		Want  string
	}{
		{"invalid UTF-8", []any{date, "2024-01-01 \xff"}, "- \"3117-95-58\"\n- !!binary MjAyNC0wMS0wMSD/\n"},
		{"nil schema in a list", []*Schema{nil, {Description: date}}, "- null\n- description: \"3117-95-58\"\n"},
		{"nil schema in a map", map[string]*Schema{"a": nil, "b": {Description: date}}, "a: null\nb:\n    description: \"3117-95-58\"\n"},
		{"omitted time", struct {
			Date string    `yaml:"date"`
			Time time.Time `yaml:"time,omitempty"`
		}{Date: date}, "date: \"3117-95-58\"\n"},
		{"inlined struct", struct {
			base `yaml:",inline"`
			Date string `yaml:"date"`
		}{base{"text"}, date}, "name: text\ndate: 3117-95-58\n"},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			require.Equal(t, c.Want, toYAML(c.Value))
		})
	}
}

func TestToYAMLQuotesNodes(t *testing.T) {
	const date = "3117-95-58"
	scalar := func(style yaml.Style, tag, value string) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Style: style, Tag: tag, Value: value}
	}
	cases := []struct {
		Name string
		Node *yaml.Node
		Want string
	}{
		{"double quoted", scalar(yaml.DoubleQuotedStyle, "!!str", date), `"3117-95-58"`},
		{"single quoted", scalar(yaml.SingleQuotedStyle, "!!str", date), `'3117-95-58'`},
		{"plain", scalar(0, "!!str", date), `"3117-95-58"`},
		{"plain without a tag", scalar(0, "", date), `"3117-95-58"`},
		{"written tag", scalar(yaml.TaggedStyle, "!!str", date), `!!str "3117-95-58"`},
		{"other tag", scalar(0, "!version", date), `!version 3117-95-58`},
		{"number", scalar(0, "!!int", "0xff"), `0xff`},
		{"list", &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
			scalar(0, "!!str", "text"), scalar(0, "!!str", date),
		}}, `[text, "3117-95-58"]`},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			before, err := yaml.Marshal(c.Node)
			require.NoError(t, err)
			for name, value := range map[string]any{
				"node":                     *c.Node,
				"pointer":                  c.Node,
				"marshaler with a node":    yamlMarshaler{*c.Node},
				"marshaler with a pointer": yamlMarshaler{c.Node},
			} {
				// The other string makes sure that the map is copied.
				encoded := toYAML(map[string]any{"date": date, "value": value})
				require.Equal(t, "date: \"3117-95-58\"\nvalue: "+c.Want+"\n", encoded, name)
			}
			after, err := yaml.Marshal(c.Node)
			require.NoError(t, err)
			require.Equal(t, string(before), string(after), "the node was changed")
		})
	}
}

func TestToYAMLSkipsIgnoredFields(t *testing.T) {
	value := struct {
		Date    string         `yaml:"date"`
		Ignored panicMarshaler `yaml:"-"`
	}{Date: "3117-95-58"}
	require.Equal(t, "date: \"3117-95-58\"\n", toYAML(value))
}

func TestToYAMLQuotesStringsNextToText(t *testing.T) {
	encoded := toYAML(map[string]any{"description": "\tcode\ntext", "example": "3117-95-58"})
	require.Equal(t, "description: |-\n    \tcode\n    text\nexample: \"3117-95-58\"\n", encoded)
}

func TestToYAMLKeepsNumbers(t *testing.T) {
	encoded := toYAML(map[string]any{"example": 0xff, "maximum": 1000000.0, "minimum": 0.00001})
	require.Equal(t, "example: 255\nmaximum: 1e+06\nminimum: 1e-05\n", encoded)
}

// The yaml package cannot read back a list item that starts with an empty line,
// which must not change how the other strings are written.
func TestToYAMLQuotesStringsNextToUnreadableText(t *testing.T) {
	const address = "0xf47261b0000000000000000000000000e41d2489571d322189246dafa5ebde1f4699f498"
	encoded := toYAML(map[string]any{
		"address": address,
		"date":    "3117-95-58",
		"list":    []any{"\n b"},
	})
	list, err := yaml.Marshal(map[string]any{"list": []any{"\n b"}})
	require.NoError(t, err)
	require.Equal(t, "address: \""+address+"\"\ndate: \"3117-95-58\"\n"+string(list), encoded)
}
