// Package cliflag chooses the names of generated command-line flags. The HTTP
// and gRPC generators share it so that both resolve a clash the same way.
package cliflag

import (
	"fmt"

	"goa.design/goa/v3/codegen"
)

// Argument is a command-line value named after a payload attribute.
type Argument struct {
	// Source says where the request carries the value, for example "query". It
	// becomes the prefix of a flag that would otherwise clash.
	Source string
	// Name is the Go variable name. The flag is its kebab-case form.
	Name string
}

// Names returns the name of each argument in order. An argument keeps its name
// unless its flag would replace one of the automatic flags, such as the request
// body. That argument is then qualified with its source, and numbered only when
// another flag already has the qualified name. All existing flags are reserved
// first, so an argument that does not clash never loses its name to one that
// does.
func Names(arguments []Argument, automatic ...string) []string {
	reserved := make(map[string]bool, len(automatic))
	occupied := make(map[string]bool, len(arguments)+len(automatic))
	for _, name := range automatic {
		flag := codegen.KebabCase(name)
		reserved[flag] = true
		occupied[flag] = true
	}
	for _, argument := range arguments {
		occupied[codegen.KebabCase(argument.Name)] = true
	}
	names := make([]string, len(arguments))
	for index, argument := range arguments {
		names[index] = argument.Name
		if !reserved[codegen.KebabCase(argument.Name)] {
			continue
		}
		preferred := codegen.Goify(argument.Source+"_"+argument.Name, false)
		name := preferred
		for number := 2; occupied[codegen.KebabCase(name)]; number++ {
			name = fmt.Sprintf("%s%d", preferred, number)
		}
		occupied[codegen.KebabCase(name)] = true
		names[index] = name
	}
	return names
}
