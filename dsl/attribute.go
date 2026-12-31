package dsl

import (
	"fmt"

	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

// Attribute describes a field of an object.
//
// An attribute has a name, a type and optionally a default value, an example
// value and validation rules.
//
// The type of an attribute can be one of:
//
// * The primitive types Boolean, Float32, Float64, Int, Int32, Int64, UInt,
// UInt32, UInt64, String or Bytes.
//
// * A user type defined via the Type function.
//
// * An array defined using the ArrayOf function.
//
// * An map defined using the MapOf function.
//
// * An object defined inline using Attribute to define the type fields
// recursively.
//
// * The special type Any to indicate that the attribute may take any of the
// types listed above.
//
// Attribute must appear in ResultType, Type, Attribute or Attributes.
//
// Attribute accepts one to four arguments, the valid usages of the function
// are:
//
//	Attribute(name)       // Attribute of type String with no description, no
//	                      // validation, default or example value
//
//	Attribute(name, fn)   // Attribute of type object with inline field
//	                      // definitions, description, validations, default
//	                      // and/or example value
//
//	Attribute(name, type) // Attribute with no description, no validation,
//	                      // no default or example value
//
//	Attribute(name, type, fn) // Attribute with description, validations,
//	                          // default and/or example value
//
//	Attribute(name, type, description)     // Attribute with no validation,
//	                                       // default or example value
//
//	Attribute(name, type, description, fn) // Attribute with description,
//	                                       // validations, default and/or
//	                                       // example value
//
// Where name is a string indicating the name of the attribute, type specifies
// the attribute type (see above for the possible values), description a string
// providing a human description of the attribute and fn the defining DSL if
// any.
//
// When defining the type inline using Attribute recursively the function takes
// the second form (name and DSL defining the type). The description can be
// provided using the Description function in this case.
//
// Examples:
//
//	Attribute("name")
//
//	Attribute("driver", Person)         // Use type defined with Type function
//
//	Attribute("driver", "Person")       // May also use the type name
//
//	Attribute("name", String, func() {
//	    Pattern("^foo")                 // Adds a validation rule
//	})
//
//	Attribute("driver", Person, func() {
//	    Required("name")                // Add required field to list of
//	})                                  // fields already required in Person
//
//	Attribute("name", String, func() {
//	    Default("bob")                  // Sets a default value
//	})
//
//	Attribute("name", String, "name of driver") // Sets a description
//
//	Attribute("age", Int32, "description", func() {
//	    Minimum(2)                       // Sets both a description and
//	                                     // validations
//	})
//
// The definition below defines an attribute inline. The resulting type
// is an object with three attributes "name", "age" and "child". The "child"
// attribute is itself defined inline and has one child attribute "name".
//
//	Attribute("driver", func() {           // Define type inline
//	    Description("Composite attribute") // Set description
//
//	    Attribute("name", String)          // Child attribute
//	    Attribute("age", Int32, func() {   // Another child attribute
//	        Description("Age of driver")
//	        Default(42)
//	        Minimum(2)
//	    })
//	    Attribute("child", func() {        // Defines a child attribute
//	        Attribute("name", String)      // Grand-child attribute
//	        Required("name")
//	    })
//
//	    Required("name", "age")            // List required attributes
//	})
func Attribute(name string, args ...any) {
	var parent *expr.AttributeExpr
	switch def := eval.Current().(type) {
	case *expr.AttributeExpr:
		parent = def
	case expr.CompositeExpr:
		parent = def.Attribute()
	default:
		eval.IncompatibleDSL()
		return
	}
	if parent == nil {
		eval.ReportError("invalid syntax, attribute %#v has no parent", name)
		return
	}
	if parent.Type == nil {
		parent.Type = &expr.Object{}
	}
	if _, ok := parent.Type.(*expr.Object); !ok {
		if _, ok := parent.Type.(*expr.Union); !ok {
			eval.ReportError("can't define child attribute %#v on attribute of type %s %T", name, parent.Type.Name(), parent.Type)
			return
		}
	}

	var attr *expr.AttributeExpr
	{
		if ref := parent.Find(name); ref != nil {
			attr = expr.DupAttForDSL(ref)
		}

		dataType, description, fn := parseAttributeArgs(attr, args...)
		if attr != nil {
			if description != "" {
				attr.Description = description
			}
			if dataType != nil {
				// A Go type override from a non-object value does not apply to its
				// object replacement. The DSL below can still set metadata on it.
				if _, custom := attr.Meta["struct:field:type"]; custom && expr.IsObject(dataType) && !expr.IsObject(attr.Type) {
					delete(attr.Meta, "struct:field:type")
				}
				attr.Type = dataType
			}
		} else {
			attr = &expr.AttributeExpr{
				Type:        dataType,
				Description: description,
			}
		}
		if fn != nil {
			eval.Execute(fn, attr)
		}
		if attr.Type == nil {
			// DSL did not contain an "Attribute" declaration
			attr.Type = expr.String
		}
	}

	if obj, ok := parent.Type.(*expr.Object); ok {
		attr.Type = emptyAsObject(attr.Type)
		obj.Set(name, attr)
		return
	}
	union := parent.Type.(*expr.Union)
	if _, ok := attr.Type.(expr.UserType); !ok {
		att := expr.DupAttShallow(attr)
		attr.Type = &expr.UserTypeExpr{AttributeExpr: att, TypeName: union.TypeName + expr.Title(name)}
	}
	// Empty already supplies a branch with an anonymous Go type. Keep the
	// branch anonymous while giving its expression an ordinary object body.
	attr.Type = emptyAsObject(attr.Type)
	union.Values = append(union.Values, &expr.NamedAttributeExpr{Name: name, Attribute: attr})
}

// Field is syntactic sugar to define an attribute that defines a tag, e.g. for
// protobuf.  The result is the same as calling Attribute with the "rpc:tag"
// meta set with the value of the first argument.
//
// Field can appear wherever Attribute can.
//
// Field takes the same arguments as Attribute with the addition of the tag
// value as first argument.
//
// Example:
//
//	Field(1, "ID", String, func() {
//	    Pattern("[0-9]+")
//	})
func Field(tag any, name string, args ...any) {
	fn := func() { Meta("rpc:tag", fmt.Sprintf("%v", tag)) }
	if len(args) > 0 {
		if d, ok := args[len(args)-1].(func()); ok {
			old := fn
			fn = func() { d(); old() }
			args = args[:len(args)-1]
		}
	}
	Attribute(name, append(args, fn)...)
}

// OneOf creates a union type from a name and a list of attributes.
//
// OneOf may be used wherever Attribute can.
//
// Meta("oneof:json:flatten") writes object branch fields beside the
// discriminator selected by Meta("oneof:type:field"), which defaults to "type".
// All branches must be objects and cannot contain the discriminator JSON name.
// This mapping cannot be combined with Meta("oneof:value:field").
// Without this metadata, JSON keeps the discriminator and nested value fields.
// Meta("oneof:json:untagged") writes the branch value directly. Each branch must
// have a different JSON kind: string, number, boolean, array, or object. Designs
// with overlapping kinds or another JSON mapping fail expression validation.
//
// For gRPC, array and map branches use a protobuf message with one collection
// field. The generated service union keeps the authored array or map type. A
// selected empty collection is valid unless its validation rules reject it.
//
// OneOf takes a name as first argument, a description as optional second
// argument and a function that lists the union types as last argument.
//
// Example:
//
//	var PetOwner = Type("PetOwner", func() {
//	    Name("name", String)
//	    OneOf("pet", "Owner's pet", func() {
//	        Attribute("cat", Cat, "Cats are cool")
//	        Attribute("dog", Dog, "Dogs are cool too")
//	    })
//	})
func OneOf(name string, args ...any) {
	if len(args) == 0 {
		eval.TooFewArgError()
		return
	}
	if len(args) > 2 {
		eval.TooManyArgError()
		return
	}
	fn, ok := args[len(args)-1].(func())
	if !ok {
		eval.InvalidArgError("function", args[len(args)-1])
	}
	var desc string
	if len(args) > 1 {
		desc, ok = args[0].(string)
		if !ok {
			eval.InvalidArgError("string", args[0])
		}
	}
	Attribute(name, &expr.Union{TypeName: name}, desc, fn)

	// Extract and validate oneof:type:field and oneof:value:field meta tags
	var parent *expr.AttributeExpr
	switch def := eval.Current().(type) {
	case *expr.AttributeExpr:
		parent = def
	case expr.CompositeExpr:
		parent = def.Attribute()
	default:
		return
	}
	if parent == nil {
		return
	}

	// Find the union attribute we just created
	attr := parent.Find(name)
	if attr == nil || attr.Meta == nil {
		return
	}

	union, ok := attr.Type.(*expr.Union)
	if !ok {
		return
	}
	if values, ok := attr.Meta["oneof:json:untagged"]; ok {
		if len(values) != 0 {
			eval.ReportError("oneof:json:untagged meta takes no values")
			return
		}
		union.Untagged = true
	}

	if values, ok := attr.Meta["oneof:json:flatten"]; ok {
		if len(values) != 0 {
			eval.ReportError("oneof:json:flatten meta takes no values")
			return
		}
		union.Flatten = true
		if _, ok := attr.Meta["oneof:value:field"]; ok {
			eval.ReportError("oneof:json:flatten cannot be combined with oneof:value:field")
			return
		}
	}

	// Extract type key from meta
	if typeKeys, ok := attr.Meta["oneof:type:field"]; ok && len(typeKeys) > 0 {
		typeKey := typeKeys[0]
		if typeKey == "" {
			eval.ReportError("oneof:type:field meta cannot be empty")
			return
		}
		union.TypeKey = typeKey
	}

	// Extract value key from meta
	if valueKeys, ok := attr.Meta["oneof:value:field"]; ok && len(valueKeys) > 0 {
		valueKey := valueKeys[0]
		if valueKey == "" {
			eval.ReportError("oneof:value:field meta cannot be empty")
			return
		}
		union.ValueKey = valueKey
	}

	// Validate that type and value keys are different
	if union.TypeKey != "" && union.ValueKey != "" && union.TypeKey == union.ValueKey {
		eval.ReportError("oneof:type:field and oneof:value:field cannot be the same (%q)", union.TypeKey)
	}
}

// Default sets the default value for an attribute.
//
// Default must appear in an Attribute DSL.
//
// Default takes one parameter: the default value.
//
// Defaults must satisfy the attribute's schema, including nested validation
// rules. With Meta("struct:field:type", ...), the value may use a different Go
// name if its primitive representation is compatible with the schema. Numeric
// bounds are checked before conversion. The original value is retained for
// serialization, and the generated Go compiler checks the custom target type.
func Default(def any) {
	a, ok := eval.Current().(*expr.AttributeExpr)
	if !ok {
		eval.IncompatibleDSL()
		return
	}
	if def == nil {
		eval.ReportError("default value must not be nil")
		return
	}
	a.SetDefault(def)
}

// Example provides an example value for a type, a parameter, a header or any
// attribute. Example supports two syntaxes: one syntax accepts two arguments
// where the first argument is a summary describing the example and the second a
// value provided directly or via a DSL which may also specify a long
// description. The second syntax accepts a single argument and is equivalent to
// using the first syntax where the summary is the string "default". When using
// a DSL the Value function can be used to provide the example value.
//
// If no example is explicitly provided in an attribute expression then a random
// example is generated unless the "openapi:example" meta is set to "false".
// See Meta.
//
// Example must appear in a Attributes, Attribute, Params, Param, Headers or
// Header DSL.
//
// Example takes one or two arguments: an optional summary and the example value
// or defining DSL.
//
// Examples:
//
//	Params(func() {
//	    Param("ZipCode:zip-code", String, "Zip code filter", func() {
//	        Example("Santa Barbara", "93111")
//	        Example("93117") // same as Example("default", "93117")
//	    })
//	})
//
//	Attributes(func() {
//	    Attribute("ID", Int64, "ID is the unique bottle identifier")
//	    Example("The first bottle", func() {
//	        Description("This bottle has an ID set to 1")
//	        Value(Val{"ID": 1})
//	    })
//	    Example("Another bottle", func() {
//	        Description("This bottle has an ID set to 5")
//	        Value(Val{"ID": 5})
//	    })
//	})
func Example(args ...any) {
	if len(args) == 0 {
		eval.TooFewArgError()
		return
	}
	if len(args) > 2 {
		eval.TooManyArgError()
		return
	}
	var (
		summary string
		arg     any
	)
	if len(args) == 1 {
		summary = "default"
		arg = args[0]
	} else {
		var ok bool
		summary, ok = args[0].(string)
		if !ok {
			eval.InvalidArgError("summary (string)", args[0])
			return
		}
		arg = args[1]
	}
	a, ok := eval.Current().(*expr.AttributeExpr)
	if !ok {
		eval.IncompatibleDSL()
		return
	}
	file, line := eval.DSLCallLocation()
	ex := &expr.ExampleExpr{Summary: summary, File: file, Line: line}
	if dsl, ok := arg.(func()); ok {
		eval.Execute(dsl, ex)
	} else {
		ex.Value = arg
	}
	if ex.Value == nil {
		eval.ReportError("example value is missing")
		return
	}
	a.UserExamples = append(a.UserExamples, ex)
}

func parseAttributeArgs(baseAttr *expr.AttributeExpr, args ...any) (expr.DataType, string, func()) {
	var (
		dataType    expr.DataType
		description string
		fn          func()
		ok          bool
	)

	parseDataType := func(expected string, index int) {
		if name, ok2 := args[index].(string); ok2 {
			// Lookup type by name
			if dataType = expr.Root.UserType(name); dataType == nil {
				eval.InvalidArgError(expected, args[index])
			}
			return
		}
		if dataType, ok = args[index].(expr.DataType); !ok {
			eval.InvalidArgError(expected, args[index])
		}
	}
	parseDescription := func(expected string, index int) {
		if description, ok = args[index].(string); !ok {
			eval.InvalidArgError(expected, args[index])
		}
	}
	parseDSL := func(index int, success, failure func()) {
		if fn, ok = args[index].(func()); ok {
			success()
			return
		}
		failure()
	}

	success := func() {}

	switch len(args) {
	case 0:
		if baseAttr != nil {
			dataType = baseAttr.Type
		} else {
			dataType = expr.String
		}
	case 1:
		success = func() {
			if baseAttr != nil {
				dataType = baseAttr.Type
			}
		}
		parseDSL(0, success, func() { parseDataType("type, type name or func()", 0) })
	case 2:
		parseDataType("type or type name", 0)
		parseDSL(1, success, func() { parseDescription("string or func()", 1) })
	case 3:
		parseDataType("type or type name", 0)
		parseDescription("string", 1)
		parseDSL(2, success, func() { eval.InvalidArgError("func()", args[2]) })
	default:
		eval.TooManyArgError()
	}

	return dataType, description, fn
}
