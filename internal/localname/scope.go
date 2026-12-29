// Package localname chooses the names of variables inside generated functions.
// The HTTP, gRPC, and command-line generators share it so that all of them keep
// design names apart from names the function already uses.
package localname

import "goa.design/goa/v3/codegen"

// Scope returns a scope that holds the names a generated function already uses,
// such as its own variables, its parameters, and the packages its file imports.
// A repeated name is reserved once. The scope then gives each new variable its
// preferred name, or a numbered one when that name is taken.
func Scope(reserved ...string) *codegen.NameScope {
	scope := codegen.NewNameScope()
	for _, name := range reserved {
		if scope.PeekUnique(name) == name {
			scope.Unique(name)
		}
	}
	return scope
}
