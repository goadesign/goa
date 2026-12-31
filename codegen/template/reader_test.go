package template

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

// TestImportLocals verifies that headers include partials, apply to the named
// package group, and preserve the source passed to the template engine.
func TestImportLocals(t *testing.T) {
	const main = "\nfunc read() {}\n"
	const partial = "\n\tvar result string\n"
	reader := &TemplateReader{FS: fstest.MapFS{
		"templates/client.go.tpl":         {Data: []byte("{{/* import locals transport: ctx err */ -}}\r\n" + main)},
		"templates/partial/result.go.tpl": {Data: []byte("{{/* import locals transport:\nresult\n*/ -}}\n" + partial)},
		"templates/example.go.tpl":        {Data: []byte("{{/* import locals example client: endpoint */ -}}\n")},
		"templates/server.go.tpl":         {Data: []byte("func serve() {}\n")},
	}}
	require.Equal(t, map[string][]string{
		"transport":      {"ctx", "err", "result"},
		"example client": {"endpoint"},
	}, reader.ImportLocals("transport", "example client"))
	require.Equal(t, "{{- define \"partial_result\" }}\n"+partial+"{{- end }}\n"+main, reader.Read("client", "result"))
	require.Equal(t, "func serve() {}\n", reader.Read("server"))
}

// TestImportLocalsRejectsInvalidHeaders checks that malformed or missing
// metadata fails when planning instead of silently skipping reservations.
func TestImportLocalsRejectsInvalidHeaders(t *testing.T) {
	for _, test := range []struct {
		name    string
		header  string
		message string
	}{
		{"missing", "", `missing template import locals for "transport"`},
		{"unknown group", "{{/* import locals other: body */ -}}", `failed to read template import locals: unknown import locals group "other" in templates/handler.go.tpl`},
		{"invalid name", "{{/* import locals transport: for */ -}}", `failed to read template import locals: invalid import local "for" in templates/handler.go.tpl`},
		{"unclosed", "{{/* import locals transport: body", "failed to read template import locals: templates/handler.go.tpl: invalid import locals header"},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &TemplateReader{FS: fstest.MapFS{
				"templates/handler.go.tpl": {Data: []byte(test.header)},
			}}
			require.PanicsWithValue(t, test.message, func() { reader.ImportLocals("transport") })
		})
	}
}
