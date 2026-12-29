// This file chooses the names of the variables that hold flag values inside
// generated payload builders. MakeFlags selects every name before it renders
// conversion code, so each use reads the same final name.
package cli

import (
	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/internal/localname"
)

// payloadBuilderVariables returns, by argument name, the local variable that
// holds each flag value in a payload builder. An argument keeps its name unless
// the builder already uses it for a parameter, another variable, or an imported
// package. PayloadInitData.Code reads an argument without a field name, such as
// the request body, under its own name, so that argument is never renamed.
func payloadBuilderVariables(svcn, en string, args []*FlagArgData, pinit *PayloadInitData) map[string]string {
	// These variables are declared by the build_payload template, by the payload
	// initialization code, or next to the variable while its flag is converted.
	reserved := []string{"err", "res", "v", "val"}
	if pinit != nil {
		reserved = append(reserved, pinit.Packages...)
	}
	for _, arg := range args {
		reserved = append(reserved, goifyTerms(svcn, en, arg.Name))
	}
	scope := localname.Scope(reserved...)
	variables := make(map[string]string, len(args))
	for _, arg := range args {
		if arg.FieldName == "" {
			variables[arg.Name] = arg.Name
			continue
		}
		variables[arg.Name] = scope.Unique(arg.Name)
	}
	return variables
}

// renamePayloadInitArgs returns a copy of init whose arguments use the given
// local variables.
func renamePayloadInitArgs(init *PayloadInitData, variables map[string]string) *PayloadInitData {
	if init == nil {
		return nil
	}
	renamed := *init
	renamed.Args = make([]*codegen.InitArgData, len(init.Args))
	for index, arg := range init.Args {
		copied := *arg
		if variable, ok := variables[arg.Name]; ok {
			copied.Name = variable
		}
		renamed.Args[index] = &copied
	}
	return &renamed
}
