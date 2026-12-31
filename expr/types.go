// This file defines Goa's core design data types and the structural operations
// used by evaluation, validation, and code generation.
package expr

import (
	"fmt"
	"reflect"
	"sort"

	"goa.design/goa/v3/eval"
)

type (
	// A Kind defines the conceptual type that a DataType represents.
	Kind uint

	// DataType is the common interface to all types.
	DataType interface {
		// Kind of data type, one of the Kind enum.
		Kind() Kind
		// Name returns the type name.
		Name() string
		// IsCompatible checks whether val has a Go type that is compatible with the data
		// type.
		IsCompatible(any) bool
		// Example generates a pseudo-random value using the given random generator.
		Example(*ExampleGenerator) any
		// Hash returns a unique hash value for the instance of the type.
		Hash() string
	}

	// Primitive is the type for null, boolean, integer, number, string, and time.
	Primitive Kind

	// Array is the type used to describe field arrays or repeated fields.
	Array struct {
		ElemType         *AttributeExpr
		NonNullableElems bool
	}

	// Map is the type used to describe maps of fields.
	Map struct {
		KeyType  *AttributeExpr
		ElemType *AttributeExpr
	}

	// NamedAttributeExpr describes object attributes together with their
	// names.
	NamedAttributeExpr struct {
		// Name of attribute
		Name string
		// Attribute
		Attribute *AttributeExpr
	}

	// Object is the type used to describe composite data structures.
	// Note: not a map because order matters.
	Object []*NamedAttributeExpr

	// Union is the type used to describe unions.
	Union struct {
		TypeName string
		Values   []*NamedAttributeExpr
		// TypeKey is the discriminator field name for JSON marshaling (defaults to "type")
		TypeKey string
		// ValueKey is the value field name for JSON marshaling (defaults to "value")
		ValueKey string
		// Flatten writes an object branch beside the discriminator instead of under ValueKey.
		Flatten bool
		// Untagged writes the selected branch value directly, without envelope keys.
		Untagged bool
	}

	// UserType is the interface implemented by all user type
	// implementations. Plugins may leverage this interface to introduce
	// their own types.
	UserType interface {
		DataType
		eval.Expression
		// Finalizes the underlying type.
		eval.Finalizer
		// Provides the underlying type and validations.
		CompositeExpr
		// ID returns the identifier for the user type.
		ID() string
		// Origin returns the first user type declaration from which this value
		// was copied. An authored value returns itself.
		Origin() UserType
		// Rename changes the type name to the given value.
		Rename(string)
		// SetAttribute updates the underlying attribute.
		SetAttribute(*AttributeExpr)
		// Dup makes a shallow copy of the type and assigns its
		// attribute with att.
		Dup(att *AttributeExpr) UserType
		// Validate checks that the user type expression is consistent.
		Validate(ctx string, parent eval.Expression) *eval.ValidationErrors
	}

	// ArrayVal is the type used to set the default value for arrays.
	ArrayVal []any

	// MapVal is the type used to set the default value for maps.
	MapVal map[any]any
)

const (
	// BooleanKind represents a boolean.
	BooleanKind Kind = iota + 1
	// IntKind represents a signed integer.
	IntKind
	// Int32Kind represents a signed 32-bit integer.
	Int32Kind
	// Int64Kind represents a signed 64-bit integer.
	Int64Kind
	// UIntKind represents an unsigned integer.
	UIntKind
	// UInt32Kind represents an unsigned 32-bit integer.
	UInt32Kind
	// UInt64Kind represents an unsigned 64-bit integer.
	UInt64Kind
	// Float32Kind represents a 32-bit floating number.
	Float32Kind
	// Float64Kind represents a 64-bit floating number.
	Float64Kind
	// StringKind represents a string.
	StringKind
	// BytesKind represent a series of bytes (binary data).
	BytesKind
	// ArrayKind represents an array of types.
	ArrayKind
	// ObjectKind represents an object.
	ObjectKind
	// MapKind represents a dictionary.
	MapKind
	// UnionKind represents a union type.
	UnionKind
	// UserTypeKind represents a user defined type.
	UserTypeKind
	// ResultTypeKind represents a user defined result type.
	ResultTypeKind
	// AnyKind represents an unknown type.
	AnyKind
)

