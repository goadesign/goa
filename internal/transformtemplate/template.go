// Package transformtemplate supplies the default Go conversion templates and
// the fixed locals they declare in generated code.
package transformtemplate

import (
	"embed"
	"slices"
	"sync"

	"goa.design/goa/v3/codegen/template"
)

//go:embed templates/*.go.tpl
var files embed.FS

var reader = &template.TemplateReader{FS: files}

var importLocals = sync.OnceValue(func() []string {
	return reader.ImportLocals("transform")["transform"]
})

// Read returns the named conversion template without its local-name header.
func Read(name string) string {
	return reader.Read(name)
}

// ImportLocals returns the fixed locals declared by the conversion templates.
func ImportLocals() []string {
	return slices.Clone(importLocals())
}
