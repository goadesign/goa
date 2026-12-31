package dsl

import (
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

var (
	// ErrorResultIdentifier is the result type identifier used for error
	// responses.
	ErrorResultIdentifier = expr.ErrorResultIdentifier

	// ErrorResult is the built-in result type for error responses.
	ErrorResult = expr.ErrorResult
)

// Type defines a user type. A user type has a unique name and may be an alias
// to an existing type or may describe a completely new type using a list of
// attributes (object fields). Attribute types may themselves be user type.
// When a user type is defined as an alias to another type it may define
// additional validations - for example if a user type which is an alias of
// String may define a validation pattern that all instances of the type
// must match.
//
// Type is a top level definition.
//
// Type takes two or three arguments: the first argument is the name of the type.
// The name must be unique. The second argument is either another type or a
// function. If the second argument is a type then there may be a function passed
// as third argument.
//
// Example:
//
//	// simple alias
//	var MyString = Type("MyString", String)
//
//	// alias with description and additional validation
//	var Hostname = Type("Hostname", String, func() {
//	    Description("A host name")
//	    Format(FormatHostname)
//	})
//
//	// new type
//	var SumPayload = Type("SumPayload", func() {
//	    Description("Type sent to add method")
//
//	    Attribute("a", String)                 // string attribute "a"
//	    Attribute("b", Int32, "operand")       // attribute with description
//	    Attribute("operands", ArrayOf(Int32))  // array attribute
//	    Attribute("ops", MapOf(String, Int32)) // map attribute
//	    Attribute("c", SumMod)                 // attribute using user type
//	    Attribute("len", Int64, func() {       // attribute with validation
//	        Minimum(1)
//	    })
//
//	    Required("a")                          // Required attributes
//	    Required("b", "c")
//	})
func Type(name string, args ...any) expr.UserType {
	if len(args) > 2 {
		eval.TooManyArgError()
		return nil
	}
	if t := expr.Root.UserType(name); t != nil {
		eval.ReportError("type %#v defined twice", name)
		return nil
	}

	if _, ok := eval.Current().(eval.TopExpr); !ok {
		eval.IncompatibleDSL()
		return nil
	}

	var (
		base expr.DataType
		fn   func()
	)
	if len(args) == 0 {
		// Make Type behave like Attribute
		args = []any{expr.String}
	}
	switch a := args[0].(type) {
	case expr.DataType:
		base = a
		if len(args) == 2 {
			d, ok := args[1].(func())
			if !ok {
				eval.InvalidArgError("function", args[1])
				return nil
			}
			fn = d
		}
	case func():
		base = &expr.Object{}
		fn = a
		if len(args) == 2 {
			eval.TooManyArgError()
			return nil
		}
	default:
		eval.InvalidArgError("type or function", args[0])
		return nil
	}

	t := &expr.UserTypeExpr{
		TypeName: name,
		AttributeExpr: emptyAsObject(&expr.AttributeExpr{
			Type:    base,
			DSLFunc: fn,
			Meta:    expr.MetaExpr{"openapi:typename": []string{name}},
		}),
	}
	expr.Root.Types = append(expr.Root.Types, t)
	return t
}

// ArrayOf creates an array type from its element type.
//
// ArrayOf may be used wherever types can.
// The first argument of ArrayOf is the type of the array elements specified by
// name or by reference.
// The second argument of ArrayOf is an optional function that defines
// validations for the array elements.
//
// Examples:
//
//	var Names = ArrayOf(String, func() {
//	    Pattern("[a-zA-Z]+") // Validates elements of the array
//	})
//
//	var Account = Type("Account", func() {
//	    Attribute("bottles", ArrayOf(Bottle), "Account bottles", func() {
//	        MinLength(1) // Validates array as a whole
//	    })
//	})
//
// Note: CollectionOf and ArrayOf both return array types. CollectionOf returns
// a result type where ArrayOf returns a user type. In general you want to use
// CollectionOf if the argument is a result type and ArrayOf if it is a user
// type.
func ArrayOf(v any, fn ...func()) *expr.Array {
	var t expr.DataType
	var ok bool
	t, ok = v.(expr.DataType)
	if !ok {
		if name, ok := v.(string); ok {
			t = expr.Root.UserType(name)
		}
	}
	// never return nil to avoid panics, errors are reported after DSL execution
	if t == nil {
		eval.ReportError("invalid ArrayOf argument: not a type and not a known user type name")
		return &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}
	}
	if len(fn) > 1 {
		eval.TooManyArgError()
		return &expr.Array{ElemType: &expr.AttributeExpr{Type: expr.String}}
	}
	at := expr.AttributeExpr{Type: t}
	if len(fn) == 1 {
		eval.Execute(fn[0], &at)
	}
	return &expr.Array{ElemType: emptyAsObject(&at)}
}