const (
	// Boolean is the type for a JSON boolean.
	Boolean = Primitive(BooleanKind)

	// Int is the type for a signed integer.
	Int = Primitive(IntKind)

	// Int32 is the type for a signed 32-bit integer.
	Int32 = Primitive(Int32Kind)

	// Int64 is the type for a signed 64-bit integer.
	Int64 = Primitive(Int64Kind)

	// UInt is the type for an unsigned integer.
	UInt = Primitive(UIntKind)

	// UInt32 is the type for an unsigned 32-bit integer.
	UInt32 = Primitive(UInt32Kind)

	// UInt64 is the type for an unsigned 64-bit integer.
	UInt64 = Primitive(UInt64Kind)

	// Float32 is the type for a 32-bit floating number.
	Float32 = Primitive(Float32Kind)

	// Float64 is the type for a 64-bit floating number.
	Float64 = Primitive(Float64Kind)

	// String is the type for a JSON string.
	String = Primitive(StringKind)

	// Bytes is the type for binary data.
	Bytes = Primitive(BytesKind)

	// Any is the type for an arbitrary JSON value (any in Go).
	Any = Primitive(AnyKind)
)

// Built-in composite types

// Empty represents empty values.
var Empty = &UserTypeExpr{
	TypeName: "Empty",
	AttributeExpr: &AttributeExpr{
		Description: "Empty represents empty values",
		Type:        &Object{},
		finalized:   true,
	},
}

// Convenience methods

// AsObject returns the type underlying object if any, nil otherwise.
func AsObject(dt DataType) *Object {
	switch t := dt.(type) {
	case *UserTypeExpr:
		return AsObject(t.Type)
	case *ResultTypeExpr:
		return AsObject(t.Type)
	case *Object:
		return t
	default:
		return nil
	}
}

// AsArray returns the type underlying array if any, nil otherwise.
func AsArray(dt DataType) *Array {
	switch t := dt.(type) {
	case *UserTypeExpr:
		return AsArray(t.Type)
	case *ResultTypeExpr:
		return AsArray(t.Type)
	case *Array:
		return t
	default:
		return nil
	}
}

// AsMap returns the type underlying map if any, nil otherwise.
func AsMap(dt DataType) *Map {
	switch t := dt.(type) {
	case *UserTypeExpr:
		return AsMap(t.Type)
	case *ResultTypeExpr:
		return AsMap(t.Type)
	case *Map:
		return t
	default:
		return nil
	}
}

// AsUnion returns the type underlying union if any, nil otherwise.
func AsUnion(dt DataType) *Union {
	switch t := dt.(type) {
	case *UserTypeExpr:
		return AsUnion(t.Type)
	case *ResultTypeExpr:
		return AsUnion(t.Type)
	case *Union:
		return t
	default:
		return nil
	}
}

// IsObject returns true if the data type is an object.
func IsObject(dt DataType) bool { return AsObject(dt) != nil }

// IsArray returns true if the data type is an array.
func IsArray(dt DataType) bool { return AsArray(dt) != nil }

// IsMap returns true if the data type is a map.
func IsMap(dt DataType) bool { return AsMap(dt) != nil }

// IsUnion returns true if the data type is a map.
func IsUnion(dt DataType) bool { return AsUnion(dt) != nil }

// IsPrimitive returns true if the data type is a primitive type.
func IsPrimitive(dt DataType) bool {
	switch t := dt.(type) {
	case Primitive:
		return true
	case *UserTypeExpr:
		return IsPrimitive(t.Type)
	case *ResultTypeExpr:
		return IsPrimitive(t.Type)
	default:
		return false
	}
}

// IsAlias returns true if the data type is a user type backed by a primitive
// type (so call aliased type).
func IsAlias(dt DataType) bool {
	_, isut := dt.(UserType)
	return isut && IsPrimitive(dt)
}

// Equal compares the types recursively and returns true if they are equal. Two
// types are equal if:
//
//   - both types have the same kind
//   - array types have elements whose types are equal
//   - map types have keys and elements whose types are equal
//   - objects have the same attribute names and the attribute types are equal
//
// Note: calling Equal is not equivalent to evaluating dt.Hash() == dt2.Hash()
// as the former may return true for two user types with different names and
// thus with different hash values.
func Equal(dt, dt2 DataType) bool {
	return Hash(dt, false, true, true) == Hash(dt2, false, true, true)
}

// DataType implementation

