package testdata

import (
	. "goa.design/goa/v3/dsl"
)

// The DSL function names follow the following pattern:
//
// Result(Header|Body)(Type)(Required|Default)?DSL
//
// Where Type is the type of the result or result.

var ResultHeaderBoolDSL = func() {
	Service("ServiceHeaderBool", func() {
		Method("MethodHeaderBool", func() {
			Result(func() {
				Attribute("h", Boolean)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderIntDSL = func() {
	Service("ServiceHeaderInt", func() {
		Method("MethodHeaderInt", func() {
			Result(func() {
				Attribute("h", Int)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderInt32DSL = func() {
	Service("ServiceHeaderInt32", func() {
		Method("MethodHeaderInt32", func() {
			Result(func() {
				Attribute("h", Int32)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderInt64DSL = func() {
	Service("ServiceHeaderInt64", func() {
		Method("MethodHeaderInt64", func() {
			Result(func() {
				Attribute("h", Int64)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderUIntDSL = func() {
	Service("ServiceHeaderUInt", func() {
		Method("MethodHeaderUInt", func() {
			Result(func() {
				Attribute("h", UInt)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderUInt32DSL = func() {
	Service("ServiceHeaderUInt32", func() {
		Method("MethodHeaderUInt32", func() {
			Result(func() {
				Attribute("h", UInt32)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderUInt64DSL = func() {
	Service("ServiceHeaderUInt64", func() {
		Method("MethodHeaderUInt64", func() {
			Result(func() {
				Attribute("h", UInt64)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderFloat32DSL = func() {
	Service("ServiceHeaderFloat32", func() {
		Method("MethodHeaderFloat32", func() {
			Result(func() {
				Attribute("h", Float32)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderFloat64DSL = func() {
	Service("ServiceHeaderFloat64", func() {
		Method("MethodHeaderFloat64", func() {
			Result(func() {
				Attribute("h", Float64)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderStringDSL = func() {
	Service("ServiceHeaderString", func() {
		Method("MethodHeaderString", func() {
			Result(func() {
				Attribute("h", String)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderBytesDSL = func() {
	Service("ServiceHeaderBytes", func() {
		Method("MethodHeaderBytes", func() {
			Result(func() {
				Attribute("h", Bytes)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderAnyDSL = func() {
	Service("ServiceHeaderAny", func() {
		Method("MethodHeaderAny", func() {
			Result(func() {
				Attribute("h", Any)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayBoolDSL = func() {
	Service("ServiceHeaderArrayBool", func() {
		Method("MethodHeaderArrayBool", func() {
			Result(func() {
				Attribute("h", ArrayOf(Boolean))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayIntDSL = func() {
	Service("ServiceHeaderArrayInt", func() {
		Method("MethodHeaderArrayInt", func() {
			Result(func() {
				Attribute("h", ArrayOf(Int))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayInt32DSL = func() {
	Service("ServiceHeaderArrayInt32", func() {
		Method("MethodHeaderArrayInt32", func() {
			Result(func() {
				Attribute("h", ArrayOf(Int32))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayInt64DSL = func() {
	Service("ServiceHeaderArrayInt64", func() {
		Method("MethodHeaderArrayInt64", func() {
			Result(func() {
				Attribute("h", ArrayOf(Int64))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayUIntDSL = func() {
	Service("ServiceHeaderArrayUInt", func() {
		Method("MethodHeaderArrayUInt", func() {
			Result(func() {
				Attribute("h", ArrayOf(UInt))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayUInt32DSL = func() {
	Service("ServiceHeaderArrayUInt32", func() {
		Method("MethodHeaderArrayUInt32", func() {
			Result(func() {
				Attribute("h", ArrayOf(UInt32))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayUInt64DSL = func() {
	Service("ServiceHeaderArrayUInt64", func() {
		Method("MethodHeaderArrayUInt64", func() {
			Result(func() {
				Attribute("h", ArrayOf(UInt64))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayFloat32DSL = func() {
	Service("ServiceHeaderArrayFloat32", func() {
		Method("MethodHeaderArrayFloat32", func() {
			Result(func() {
				Attribute("h", ArrayOf(Float32))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayFloat64DSL = func() {
	Service("ServiceHeaderArrayFloat64", func() {
		Method("MethodHeaderArrayFloat64", func() {
			Result(func() {
				Attribute("h", ArrayOf(Float64))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayStringDSL = func() {
	Service("ServiceHeaderArrayString", func() {
		Method("MethodHeaderArrayString", func() {
			Result(func() {
				Attribute("h", ArrayOf(String))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayBytesDSL = func() {
	Service("ServiceHeaderArrayBytes", func() {
		Method("MethodHeaderArrayBytes", func() {
			Result(func() {
				Attribute("h", ArrayOf(Bytes))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayAnyDSL = func() {
	Service("ServiceHeaderArrayAny", func() {
		Method("MethodHeaderArrayAny", func() {
			Result(func() {
				Attribute("h", ArrayOf(Any))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderBoolDefaultDSL = func() {
	Service("ServiceHeaderBoolDefault", func() {
		Method("MethodHeaderBoolDefault", func() {
			Result(func() {
				Attribute("h", Boolean, func() {
					Default(true)
				})
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderBoolRequiredDefaultDSL = func() {
	Service("ServiceHeaderBoolRequiredDefault", func() {
		Method("MethodHeaderBoolRequiredDefault", func() {
			Result(func() {
				Attribute("h", Boolean, func() {
					Default(true)
				})
				Required("h")
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderStringDefaultDSL = func() {
	Service("ServiceHeaderStringDefault", func() {
		Method("MethodHeaderStringDefault", func() {
			Result(func() {
				Attribute("h", func() {
					Default("def")
				})
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderStringRequiredDefaultDSL = func() {
	Service("ServiceHeaderStringRequiredDefault", func() {
		Method("MethodHeaderStringRequiredDefault", func() {
			Result(func() {
				Attribute("h", func() {
					Default("def")
				})
				Required("h")
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayBoolDefaultDSL = func() {
	Service("ServiceHeaderArrayBoolDefault", func() {
		Method("MethodHeaderArrayBoolDefault", func() {
			Result(func() {
				Attribute("h", ArrayOf(Boolean), func() {
					Default([]bool{true, false})
				})
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayBoolRequiredDefaultDSL = func() {
	Service("ServiceHeaderArrayBoolRequiredDefault", func() {
		Method("MethodHeaderArrayBoolRequiredDefault", func() {
			Result(func() {
				Attribute("h", ArrayOf(Boolean), func() {
					Default([]bool{true, false})
				})
				Required("h")
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayStringDefaultDSL = func() {
	Service("ServiceHeaderArrayStringDefault", func() {
		Method("MethodHeaderArrayStringDefault", func() {
			Result(func() {
				Attribute("h", ArrayOf(String), func() {
					Default([]string{"foo", "bar"})
				})
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderArrayStringRequiredDefaultDSL = func() {
	Service("ServiceHeaderArrayStringRequiredDefault", func() {
		Method("MethodHeaderArrayStringRequiredDefault", func() {
			Result(func() {
				Attribute("h", ArrayOf(String), func() {
					Default([]string{"foo", "bar"})
				})
				Required("h")
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultBodyStringDSL = func() {
	Service("ServiceBodyString", func() {
		Method("MethodBodyString", func() {
			Result(func() {
				Attribute("b", String)
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyObjectDSL = func() {
	Service("ServiceBodyObject", func() {
		Method("MethodBodyObject", func() {
			Result(func() {
				Attribute("b", String)
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyObjectHeaderDSL = func() {
	Service("ServiceBodyObjectHeader", func() {
		Method("MethodBodyObjectHeader", func() {
			Result(func() {
				Attribute("a", String)
				Attribute("b", String)
			})
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("b:Authorization")
				})
			})
		})
	})
}

var ResultBodyUserRequiredDSL = func() {
	var Bod = Type("body", func() {
		Attribute("a")
		Required("a")
	})
	Service("ServiceBodyUserRequired", func() {
		Method("MethodBodyUserRequired", func() {
			Result(func() {
				Attribute("body", Bod)
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Body("body")
				})
			})
		})
	})
}

var ResultBodyUserDSL = func() {
	var ResultType = Type("ResultType", func() {
		Attribute("a", String)
	})
	Service("ServiceBodyUser", func() {
		Method("MethodBodyUser", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyUnionDSL = func() {
	var Union = Type("Union", func() {
		OneOf("Vals", func() {
			Attribute("String", String)
			Attribute("Int", Int)
		})
	})
	Service("ServiceBodyUnion", func() {
		Method("MethodBodyUnion", func() {
			Result(Union)
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultTypeValidateDSL = func() {
	var ResultType = Type("ResultType", func() {
		Attribute("a", String, func() {
			MinLength(5)
		})
	})
	Service("ServiceResultTypeValidate", func() {
		Method("MethodResultTypeValidate", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyMultipleViewsDSL = func() {
	var ResultType = ResultType("ResultTypeMultipleViews", func() {
		Attribute("a", String)
		Attribute("b", String)
		Attribute("c", String)
		View("default", func() {
			Attribute("a")
			Attribute("b")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("c")
		})
	})
	Service("ServiceBodyMultipleView", func() {
		Method("MethodBodyMultipleView", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("c:Location")
				})
			})
		})
	})
}

var ResultBodyCollectionDSL = func() {
	var RT = ResultType("ResultTypeCollection", func() {
		Attributes(func() {
			Attribute("a", String)
			Attribute("b", String)
			Attribute("c", String)
		})
		View("default", func() {
			Attribute("a")
			Attribute("b")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("c")
		})
	})
	Service("ServiceBodyCollection", func() {
		Method("MethodBodyCollection", func() {
			Result(CollectionOf(RT))
			HTTP(func() {
				POST("/")
				Response(StatusOK)
			})
		})
	})
}

var ResultBodyCollectionExplicitViewDSL = func() {
	var RT = ResultType("ResultTypeCollection", func() {
		Attributes(func() {
			Attribute("a", String)
			Attribute("b", String)
			Attribute("c", String)
		})
		View("default", func() {
			Attribute("a")
			Attribute("b")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("c")
		})
	})
	Service("ServiceBodyCollectionExplicitView", func() {
		Method("MethodBodyCollectionExplicitView", func() {
			Result(CollectionOf(RT), func() {
				View("tiny")
			})
			HTTP(func() {
				POST("/")
				Response(StatusOK)
			})
		})
	})
}

var ResultWithResultCollectionDSL = func() {
	var RT = ResultType("RT", func() {
		Attributes(func() {
			Attribute("x", String, func() {
				MinLength(5)
			})
		})
	})
	var ResultType = ResultType("ResultType", func() {
		Attributes(func() {
			Attribute("x", CollectionOf(RT))
		})
	})
	Service("ServiceResultWithResultCollection", func() {
		Method("MethodResultWithResultCollection", func() {
			Result(func() {
				Attribute("a", ResultType)
			})
			HTTP(func() {
				POST("/")
				Response(StatusOK)
			})
		})
	})
}

// ResultTypeSiblingUserTypeFieldsDSL defines a result type with sibling fields (a, b)
// that both reference the same named type (UserType). This tests the projection cache
// fix for a bug where sibling fields were sharing the same AttributeExpr pointer,
// causing metadata (descriptions and JSON tags) to leak between them.
var ResultTypeSiblingUserTypeFieldsDSL = func() {
	var UserType = Type("UserType", func() {
		Attribute("u", Int)
	})

	var RT = ResultType("ResultTypeSibling", func() {
		Attribute("a", UserType, "Attribute A", func() {
			Meta("struct:tag:json", "a")
		})
		Attribute("b", UserType, "Attribute B", func() {
			Meta("struct:tag:json", "b")
		})
	})

	Service("ServiceResultUserTypeSibling", func() {
		Method("MethodResultUserTypeSibling", func() {
			Result(RT)
			HTTP(func() {
				GET("/")
			})
		})
	})
}

// ResultTypeCollectionSiblingUserTypeFieldsDSL defines a result type collection with
// sibling fields (a, b) that both reference the same named type (UserType). This tests
// the fix for a bug where sibling fields were sharing the same AttributeExpr pointer,
// causing metadata (descriptions and JSON tags) to leak between them.
var ResultTypeCollectionSiblingUserTypeFieldsDSL = func() {
	var UserType = Type("UserType", func() {
		Attribute("u", Int)
	})

	var RT = ResultType("ResultTypeSiblingCollection", func() {
		Attribute("a", UserType, "Attribute A", func() {
			Meta("struct:tag:json", "a")
		})
		Attribute("b", UserType, "Attribute B", func() {
			Meta("struct:tag:json", "b")
		})
	})

	Service("ServiceResultCollectionUserTypeSibling", func() {
		Method("MethodResultCollectionUserTypeSibling", func() {
			Result(CollectionOf(RT))
			HTTP(func() {
				GET("/")
			})
		})
	})
}

// ResultTypeNestedUserTypeFieldsDSL defines a result type and a nested user type
// (Wrapper) that both have a field named "a" of the same type (UserType). This tests
// that the projection cache keys projected types rather than field attributes so
// that same-named fields in different parent types do not share metadata
// (descriptions and JSON tags).
var ResultTypeNestedUserTypeFieldsDSL = func() {
	var UserType = Type("UserType", func() {
		Attribute("u", Int)
	})

	var Wrapper = Type("Wrapper", func() {
		Attribute("a", UserType, "Inner A", func() {
			Meta("struct:tag:json", "inner_a")
		})
	})

	var RT = ResultType("ResultTypeNested", func() {
		Attribute("a", UserType, "Outer A", func() {
			Meta("struct:tag:json", "outer_a")
		})
		Attribute("nested", Wrapper)
	})

	Service("ServiceResultUserTypeNested", func() {
		Method("MethodResultUserTypeNested", func() {
			Result(RT)
			HTTP(func() {
				GET("/")
			})
		})
	})
}

// ResultDefaultResponseBeforeTagsDSL defines a default response before two
// tagged responses. Generated encoders must test the tags in authored order
// before using the default.
var ResultDefaultResponseBeforeTagsDSL = func() {
	Service("ServiceResponseOrder", func() {
		Method("MethodResponseOrder", func() {
			Result(func() {
				Attribute("first", String)
				Attribute("second", String)
				Attribute("value", String)
			})
			HTTP(func() {
				POST("/")
				Response(StatusOK)
				Response(StatusAccepted, func() {
					Tag("first", "match")
				})
				Response(StatusCreated, func() {
					Tag("second", "match")
				})
			})
		})
	})
}

// ResultTypeRequiredUserTypeArrayDSL defines a result type with a required
// array of a user type. Generating the response body constructor must spell the
// element type with the field context: the result type selects a view that does
// not apply to its nested types.
var ResultTypeRequiredUserTypeArrayDSL = func() {
	var Elem = Type("Elem", func() {
		Attribute("a", String)
	})

	var RT = ResultType("application/vnd.goa.required.array", func() {
		Attributes(func() {
			Attribute("items", ArrayOf(Elem))
			Required("items")
		})
	})

	Service("ServiceResultRequiredUserTypeArray", func() {
		Method("MethodResultRequiredUserTypeArray", func() {
			Result(RT)
			HTTP(func() {
				GET("/")
			})
		})
	})
}

// ResultTypeRequiredNestedArrayDSL defines a result type with a required array
// of arrays of a user type. The element of the outer array is itself an array,
// so the element type is spelled through one more level of nesting.
var ResultTypeRequiredNestedArrayDSL = func() {
	var Elem = Type("NestedElem", func() {
		Attribute("a", String)
	})

	var RT = ResultType("application/vnd.goa.required.nested.array", func() {
		Attributes(func() {
			Attribute("items", ArrayOf(ArrayOf(Elem)))
			Required("items")
		})
	})

	Service("ServiceResultRequiredNestedArray", func() {
		Method("MethodResultRequiredNestedArray", func() {
			Result(RT)
			HTTP(func() {
				GET("/")
			})
		})
	})
}

// ResultTypeMultipleViewsRequiredArrayDSL defines a result type with explicit
// views and a required array of a user type. The response body is built for a
// named view, so the view must not leak into the element type.
var ResultTypeMultipleViewsRequiredArrayDSL = func() {
	var Elem = Type("ViewedElem", func() {
		Attribute("a", String)
	})

	var RT = ResultType("application/vnd.goa.viewed.required.array", func() {
		Attributes(func() {
			Attribute("items", ArrayOf(Elem))
			Attribute("name", String)
			Required("items")
		})
		View("default", func() {
			Attribute("items")
			Attribute("name")
		})
		View("tiny", func() {
			Attribute("items")
		})
	})

	Service("ServiceResultViewedRequiredArray", func() {
		Method("MethodResultViewedRequiredArray", func() {
			Result(RT)
			HTTP(func() {
				GET("/")
			})
		})
	})
}

var ResultWithCustomPkgTypeDSL = func() {
	var Foo = Type("Foo", func() {
		Meta("struct:pkg:path", "foo")
		Attribute("bar", String)
	})

	Service("ServiceResultWithCustomPkgTypeDSL", func() {
		Method("MethodResultWithCustomPkgTypeDSL", func() {
			Payload(Foo)
			Result(Foo)

			HTTP(func() {
				GET("/")
			})
		})
	})
}

var EmbeddedCustomPkgTypeDSL = func() {
	var Foo = Type("Foo", func() {
		Meta("struct:pkg:path", "foo")
		Attribute("bar", String)
	})

	var ContainedFoo = Type("ContainedFoo", func() {
		Attribute("Foo", Foo)
	})

	Service("ServiceResultWithEmbeddedCustomPkgTypeDSL", func() {
		Method("MethodResultWithEmbeddedCustomPkgTypeDSL", func() {
			Payload(ContainedFoo)
			Result(ContainedFoo)

			HTTP(func() {
				GET("/")
			})
		})
	})
}

var ArrayAliasExtendedDSL = func() {
	var Foo = Type("Foo", String)

	var Extension = Type("Extension", func() {
		Attribute("Foo", Foo)
	})

	var ResultType = Type("ResultType", func() {
		Extend(Extension)
	})

	var _ = Service("FooService", func() {
		Method("FooMethod", func() {
			Payload(ArrayOf(ResultType))
			Result(ArrayOf(ResultType))
			HTTP(func() {
				GET("/")
			})
		})
	})

}

var ExtensionWithAliasDSL = func() {
	var Bar = Type("Bar", func() {
		Attribute("Bar", UInt)
		Required("Bar")
	})

	var TypeWithAlias = Type("TypeWithAlias", func() {
		Attribute("Bar", Bar)
	})

	var Extension = Type("Extension", func() {
		Extend(TypeWithAlias)
	})

	var ResultType = Type("ResultType", func() {
		Attribute("Extension", Extension)
	})

	var _ = Service("FooService", func() {
		Method("FooMethod", func() {
			Payload(ArrayOf(ResultType))
			Result(ArrayOf(ResultType))
			HTTP(func() {
				GET("/")
			})
		})
	})
}

// ResultPrimitiveArrayHeaderDSL defines a result whose whole value is an array
// carried by one response header. No type in the service has a name, so the
// generated client codec does not import the service package.
var ResultPrimitiveArrayHeaderDSL = func() {
	Service("ServiceResultPrimitiveArrayHeader", func() {
		Method("MethodResultPrimitiveArrayHeader", func() {
			Result(ArrayOf(Int))
			HTTP(func() {
				GET("/")
				Response(StatusNoContent, func() {
					Header("sizes:X-Sizes")
					Body(Empty)
				})
			})
		})
	})
}

// ErrorPrimitiveArrayHeaderDSL defines an error whose whole value is an array
// carried by one response header.
var ErrorPrimitiveArrayHeaderDSL = func() {
	Service("ServiceErrorPrimitiveArrayHeader", func() {
		Method("MethodErrorPrimitiveArrayHeader", func() {
			Error("invalid_lines", ArrayOf(Int))
			HTTP(func() {
				GET("/")
				Response("invalid_lines", StatusBadRequest, func() {
					Header("lines:X-Lines")
					Body(Empty)
				})
			})
		})
	})
}

var EmptyErrorResponseBodyDSL = func() {
	Service("ServiceEmptyErrorResponseBody", func() {
		Method("MethodEmptyErrorResponseBody", func() {
			Error("internal_error")
			Error("not_found", String)
			HTTP(func() {
				HEAD("/")
				Response(StatusOK)
				Response("internal_error", StatusInternalServerError, func() {
					Body(Empty)
					Header("name:Error-Name")
				})
				Response("not_found", StatusNotFound, func() {
					Body(Empty)
					Header("in-header")
				})
			})
		})
	})
}

var WithErrorCustomPkgDSL = func() {
	var CustomError = Type("CustomError", func() {
		Meta("struct:pkg:path", "custom")
		ErrorName("name")
		Required("name")
	})
	Service("ServiceWithErrorCustomPkg", func() {
		Method("MethodWithErrorCustomPkg", func() {
			Error("error_name", CustomError)
			HTTP(func() {
				GET("/")
				Response("error_name", StatusBadRequest)
			})
		})
	})
}

var EmptyCustomErrorResponseBodyDSL = func() {
	var ErrorType = Type("Error", func() {
		Attribute("err", String)
	})
	Service("ServiceEmptyCustomErrorResponseBody", func() {
		Method("MethodEmptyCustomErrorResponseBody", func() {
			Error("internal_error", ErrorType)
			HTTP(func() {
				HEAD("/")
				Response(StatusOK)
				Response("internal_error", StatusInternalServerError, func() {
					Body(Empty)
				})
			})
		})
	})
}

var ErrorBodyAttributeResponseDSL = func() {
	var ErrorType = Type("SelectedError", func() {
		Attribute("detail", String)
		Required("detail")
	})
	Service("ServiceErrorBodyAttributeResponse", func() {
		Method("MethodErrorBodyAttributeResponse", func() {
			Error("selected", ErrorType)
			HTTP(func() {
				GET("/")
				Response(StatusOK)
				Response("selected", StatusBadRequest, func() {
					Body("detail")
				})
			})
		})
	})
}

var ResultWithResultViewDSL = func() {
	var RT = ResultType("RT", func() {
		Attributes(func() {
			Attribute("x")
		})
	})
	var ResultType = ResultType("ResultType", func() {
		Attributes(func() {
			Attribute("name")
			Attribute("rt", RT)
		})
		View("full", func() {
			Attribute("name")
			Attribute("rt")
		})
		View("default", func() {
			Attribute("name")
		})
	})
	Service("ServiceResultWithResultView", func() {
		Method("MethodResultWithResultView", func() {
			Result(ResultType, func() {
				View("full")
			})
			HTTP(func() {
				POST("/")
				Response(StatusOK)
			})
		})
	})
}

var EmptyBodyResultMultipleViewsDSL = func() {
	var ResultType = ResultType("ResultTypeMultipleViews", func() {
		Attribute("a", String)
		Attribute("b", String)
		Attribute("c", String)
		View("default", func() {
			Attribute("a")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("c")
		})
	})
	Service("ServiceEmptyBodyResultMultipleView", func() {
		Method("MethodEmptyBodyResultMultipleView", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("c:Location")
					Body(Empty)
				})
			})
		})
	})
}

// ExplicitBodyPrimitiveResultDefaultViewDSL sets the response body to one
// attribute of a result type that declares no view. The body is an attribute of
// the result, so no view projection applies to it.
var ExplicitBodyPrimitiveResultDefaultViewDSL = func() {
	var ResultType = ResultType("ResultTypeDefaultView", func() {
		Attribute("a", String, func() {
			MinLength(5)
		})
		Attribute("b", String)
	})
	Service("ServiceExplicitBodyPrimitiveResultDefaultView", func() {
		Method("MethodExplicitBodyPrimitiveResultDefaultView", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("b:Location")
					Body("a")
				})
			})
		})
	})
}

var ExplicitBodyPrimitiveResultMultipleViewsDSL = func() {
	var ResultType = ResultType("ResultTypeMultipleViews", func() {
		Attribute("a", String, func() {
			MinLength(5)
		})
		Attribute("b", String)
		Attribute("c", String)
		View("default", func() {
			Attribute("a")
			Attribute("b")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("a")
			Attribute("c")
		})
	})
	Service("ServiceExplicitBodyPrimitiveResultMultipleView", func() {
		Method("MethodExplicitBodyPrimitiveResultMultipleView", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("c:Location")
					Body("a")
				})
			})
		})
	})
}

var ExplicitBodyUserResultMultipleViewsDSL = func() {
	var UserType = Type("UserType", func() {
		Attribute("x", String)
		Attribute("y", Int)
	})
	var ResultType = ResultType("ResultTypeMultipleViews", func() {
		Attribute("a", UserType)
		Attribute("b", String)
		Attribute("c", String)
		View("default", func() {
			Attribute("a")
			Attribute("b")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("a")
			Attribute("c")
		})
	})
	Service("ServiceExplicitBodyUserResultMultipleView", func() {
		Method("MethodExplicitBodyUserResultMultipleView", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("c:Location")
					Body("a")
				})
			})
		})
	})
}

var ExplicitBodyUserResultObjectDSL = func() {
	var UserType = Type("UserType", func() {
		Attribute("x", String)
		Attribute("y", Int)
	})
	var ResultType = ResultType("ResultType", func() {
		Attribute("a", UserType)
		Attribute("b", String)
		Attribute("c", String)
	})
	Service("ServiceExplicitBodyUserResultObject", func() {
		Method("MethodExplicitBodyUserResultObject", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("c:Location")
					Header("b:Content-Type")
					Body(func() {
						Attribute("a")
					})
				})
			})
		})
	})
}

var ExplicitBodyUserResultObjectMultipleViewDSL = func() {
	var UserType = Type("UserType", func() {
		Attribute("x", String)
		Attribute("y", Int)
	})
	var ResultType = ResultType("ResultTypeMultipleViews", func() {
		Attribute("a", UserType)
		Attribute("b", String)
		Attribute("c", String)
		View("default", func() {
			Attribute("a")
			Attribute("b")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("a")
			Attribute("c")
		})
	})
	Service("ServiceExplicitBodyUserResultObjectMultipleView", func() {
		Method("MethodExplicitBodyUserResultObjectMultipleView", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("c:Location")
					Body(func() {
						Attribute("a")
					})
				})
			})
		})
	})
}

var ExplicitBodyResultCollectionDSL = func() {
	var ResultType = ResultType("ResultType", func() {
		Attributes(func() {
			Attribute("x", String, func() {
				MinLength(5)
			})
		})
	})
	Service("ServiceExplicitBodyResultCollection", func() {
		Method("MethodExplicitBodyResultCollection", func() {
			Result(func() {
				Attribute("a", CollectionOf(ResultType))
			})
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Body("a")
				})
			})
		})
	})
}

var ExplicitContentTypeResultDSL = func() {
	var ResultType = ResultType("ResultType", func() {
		ContentType("application/custom+json")
		Attribute("a", String)
		Attribute("b", String)
	})
	Service("ServiceExplicitContentTypeResult", func() {
		Method("MethodExplicitContentTypeResult", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ExplicitContentTypeResponseDSL = func() {
	var ResultType = ResultType("ResultType", func() {
		Attribute("a", String)
		Attribute("b", String)
	})
	Service("ServiceExplicitContentTypeResponse", func() {
		Method("MethodExplicitContentTypeResponse", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					ContentType("application/custom+json")
				})
			})
		})
	})
}

var ResultBodyArrayStringDSL = func() {
	Service("ServiceBodyArrayString", func() {
		Method("MethodBodyArrayString", func() {
			Result(func() {
				Attribute("b", ArrayOf(String))
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyArrayUserDSL = func() {
	var ResultType = Type("ResultType", func() {
		Attribute("a", String, func() {
			Pattern("apattern")
		})
	})
	Service("ServiceBodyArrayUser", func() {
		Method("MethodBodyArrayUser", func() {
			Result(func() {
				Attribute("b", ArrayOf(ResultType))
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyPrimitiveStringDSL = func() {
	Service("ServiceBodyPrimitiveString", func() {
		Method("MethodBodyPrimitiveString", func() {
			Result(String, func() {
				Enum("val")
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyPrimitiveBoolDSL = func() {
	Service("ServiceBodyPrimitiveBool", func() {
		Method("MethodBodyPrimitiveBool", func() {
			Result(Boolean, func() {
				Enum(true)
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyPrimitiveAnyDSL = func() {
	Service("ServiceBodyPrimitiveAny", func() {
		Method("MethodBodyPrimitiveAny", func() {
			Result(Any)
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyPrimitiveArrayStringDSL = func() {
	Service("ServiceBodyPrimitiveArrayString", func() {
		Method("MethodBodyPrimitiveArrayString", func() {
			Result(ArrayOf(String), func() {
				MinLength(1)
				Elem(func() {
					Enum("val")
				})
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyPrimitiveArrayBoolDSL = func() {
	Service("ServiceBodyPrimitiveArrayBool", func() {
		Method("MethodBodyPrimitiveArrayBool", func() {
			Result(ArrayOf(Boolean), func() {
				MinLength(1)
				Elem(func() {
					Enum(true)
				})
			})
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyPrimitiveArrayUserDSL = func() {
	var ResultType = Type("ResultType", func() {
		Attribute("a", String, func() {
			Pattern("apattern")
		})
	})
	Service("ServiceBodyPrimitiveArrayUser", func() {
		Method("MethodBodyPrimitiveArrayUser", func() {
			Result(ArrayOf(ResultType))
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyInlineObjectDSL = func() {
	var ResultType = Type("ResultType", func() {
		Attribute("parent", func() {
			Attribute("child")
		})
	})
	Service("ServiceBodyInlineObject", func() {
		Method("MethodBodyInlineObject", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
			})
		})
	})
}

var ResultBodyHeaderObjectDSL = func() {
	Service("ServiceBodyHeaderObject", func() {
		Method("MethodBodyHeaderObject", func() {
			Result(func() {
				Attribute("a", String)
				Attribute("b", String)
			})
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("b")
				})
			})
		})
	})
}

var ResultBodyHeaderUserDSL = func() {
	var ResultType = Type("ResultType", func() {
		Attribute("a", String)
		Attribute("b", String)
	})
	Service("ServiceBodyHeaderUser", func() {
		Method("MethodBodyHeaderUser", func() {
			Result(ResultType)
			HTTP(func() {
				POST("/")
				Response(StatusOK, func() {
					Header("b")
				})
			})
		})
	})
}

var ResultTagStringDSL = func() {
	Service("ServiceTagString", func() {
		Method("MethodTagString", func() {
			Result(func() {
				Attribute("h", String)
			})
			HTTP(func() {
				GET("/")
				Response(StatusAccepted, func() {
					Header("h")
					Tag("h", "value")
				})
				Response(StatusOK)
			})
		})
	})
}

var ResultTagStringRequiredDSL = func() {
	Service("ServiceTagStringRequired", func() {
		Method("MethodTagStringRequired", func() {
			Result(func() {
				Attribute("h", String)
				Required("h")
			})
			HTTP(func() {
				GET("/")
				Response(StatusAccepted, func() {
					Header("h")
					Tag("h", "value")
				})
				Response(StatusOK)
			})
		})
	})
}

var ResultStatusTagRequiredDSL = func() {
	result := ResultType("application/vnd.status-tag", func() {
		TypeName("StatusTagResult")
		Attribute("message", String)
		Attribute("outcome", String)
		Required("message", "outcome")
	})
	Service("ServiceStatusTagRequired", func() {
		Method("MethodStatusTagRequired", func() {
			Result(result)
			HTTP(func() {
				GET("/")
				Response(StatusCreated, func() {
					Tag("outcome", "created")
				})
				Response(StatusOK)
			})
		})
	})
}

var ResultMultipleViewsTagDSL = func() {
	var ResultType = ResultType("ResultTypeMultipleViews", func() {
		Attribute("a", String)
		Attribute("b", String)
		Attribute("c", String)
		View("default", func() {
			Attribute("a")
			Attribute("c")
		})
		View("tiny", func() {
			Attribute("c")
		})
	})
	Service("ServiceTagMultipleViews", func() {
		Method("MethodTagMultipleViews", func() {
			Result(ResultType)
			HTTP(func() {
				GET("/")
				Response(StatusAccepted, func() {
					Header("c")
					Tag("b", "value")
				})
				Response(StatusOK)
			})
		})
	})
}

var EmptyServerResponseDSL = func() {
	Service("ServiceEmptyServerResponse", func() {
		Method("MethodEmptyServerResponse", func() {
			Result(func() {
				Attribute("h", String)
				Required("h")
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Body(Empty)
				})
			})
		})
	})
}

var EmptyServerResponseWithTagsDSL = func() {
	Service("ServiceEmptyServerResponseWithTags", func() {
		Method("MethodEmptyServerResponseWithTags", func() {
			Result(func() {
				Attribute("h", String)
				Required("h")
			})
			HTTP(func() {
				GET("/")
				Response(StatusNoContent, func() {
					Body(Empty)
				})
				Response(StatusNotModified, func() {
					Tag("h", "true")
					Body(Empty)
				})
			})
		})
	})
}

var ResultHeaderStringImplicitDSL = func() {
	Service("ServiceHeaderStringImplicit", func() {
		Method("MethodHeaderStringImplicit", func() {
			Result(String)
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("h")
				})
			})
		})
	})
}

var ResultHeaderStringArrayDSL = func() {
	Service("ServiceHeaderStringArrayResponse", func() {
		Method("MethodA", func() {
			Result(func() {
				Attribute("array", ArrayOf(String))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("array")
				})
			})
		})
	})
}

var ResultHeaderStringArrayValidateDSL = func() {
	Service("ServiceHeaderStringArrayValidateResponse", func() {
		Method("MethodA", func() {
			Result(func() {
				Attribute("array", ArrayOf(String), func() {
					MinLength(5)
				})
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("array")
				})
			})
		})
	})
}

var ResultHeaderArrayDSL = func() {
	Service("ServiceHeaderArrayResponse", func() {
		Method("MethodA", func() {
			Result(func() {
				Attribute("array", ArrayOf(UInt))
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("array")
				})
			})
		})
	})
}

var ResultHeaderArrayValidateDSL = func() {
	Service("ServiceHeaderArrayValidateResponse", func() {
		Method("MethodA", func() {
			Result(func() {
				Attribute("array", ArrayOf(Int), func() {
					Elem(func() {
						Minimum(5)
					})
				})
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Header("array")
				})
			})
		})
	})
}

var WithHeadersBlockDSL = func() {
	Service("ServiceWithHeadersBlock", func() {
		Method("MethodA", func() {
			Result(func() {
				Attribute("required", Int)
				Attribute("optional", Float32)
				Attribute("optional_but_required", UInt)
				Required("required")
			})
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Headers(func() {
						Header("required:X-Request-ID")
						Header("optional:Authorization")
						Header("optional_but_required:Location")
						Required("optional_but_required")
					})
				})
			})
		})
	})
}

var WithHeadersBlockViewedResultDSL = func() {
	var AResult = ResultType("application/vnd.goa.aresult", func() {
		TypeName("AResult")
		Attributes(func() {
			Attribute("required", Int)
			Attribute("optional", Float32)
			Attribute("optional_but_required", UInt)
			Required("required")
		})
		View("tiny", func() {
			Attribute("required")
			Attribute("optional")
			Attribute("optional_but_required")
		})
	})
	Service("ServiceWithHeadersBlockViewedResult", func() {
		Method("MethodA", func() {
			Result(AResult)
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Headers(func() {
						Header("required:X-Request-ID")
						Header("optional:Authorization")
						Header("optional_but_required:Location")
						Required("optional_but_required")
					})
				})
			})
		})
	})
}

var ValidateErrorResponseTypeDSL = func() {
	var AResult = ResultType("application/vnd.goa.aresult", func() {
		TypeName("AResult")
		Attributes(func() {
			Attribute("required", Int)
			Required("required")
		})
	})
	var AError = Type("AError", func() {
		Attribute("error", String)
		Attribute("num_occur", Int, func() {
			Minimum(1)
		})
		Required("error")
	})
	Service("ValidateErrorResponseType", func() {
		Method("MethodA", func() {
			Result(AResult)
			Error("some_error", AError)
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Headers(func() {
						Header("required:X-Request-ID")
					})
				})
				Response("some_error", StatusBadRequest, func() {
					Header("error:X-Application-Error")
					Header("num_occur:X-Occur")
				})
			})
		})
	})
}

var ResultBodyUnionCustomKeysDSL = func() {
	var CustomUnion = Type("CustomUnion", func() {
		OneOf("Values", func() {
			Meta("oneof:type:field", "kind")
			Meta("oneof:value:field", "data")
			Attribute("String", String)
			Attribute("Int", Int)
		})
	})
	Service("ServiceResultUnionCustomKeys", func() {
		Method("MethodResultUnionCustomKeys", func() {
			Result(CustomUnion)
			HTTP(func() {
				GET("/")
			})
		})
	})
}

var ResultBodyUnionCustomKeysMultiDSL = func() {
	var TypeA = Type("TypeA", func() {
		Attribute("a", Int)
	})
	var TypeB = Type("TypeB", func() {
		Attribute("b", String)
	})
	var PaymentResponse = Type("PaymentResponse", func() {
		OneOf("status", func() {
			Meta("oneof:type:field", "statusType")
			Meta("oneof:value:field", "statusDetails")
			Attribute("success", TypeA)
			Attribute("failure", TypeB)
		})
	})
	Service("ServiceResultUnionCustomKeysMulti", func() {
		Method("MethodResultUnionCustomKeysMulti", func() {
			Result(PaymentResponse)
			HTTP(func() {
				GET("/")
			})
		})
	})
}

// ResultViewedBodyCollectionDSL defines a result type with several views whose
// only response body attribute is a collection of another viewed result type.
// The generated client result constructor must assign the decoded slice to the
// view field directly because view types never wrap collections in a pointer.
var ResultViewedBodyCollectionDSL = func() {
	var Item = ResultType("application/vnd.item", func() {
		Attributes(func() {
			Attribute("id", String)
			Attribute("name", String)
		})
		View("default", func() {
			Attribute("id")
			Attribute("name")
		})
		View("tiny", func() {
			Attribute("id")
		})
	})
	var Items = ResultType("application/vnd.items", func() {
		Attributes(func() {
			Attribute("items", CollectionOf(Item))
		})
		View("default", func() {
			Attribute("items", CollectionOf(Item), func() {
				View("default")
			})
		})
		View("tiny", func() {
			Attribute("items", CollectionOf(Item), func() {
				View("tiny")
			})
		})
	})
	Service("ServiceViewedBodyCollection", func() {
		Method("MethodViewedBodyCollection", func() {
			Result(Items)
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Body("items")
				})
			})
		})
	})
}

// ResultViewedBodyMapDSL defines a result type with several views whose only
// response body attribute is a map of another viewed result type. The
// generated client result constructor must assign the decoded map to the view
// field directly because view types never wrap maps in a pointer.
var ResultViewedBodyMapDSL = func() {
	var Item = ResultType("application/vnd.item", func() {
		Attributes(func() {
			Attribute("id", String)
			Attribute("name", String)
		})
		View("default", func() {
			Attribute("id")
			Attribute("name")
		})
		View("tiny", func() {
			Attribute("id")
		})
	})
	var ItemsByKey = ResultType("application/vnd.itemsbykey", func() {
		Attributes(func() {
			Attribute("items", MapOf(String, Item))
		})
		View("default", func() {
			Attribute("items", MapOf(String, Item, func() {
				View("default")
			}))
		})
		View("tiny", func() {
			Attribute("items", MapOf(String, Item, func() {
				View("tiny")
			}))
		})
	})
	Service("ServiceViewedBodyMap", func() {
		Method("MethodViewedBodyMap", func() {
			Result(ItemsByKey)
			HTTP(func() {
				GET("/")
				Response(StatusOK, func() {
					Body("items")
				})
			})
		})
	})
}