// ArrayOfRequired creates an array type from its element type where elements
// cannot be null.
//
// ArrayOfRequired may be used wherever types can.
// The first argument is the type of the array elements specified by name or by
// reference.
// The second argument is an optional function that defines validations for the
// array elements.
//
// The difference between ArrayOf and ArrayOfRequired is that ArrayOfRequired
// generates validation code that rejects null elements in the array.
//
// Examples:
//
//	var Names = ArrayOfRequired(String, func() {
//	    Pattern("[a-zA-Z]+") // Validates elements of the array
//	})
//
//	var Account = Type("Account", func() {
//	    Attribute("bottles", ArrayOfRequired(Bottle), "Account bottles", func() {
//	        MinLength(1) // Validates array as a whole
//	    })
//	})
func ArrayOfRequired(v any, fn ...func()) *expr.Array {
	arr := ArrayOf(v, fn...)
	arr.NonNullableElems = true
	return arr
}

// MapOf creates a map from its key and element types.
//
// Supply the key and element types by name or by reference. String keys work
// across transports. gRPC also supports boolean and integer keys, including
// aliases of the supported scalar types. For HTTP and JSON-RPC bodies encoded
// as JSON, use string or integer keys for portability. HTTP bodies encoded
// with gob can also use object keys, including Empty.
//
// Example:
//
//	var Review = Type("Review", func() {
//	    Attribute("ratings", MapOf(String, Int32), "Ratings by bottle ID", func() {
//	        Elem(func() {
//	            Minimum(1)
//	            Maximum(5)
//	        })
//	    })
//	})
func MapOf(k, v any, fn ...func()) *expr.Map {
	var tk, tv expr.DataType
	var ok bool
	tk, ok = k.(expr.DataType)
	if !ok {
		if name, ok := k.(string); ok {
			tk = expr.Root.UserType(name)
		}
	}
	tv, ok = v.(expr.DataType)
	if !ok {
		if name, ok := v.(string); ok {
			tv = expr.Root.UserType(name)
		}
	}
	// never return nil to avoid panics, errors are reported after DSL execution
	if tk == nil {
		eval.ReportError("invalid MapOf key argument: not a type and not a known user type name")
		return &expr.Map{KeyType: &expr.AttributeExpr{Type: expr.String}, ElemType: &expr.AttributeExpr{Type: expr.String}}
	}
	if expr.IsMap(tk) {
		eval.ReportError("invalid MapOf key type: key type must be a primitive, array, or user type")
		return &expr.Map{KeyType: &expr.AttributeExpr{Type: expr.String}, ElemType: &expr.AttributeExpr{Type: expr.String}}
	}
	if tv == nil {
		eval.ReportError("invalid MapOf value argument: not a type and not a known user type name")
		return &expr.Map{KeyType: &expr.AttributeExpr{Type: expr.String}, ElemType: &expr.AttributeExpr{Type: expr.String}}
	}
	if len(fn) > 1 {
		eval.TooManyArgError()
		return &expr.Map{KeyType: &expr.AttributeExpr{Type: expr.String}, ElemType: &expr.AttributeExpr{Type: expr.String}}
	}
	kat := expr.AttributeExpr{Type: tk}
	vat := expr.AttributeExpr{Type: tv}
	m := &expr.Map{KeyType: &kat, ElemType: &vat}
	if len(fn) == 1 {
		mat := expr.AttributeExpr{Type: m}
		eval.Execute(fn[0], &mat)
	}
	m.KeyType = emptyAsObject(m.KeyType)
	m.ElemType = emptyAsObject(m.ElemType)
	return m
}

// Key makes it possible to specify validations for map keys.
//
// Example:
//
//	Attribute("map", MapOf(String, Int), func() {
//	    Key(func() {
//	        Format(FormatDateTime) // map keys are timestamps
//	    })
//	})
func Key(fn func()) {
	at, ok := eval.Current().(*expr.AttributeExpr)
	if !ok {
		eval.IncompatibleDSL()
		return
	}
	if m, ok := at.Type.(*expr.Map); ok {
		eval.Execute(fn, m.KeyType)
		return
	}
	eval.IncompatibleDSL()
}

// Elem makes it possible to specify validations for array and map values.
//
// Example:
//
//	Attribute("array", ArrayOf(Int), func() {
//	    Elem(func() {
//	        Enum(1, 2, 3, 4, 5) // list possible values for array elements
//	    })
//	})
//
//	Attribute("map", MapOf(String, Int), func() {
//	    Elem(func() {
//	        Minimum(1)
//	        Maximum(100)
//	    })
//	})
func Elem(fn func()) {
	at, ok := eval.Current().(*expr.AttributeExpr)
	if !ok {
		eval.IncompatibleDSL()
		return
	}
	switch e := at.Type.(type) {
	case *expr.Array:
		eval.Execute(fn, e.ElemType)
	case *expr.Map:
		eval.Execute(fn, e.ElemType)
	default:
		eval.IncompatibleDSL()
	}
}

// emptyAsObject gives a value declaration its own empty object. The Empty
// singleton represents an omitted method or transport value.
func emptyAsObject(attribute *expr.AttributeExpr) *expr.AttributeExpr {
	if attribute.Type != expr.Empty {
		return attribute
	}
	value := expr.DupAttShallow(attribute)
	value.Type = &expr.Object{}
	return value
}