// Kind implements DataKind.
func (p Primitive) Kind() Kind { return Kind(p) }

// Name returns the type name appropriate for logging.
func (p Primitive) Name() string {
	switch p {
	case Boolean:
		return "boolean"
	case Int:
		return "int"
	case Int32:
		return "int32"
	case Int64:
		return "int64"
	case UInt:
		return "uint"
	case UInt32:
		return "uint32"
	case UInt64:
		return "uint64"
	case Float32:
		return "float32"
	case Float64:
		return "float64"
	case String:
		return "string"
	case Bytes:
		return "bytes"
	case Any:
		return "any"
	default:
		panic("unknown primitive type") // bug
	}
}

// IsCompatible returns true if val is compatible with p.
func (p Primitive) IsCompatible(val any) bool {
	if p == Any {
		return true
	}
	switch val.(type) {
	case bool:
		return p == Boolean
	case int, int8, int16, int32, uint, uint8, uint16, uint32:
		return p == Int || p == Int32 || p == Int64 ||
			p == UInt || p == UInt32 || p == UInt64 ||
			p == Float32 || p == Float64
	case int64, uint64:
		return p == Int64 || p == UInt64 || p == Float32 || p == Float64
	case float32, float64:
		return p == Float32 || p == Float64
	case string:
		return p == String || p == Bytes
	case []byte:
		return p == Bytes
	}
	return false
}

// Example generates a pseudo-random primitive value using the given random
// generator.
func (p Primitive) Example(r *ExampleGenerator) any {
	switch p {
	case Boolean:
		return r.Bool()
	case Int:
		return r.Int()
	case Int32:
		return r.Int32()
	case Int64:
		return r.Int64()
	case UInt:
		return r.UInt()
	case UInt32:
		return r.UInt32()
	case UInt64:
		return r.UInt64()
	case Float32:
		return r.Float32()
	case Float64:
		return r.Float64()
	case String, Any:
		return r.String()
	case Bytes:
		return []byte(r.String())
	default:
		panic("unknown primitive type") // bug
	}
}

// Hash returns a unique hash value for p.
func (p Primitive) Hash() string {
	return p.Name()
}

// Kind implements DataKind.
func (*Array) Kind() Kind { return ArrayKind }

// Name returns the type name.
func (*Array) Name() string {
	return "array"
}

// Hash returns a unique hash value for a.
func (a *Array) Hash() string {
	return Hash(a, true, false, true)
}

// IsCompatible returns true if val is compatible with p.
func (a *Array) IsCompatible(val any) bool {
	k := reflect.TypeOf(val).Kind()
	if k != reflect.Array && k != reflect.Slice {
		return false
	}
	v := reflect.ValueOf(val)
	for i := 0; i < v.Len(); i++ {
		compat := (a.ElemType.Type != nil) && a.ElemType.Type.IsCompatible(v.Index(i).Interface())
		if !compat {
			return false
		}
	}
	return true
}

// Example generates a pseudo-random array value using the given random
// generator.
func (a *Array) Example(r *ExampleGenerator) any {
	count := NewLength(a.ElemType, r)
	res := make([]any, count)
	for i := range count {
		// Derive the element value stream from the index so elements get
		// distinct yet design-stable values.
		res[i] = a.ElemType.Example(r.ArrayElement(i))
		if res[i] == nil {
			// Handle the case of recursive data structures
			res[i] = make(map[string]any)
		}
	}
	return a.MakeSlice(res)
}

// MakeSlice examines the key type from the Array and create a slice with
// builtin type if possible. The idea is to avoid generating []any and
// produce more precise types.
func (a *Array) MakeSlice(s []any) any {
	typ := toReflectType(a)
	slice := reflect.MakeSlice(typ, len(s), len(s))
	for index, item := range s {
		slice.Index(index).Set(collectionExampleValue(reflect.ValueOf(item), typ.Elem()))
	}
	return slice.Interface()
}

// ToSlice converts an ArrayVal into a slice.
func (a ArrayVal) ToSlice() []any {
	arr := make([]any, len(a))
	for i, elem := range a {
		switch actual := elem.(type) {
		case ArrayVal:
			arr[i] = actual.ToSlice()
		case MapVal:
			arr[i] = actual.ToMap()
		default:
			arr[i] = actual
		}
	}
	return arr
}

// Attribute returns the attribute with the given name if any, nil otherwise.
func (o *Object) Attribute(name string) *AttributeExpr {
	for _, nat := range *o {
		if nat.Name == name {
			return nat.Attribute
		}
	}
	return nil
}

// Set replaces the object named attribute n if any - creates a new object by
// appending to the slice of named attributes otherwise. The resulting object is
// returned in both cases.
func (o *Object) Set(n string, att *AttributeExpr) {
	for _, nat := range *o {
		if nat.Name == n {
			nat.Attribute = att
			return
		}
	}
	*o = append(*o, &NamedAttributeExpr{n, att})
}

// Delete creates a new object with the same named attributes as o but without
// the named attribute n if any.
func (o *Object) Delete(n string) {
	index := -1
	for i, nat := range *o {
		if nat.Name == n {
			index = i
			break
		}
	}
	if index == -1 {
		return
	}
	*o = append((*o)[:index], (*o)[index+1:]...)
}

// Rename changes the name of the named attribute n to m. Rename does nothing if
// o does not have an attribute named n.
func (o *Object) Rename(n, m string) {
	for _, nat := range *o {
		if nat.Name == n {
			nat.Name = m
			return
		}
	}
}

// Kind implements DataKind.
func (*Object) Kind() Kind { return ObjectKind }

// Name returns the type name.
func (*Object) Name() string { return "object" }

// Hash returns a unique hash value for o.
func (o *Object) Hash() string {
	return Hash(o, true, false, true)
}

// Merge creates a new object consisting of the named attributes of o appended
// with duplicates of the named attributes of other. Named attributes of o that
// have an identical name to named attributes of other get overridden.
func (o *Object) Merge(other *Object) *Object {
	res := o
	for _, nat := range *other {
		res.Set(nat.Name, DupAtt(nat.Attribute))
	}
	return res
}

// IsCompatible returns true if o describes the (Go) type of val.
func (*Object) IsCompatible(val any) bool {
	k := reflect.TypeOf(val).Kind()
	return k == reflect.Map || k == reflect.Struct
}

// Example returns a random value of the object.
func (o *Object) Example(r *ExampleGenerator) any {
	res := make(map[string]any)
	for _, nat := range *o {
		// Derive the field value stream from the field name so a field
		// example only changes when the field itself changes.
		if v := nat.Attribute.Example(r.Member(nat.Name)); v != nil {
			res[nat.Name] = v
		}
	}
	return res
}

// Kind implements DataKind.
func (*Map) Kind() Kind { return MapKind }

// Name returns the type name.
func (*Map) Name() string { return "map" }

// Hash returns a unique hash value for m.
func (m *Map) Hash() string {
	return Hash(m, true, false, true)
}

// IsCompatible returns true if o describes the (Go) type of val.
func (m *Map) IsCompatible(val any) bool {
	k := reflect.TypeOf(val).Kind()
	if k != reflect.Map {
		return false
	}
	v := reflect.ValueOf(val)
	for _, key := range v.MapKeys() {
		keyCompat := m.KeyType.Type == nil || m.KeyType.Type.IsCompatible(key.Interface())
		elemCompat := m.ElemType.Type == nil || m.ElemType.Type.IsCompatible(v.MapIndex(key).Interface())
		if !keyCompat || !elemCompat {
			return false
		}
	}
	return true
}

// Example returns a random example value.
func (m *Map) Example(r *ExampleGenerator) any {
	if mapExampleKeyType(m.KeyType.Type) == nil {
		return nil
	}
	count := r.Int()%3 + 1
	pair := map[any]any{}
	for i := range count {
		// Derive per-entry value streams from the entry index so entries
		// get distinct yet design-stable keys and values.
		k, comparable := m.exampleKey(r.MapKey(i))
		if !comparable {
			return nil
		}
		v := m.ElemType.Example(r.MapValue(i))
		if k != nil && v != nil {
			pair[k] = v
		}
	}
	return m.MakeMap(pair)
}

// exampleKey reports whether the example can be inserted as a Go map key.
// An Any key can have an authored slice or map example at runtime.
func (m *Map) exampleKey(r *ExampleGenerator) (any, bool) {
	key := m.KeyType.Example(r)
	return key, key == nil || reflect.ValueOf(key).Comparable()
}

// MakeMap examines the key type from a Map and create a map with builtin type
// if possible. The idea is to avoid generating map[any]any,
// which cannot be handled by json.Marshal.
func (m *Map) MakeMap(raw map[any]any) any {
	typ := toReflectType(m)
	ma := reflect.MakeMapWithSize(typ, len(raw))
	keys := make([]any, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return reflect.ValueOf(keys[i]).String() < reflect.ValueOf(keys[j]).String()
	})
	for _, key := range keys {
		mapKey := collectionExampleValue(reflect.ValueOf(key), typ.Key())
		value := collectionExampleValue(reflect.ValueOf(raw[key]), typ.Elem())
		ma.SetMapIndex(mapKey, value)
	}
	return ma.Interface()
}

// ToMap converts a MapVal to a map.
func (m MapVal) ToMap() map[any]any {
	mp := make(map[any]any, len(m))
	for k, v := range m {
		switch actual := v.(type) {
		case ArrayVal:
			mp[k] = actual.ToSlice()
		case MapVal:
			mp[k] = actual.ToMap()
		default:
			mp[k] = actual
		}
	}
	return mp
}

// Kind implements DataKind.
func (*Union) Kind() Kind { return UnionKind }

// Name returns the type name.
func (u *Union) Name() string { return u.TypeName }

// Hash returns a unique hash value for m.
func (u *Union) Hash() string {
	return Hash(u, true, false, true)
}

// IsCompatible returns true if u describes the (Go) type of val.
func (u *Union) IsCompatible(val any) bool {
	if u.Untagged {
		return u.UntaggedBranch(val) != nil
	}
	envelope, ok := val.(map[string]any)
	if !ok || (!u.Flatten && len(envelope) != 2) {
		return false
	}
	tag, ok := envelope[u.GetTypeKey()].(string)
	if !ok {
		return false
	}
	value, ok := envelope[u.GetValueKey()]
	if u.Flatten {
		fields := make(map[string]any, len(envelope)-1)
		for name, field := range envelope {
			if name != u.GetTypeKey() {
				fields[name] = field
			}
		}
		value, ok = fields, true
	}
	if !ok {
		return false
	}
	for _, nat := range u.Values {
		if nat.Name == tag {
			return nat.Attribute.Type.IsCompatible(value)
		}
	}
	return false
}

// Example returns the selected branch using the union's declared JSON mapping.
func (u *Union) Example(r *ExampleGenerator) any {
	if len(u.Values) == 0 {
		return nil
	}
	// Derive the member value stream from the member name so the example
	// only changes when the chosen member changes.
	nat := u.Values[r.Int()%len(u.Values)]
	value := nat.Attribute.Example(r.UnionMember(nat.Name))
	if u.Untagged {
		return value
	}
	if u.Flatten {
		branchValue, ok := concreteDefaultValue(reflect.ValueOf(value))
		if !ok {
			panic("flattened OneOf example must be a non-null object")
		}
		fields, invalidKeys := defaultObjectFields(branchValue, AsObject(nat.Attribute.Type))
		if len(invalidKeys) > 0 {
			panic("flattened OneOf example must have string object keys")
		}
		result := make(map[string]any, len(fields)+1)
		result[u.GetTypeKey()] = nat.Name
		for name, field := range fields {
			result[name] = field.Interface()
		}
		return result
	}
	return map[string]any{
		u.GetTypeKey():  nat.Name,
		u.GetValueKey(): value,
	}
}

// GetTypeKey returns the discriminator field name for JSON marshaling.
// Defaults to "type" if not explicitly set via Meta("oneof:type:field").
func (u *Union) GetTypeKey() string {
	if u.TypeKey != "" {
		return u.TypeKey
	}
	return "type"
}

// GetValueKey returns the value field name for JSON marshaling.
// Defaults to "value" if not explicitly set via Meta("oneof:value:field").
func (u *Union) GetValueKey() string {
	if u.ValueKey != "" {
		return u.ValueKey
	}
	return "value"
}

// QualifiedTypeName returns the qualified type name for the given data type.
// The qualified type name includes the name of the type of the elements of
// array or map types. This is useful in reporting types in error messages,
// examples of qualified type names:
//
//	"array<string>"
//	"map<string, string>"
//	"map<string, array<int32>>"
func QualifiedTypeName(t DataType) string {
	switch t.Kind() {
	case ArrayKind:
		a := t.(*Array)
		return fmt.Sprintf("%s<%s>",
			t.Name(),
			QualifiedTypeName(a.ElemType.Type),
		)
	case MapKind:
		h := t.(*Map)
		return fmt.Sprintf("%s<%s, %s>",
			t.Name(),
			QualifiedTypeName(h.KeyType.Type),
			QualifiedTypeName(h.ElemType.Type),
		)
	}
	return t.Name()
}

// collectionExampleValue fits an example into the Go type of its enclosing
// collection. Authored values can have the same contents in a different Go
// container type, for example []dsl.Val where the generated value uses
// []map[string]any. Copy only the containers that need a different type.
func collectionExampleValue(value reflect.Value, typ reflect.Type) reflect.Value {
	if !value.IsValid() {
		switch typ.Kind() {
		case reflect.Interface, reflect.Map, reflect.Slice:
			return reflect.Zero(typ)
		default:
			panic(fmt.Sprintf("nil example value cannot be assigned to %s", typ))
		}
	}
	if value.Type().AssignableTo(typ) {
		return value
	}
	if value.Kind() == reflect.Interface {
		return collectionExampleValue(value.Elem(), typ)
	}
	switch {
	case typ.Kind() == reflect.Slice && (value.Kind() == reflect.Array || value.Kind() == reflect.Slice):
		if value.Kind() == reflect.Slice && value.IsNil() {
			return reflect.Zero(typ)
		}
		slice := reflect.MakeSlice(typ, value.Len(), value.Len())
		for index := range value.Len() {
			slice.Index(index).Set(collectionExampleValue(value.Index(index), typ.Elem()))
		}
		return slice
	case typ.Kind() == reflect.Map && value.Kind() == reflect.Map:
		if value.IsNil() {
			return reflect.Zero(typ)
		}
		mapped := reflect.MakeMapWithSize(typ, value.Len())
		for entry := value.MapRange(); entry.Next(); {
			key := collectionExampleValue(entry.Key(), typ.Key())
			item := collectionExampleValue(entry.Value(), typ.Elem())
			mapped.SetMapIndex(key, item)
		}
		return mapped
	default:
		panic(fmt.Sprintf("example value of type %s cannot be assigned to %s", value.Type(), typ))
	}
}

// toReflectType converts the DataType to reflect.Type.
func toReflectType(dtype DataType) reflect.Type {
	switch dtype.Kind() {
	case BooleanKind:
		return reflect.TypeOf(true)
	case IntKind:
		return reflect.TypeOf(int(0))
	case Int32Kind:
		return reflect.TypeOf(int32(0))
	case Int64Kind:
		return reflect.TypeOf(int64(0))
	case UIntKind:
		return reflect.TypeOf(uint(0))
	case UInt32Kind:
		return reflect.TypeOf(uint32(0))
	case UInt64Kind:
		return reflect.TypeOf(uint64(0))
	case Float32Kind:
		return reflect.TypeOf(float32(0))
	case Float64Kind:
		return reflect.TypeOf(float64(0))
	case StringKind:
		return reflect.TypeOf("")
	case BytesKind:
		return reflect.TypeOf([]byte{})
	case ObjectKind:
		return reflect.TypeOf(map[string]any{})
	case UserTypeKind:
		return toReflectType(dtype.(*UserTypeExpr).Attribute().Type)
	case ResultTypeKind:
		return toReflectType(dtype.(*ResultTypeExpr).Attribute().Type)
	case ArrayKind:
		return reflect.SliceOf(toReflectType(dtype.(*Array).ElemType.Type))
	case MapKind:
		m := dtype.(*Map)
		ktype := mapExampleKeyType(m.KeyType.Type)
		if ktype == nil {
			// A parent collection may still need an empty placeholder.
			ktype = reflect.TypeFor[any]()
		}
		return reflect.MapOf(ktype, toReflectType(m.ElemType.Type))
	default:
		return reflect.TypeOf([]any{}).Elem()
	}
}

// mapExampleKeyType returns the Go type used for example keys, or nil when
// their example values are slices or maps and cannot be used as Go map keys.
func mapExampleKeyType(dtype DataType) reflect.Type {
	base := unalias(dtype)
	switch base.Kind() {
	case ArrayKind, BytesKind, MapKind, ObjectKind, UnionKind:
		return nil
	default:
		return toReflectType(base)
	}
}
