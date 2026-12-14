// This file validates authored Example values on objects and composite shapes
// before code generation starts, rejecting unknown object field names and
// malformed nested union/composite values that generators would otherwise drop
// silently or panic on.
package expr

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/internal/codegenname"
)

type (
	// UnknownExampleFieldError reports a field that is absent from the declared
	// object or tagged union at the given path in an authored example.
	UnknownExampleFieldError struct {
		// AttributePath identifies the object or tagged union that owns the field.
		AttributePath string
		// Field is the unknown field name as written in the example.
		Field string
		// Example is the authored value and contains its DSL call location.
		Example *ExampleExpr
	}

	// exampleValueValidator records errors against the expression that owns the
	// authored example.
	exampleValueValidator struct {
		parent  eval.Expression
		example *ExampleExpr
		errors  *eval.ValidationErrors
	}
)

const (
	// grpcWrappedExampleField is the protobuf wrapper field name used by gRPC
	// code generation when wrapping a primitive, array, or map payload/result.
	grpcWrappedExampleField = "field"
)

// Error returns the validation message for the unknown field.
func (e *UnknownExampleFieldError) Error() string {
	return fmt.Sprintf("%s contains unknown field %q", e.AttributePath, e.Field)
}

// markRootValidatedUserType marks dt's origin declaration as owned by
// RootExpr.Validate so referencing attributes do not report duplicate example
// errors for the same declaration.
func markRootValidatedUserType(dt UserType) {
	if dt == nil {
		return
	}
	switch origin := dt.Origin().(type) {
	case *ResultTypeExpr:
		if origin.UserTypeExpr != nil {
			origin.UserTypeExpr.rootValidated = true
		}
	case *UserTypeExpr:
		origin.rootValidated = true
	}
}

// isRootValidatedUserType reports whether dt's origin declaration is validated
// directly by RootExpr.Validate. Inline wrappers such as anonymous OneOf
// object branches are not registered in RootExpr and remain false.
func isRootValidatedUserType(dt DataType) bool {
	ut, ok := dt.(UserType)
	if !ok || ut == nil {
		return false
	}
	switch origin := ut.Origin().(type) {
	case *ResultTypeExpr:
		return origin.UserTypeExpr != nil && origin.UserTypeExpr.rootValidated
	case *UserTypeExpr:
		return origin.rootValidated
	default:
		return false
	}
}

// validateResultTypeViewExamples checks top-level examples authored inside
// View blocks owned by rt without re-validating per-field examples copied from
// rt.Attributes or element views inherited by CollectionOf.
func validateResultTypeViewExamples(rt *ResultTypeExpr, seenViews map[*ViewExpr]struct{}) *eval.ValidationErrors {
	verr := new(eval.ValidationErrors)
	for _, view := range rt.Views {
		if view == nil || view.AttributeExpr == nil || view.Parent != rt {
			continue
		}
		if _, exists := seenViews[view]; exists {
			continue
		}
		seenViews[view] = struct{}{}
		if len(view.AttributeExpr.UserExamples) == 0 {
			continue
		}
		prefix := fmt.Sprintf("result type %q view %q - ", rt.Name(), view.Name)
		verr.Merge(view.AttributeExpr.validateExamples(prefix, view))
	}
	return verr
}

// validateExampleObjectKeys verifies that values supplied for object and
// composite attributes use declared design attribute names and valid nested
// composite/OneOf shapes. Partial object examples remain valid.
func validateExampleObjectKeys(
	attribute *AttributeExpr, example *ExampleExpr, path string, parent eval.Expression,
) *eval.ValidationErrors {
	validator := &exampleValueValidator{parent: parent, example: example, errors: new(eval.ValidationErrors)}
	validator.validate(attribute, reflect.ValueOf(example.Value), path)
	return validator.errors
}

// validateConstrainedExample applies the full value constraints to an untagged
// OneOf example while attaching the authored example to unknown-field errors.
func validateConstrainedExample(
	attribute *AttributeExpr, example *ExampleExpr, path string, parent eval.Expression, errs *eval.ValidationErrors,
) {
	issues := &exampleValueValidator{parent: parent, example: example, errors: errs}
	validator := &defaultValueValidator{parent: parent, errors: errs, unknownField: issues.addUnknownField}
	validator.validate(attribute, reflect.ValueOf(example.Value), path)
}

// effectiveExampleObjectFields returns the design-named fields of attribute,
// honoring any explicit ResultType view selection and resolving UserType
// wrappers, transitive Extend bases, and Referenced field types without
// mutating the evaluated AST.
func effectiveExampleObjectFields(attribute *AttributeExpr) map[string]*AttributeExpr {
	fields := make(map[string]*AttributeExpr)
	collectExampleObjectFields(attribute, fields, make(map[*AttributeExpr]struct{}))
	return fields
}

// collectExampleObjectFields populates fields in inheritance order so explicit
// child fields override inherited base fields just as Finalize does.
func collectExampleObjectFields(
	attribute *AttributeExpr,
	fields map[string]*AttributeExpr,
	seen map[*AttributeExpr]struct{},
) {
	if attribute == nil {
		return
	}
	if _, ok := seen[attribute]; ok {
		return
	}
	seen[attribute] = struct{}{}

	if rt, ok := attribute.Type.(*ResultTypeExpr); ok {
		if viewName, hasView := attribute.Meta.Last(ViewMetaKey); hasView && viewName != DefaultView {
			if view := rt.View(viewName); view != nil && view.AttributeExpr != nil {
				collectExampleObjectFields(view.AttributeExpr, fields, seen)
				return
			}
		}
	}
	if ut, ok := attribute.Type.(UserType); ok && ut.Attribute() != nil {
		collectExampleObjectFields(ut.Attribute(), fields, seen)
	}
	for _, base := range attribute.Bases {
		switch actual := base.(type) {
		case UserType:
			collectExampleObjectFields(actual.Attribute(), fields, seen)
		case *Object:
			collectExampleObjectList(attribute, *actual, fields, seen)
		}
	}
	if obj, ok := attribute.Type.(*Object); ok {
		collectExampleObjectList(attribute, *obj, fields, seen)
	}
}

// collectExampleObjectList records each named entry under its Goa design
// attribute name (before any transport "attr:wire" suffix), resolving omitted
// field types from parent.References while guarding cyclic references via seen.
func collectExampleObjectList(
	parent *AttributeExpr,
	entries Object,
	fields map[string]*AttributeExpr,
	seen map[*AttributeExpr]struct{},
) {
	for _, nat := range entries {
		name, _, mapped := strings.Cut(nat.Name, ":")
		fieldAttr := nat.Attribute
		if len(parent.References) > 0 && (fieldAttr == nil || fieldAttr.Type == nil || fieldAttr.Type == Empty || (mapped && fieldAttr.Type == String)) {
			if referenced := findReferencedField(parent.References, name, seen); referenced != nil {
				fieldAttr = referenced
			}
		}
		fields[name] = fieldAttr
	}
}

// findReferencedField looks up name across references without mutating the AST
// or recursing infinitely on cyclic Reference declarations.
func findReferencedField(
	references []DataType,
	name string,
	seen map[*AttributeExpr]struct{},
) *AttributeExpr {
	for _, ref := range references {
		switch actual := ref.(type) {
		case UserType:
			refFields := make(map[string]*AttributeExpr)
			collectExampleObjectFields(actual.Attribute(), refFields, maps.Clone(seen))
			if found := refFields[name]; found != nil {
				return found
			}
		case *Object:
			if found := actual.Attribute(name); found != nil {
				return found
			}
		}
	}
	return nil
}

// validateGRPCRequestExamples checks examples authored in a gRPC request
// Message block (both top-level Message examples and per-field examples)
// against the effective request message schema.
func validateGRPCRequestExamples(e *GRPCEndpointExpr) *eval.ValidationErrors {
	if e.Request == nil {
		return nil
	}
	hasTopExamples := len(e.Request.UserExamples) > 0
	hasExplicitFields := e.Request.Type != Empty
	if !hasTopExamples && !hasExplicitFields {
		return nil
	}
	payload := e.MethodExpr.Payload
	if isEmpty(payload) {
		verr := new(eval.ValidationErrors)
		if hasTopExamples && e.Request.Type == Empty {
			verr.Add(e, "Request message is defined but Payload is not defined in method")
		}
		return verr
	}
	if !IsObject(payload.Type) {
		verr := new(eval.ValidationErrors)
		if hasTopExamples {
			verr.Merge(validateNonObjectGRPCMessageExamples(e.Request, payload, "gRPC request message - ", e))
		}
		verr.Merge(validateGRPCMessageChildExamples(e.Request, payload, "gRPC request message", e))
		return verr
	}
	excluded := make(map[string]struct{})
	if e.Metadata != nil && !e.Metadata.IsEmpty() {
		for _, nat := range *AsObject(e.Metadata.Type) {
			excluded[nat.Name] = struct{}{}
		}
	}
	for _, secField := range defaultGRPCSecurityMetadataFields(e) {
		excluded[secField] = struct{}{}
	}
	verr := new(eval.ValidationErrors)
	if hasTopExamples {
		effective := effectiveObjectGRPCMessage(e.Request, payload, excluded)
		verr.Merge(effective.validateExamples("gRPC request message - ", e))
	}
	verr.Merge(validateGRPCMessageChildExamples(e.Request, payload, "gRPC request message", e))
	return verr
}

// validateGRPCResponseExamples checks examples authored in a gRPC response or
// error response Message block (both top-level and per-field examples) against
// the effective response message schema.
func validateGRPCResponseExamples(
	r *GRPCResponseExpr,
	serviceAtt *AttributeExpr,
	endpoint *GRPCEndpointExpr,
) *eval.ValidationErrors {
	if r == nil || r.Message == nil {
		return nil
	}
	hasTopExamples := len(r.Message.UserExamples) > 0
	hasExplicitFields := r.Message.Type != Empty
	if !hasTopExamples && !hasExplicitFields {
		return nil
	}
	if isEmpty(serviceAtt) {
		verr := new(eval.ValidationErrors)
		if hasTopExamples && r.Message.Type == Empty && endpoint != nil {
			verr.Add(endpoint, "Response message is defined but Result is not defined in method")
		}
		return verr
	}
	if !IsObject(serviceAtt.Type) {
		verr := new(eval.ValidationErrors)
		if hasTopExamples {
			verr.Merge(validateNonObjectGRPCMessageExamples(r.Message, serviceAtt, "gRPC response message - ", r))
		}
		verr.Merge(validateGRPCMessageChildExamples(r.Message, serviceAtt, "gRPC response message", r))
		return verr
	}
	excluded := make(map[string]struct{})
	if r.Headers != nil && !r.Headers.IsEmpty() {
		for _, nat := range *AsObject(r.Headers.Type) {
			excluded[nat.Name] = struct{}{}
		}
	}
	if r.Trailers != nil && !r.Trailers.IsEmpty() {
		for _, nat := range *AsObject(r.Trailers.Type) {
			excluded[nat.Name] = struct{}{}
		}
	}
	verr := new(eval.ValidationErrors)
	if hasTopExamples {
		effective := effectiveObjectGRPCMessage(r.Message, serviceAtt, excluded)
		verr.Merge(effective.validateExamples("gRPC response message - ", r))
	}
	verr.Merge(validateGRPCMessageChildExamples(r.Message, serviceAtt, "gRPC response message", r))
	return verr
}

// effectiveObjectGRPCMessage constructs the object attribute whose fields match
// the finalized gRPC message: explicit Message fields (resolved to their
// service types) plus all remaining non-metadata service fields.
func effectiveObjectGRPCMessage(
	msgAtt, serviceAtt *AttributeExpr,
	excluded map[string]struct{},
) *AttributeExpr {
	serviceFields := effectiveExampleObjectFields(serviceAtt)
	obj := make(Object, 0, len(serviceFields))
	added := make(map[string]struct{}, len(serviceFields))
	if msgObj := AsObject(msgAtt.Type); msgObj != nil {
		for _, nat := range *msgObj {
			fieldAttr := nat.Attribute
			if svcField, ok := serviceFields[nat.Name]; ok {
				fieldAttr = svcField
			}
			obj = append(obj, &NamedAttributeExpr{Name: nat.Name, Attribute: fieldAttr})
			added[nat.Name] = struct{}{}
		}
	}
	for name, fieldAttr := range serviceFields {
		if _, skip := excluded[name]; skip {
			continue
		}
		if _, exists := added[name]; exists {
			continue
		}
		obj = append(obj, &NamedAttributeExpr{Name: name, Attribute: fieldAttr})
	}
	return &AttributeExpr{
		Type:         &obj,
		UserExamples: msgAtt.UserExamples,
	}
}

// validateNonObjectGRPCMessageExamples validates top-level examples on a gRPC
// Message wrapping a primitive, array, or map service type. In Finalize,
// initAttrFromDesign replaces msgAtt.Type with serviceAtt.Type and protobuf
// codegen wraps it under "field", so only values compatible with serviceAtt or
// wrapped as {"field": <serviceAtt value>} are valid.
func validateNonObjectGRPCMessageExamples(
	msgAtt, serviceAtt *AttributeExpr,
	prefix string,
	parent eval.Expression,
) *eval.ValidationErrors {
	verr := new(eval.ValidationErrors)
	wrapper := &AttributeExpr{
		Type: &Object{
			&NamedAttributeExpr{
				Name:      grpcWrappedExampleField,
				Attribute: serviceAtt,
			},
		},
	}
	for _, ex := range msgAtt.UserExamples {
		if union := AsUnion(serviceAtt.Type); union != nil && union.Untagged {
			if union.UntaggedBranch(ex.Value) != nil {
				validateConstrainedExample(serviceAtt, ex, prefix+"example value", parent, verr)
				continue
			}
		}
		if serviceAtt.Type.IsCompatible(ex.Value) {
			verr.Merge(validateExampleObjectKeys(serviceAtt, ex, prefix+"example value", parent))
			continue
		}
		rv, ok := concreteDefaultValue(reflect.ValueOf(ex.Value))
		if !ok || rv.Kind() != reflect.Map {
			verr.Add(parent, "%sexample value %#v is incompatible with type %s", prefix, ex.Value, serviceAtt.Type.Name())
			continue
		}
		verr.Merge(validateExampleObjectKeys(wrapper, ex, prefix+"example value", parent))
		values, invalidKeys := defaultStringMap(rv)
		if len(invalidKeys) > 0 {
			continue
		}
		fieldVal, hasField := values[grpcWrappedExampleField]
		if !hasField {
			if len(values) == 0 {
				verr.Add(parent, "%sexample value %#v is missing wrapped field %q", prefix, ex.Value, grpcWrappedExampleField)
			}
			continue
		}
		concreteField, fieldOK := concreteDefaultValue(fieldVal)
		if !fieldOK {
			if defaultPrimitive(serviceAtt.Type) != Any {
				verr.Add(parent, "%sexample value field %q must not be nil", prefix, grpcWrappedExampleField)
			}
			continue
		}
		if !serviceAtt.Type.IsCompatible(concreteField.Interface()) {
			verr.Add(
				parent,
				"%sexample value field %q value %#v is incompatible with type %s",
				prefix,
				grpcWrappedExampleField,
				concreteField.Interface(),
				serviceAtt.Type.Name(),
			)
		}
	}
	return verr
}

// validateGRPCMessageChildExamples validates examples authored on child fields
// inside a gRPC Message block, resolving omitted field types from serviceAtt
// while skipping nested composite DataType pointers already owned by serviceAtt.
func validateGRPCMessageChildExamples(
	msgAtt, serviceAtt *AttributeExpr,
	ctx string,
	parent eval.Expression,
) *eval.ValidationErrors {
	msgObj := AsObject(msgAtt.Type)
	if msgObj == nil {
		return nil
	}
	verr := new(eval.ValidationErrors)
	var serviceFields map[string]*AttributeExpr
	if IsObject(serviceAtt.Type) {
		serviceFields = effectiveExampleObjectFields(serviceAtt)
	}
	for _, nat := range *msgObj {
		if nat.Attribute == nil {
			continue
		}
		fieldCtx := fmt.Sprintf("%s - field %q", ctx, nat.Name)
		target := nat.Attribute
		var sharedServiceType DataType
		if IsObject(serviceAtt.Type) {
			if svcField := serviceFields[nat.Name]; svcField != nil {
				sharedServiceType = svcField.Type
				target = &AttributeExpr{
					Type:         svcField.Type,
					Bases:        svcField.Bases,
					References:   svcField.References,
					Validation:   nat.Attribute.Validation,
					Meta:         nat.Attribute.Meta,
					UserExamples: nat.Attribute.UserExamples,
				}
			}
		} else if len(*msgObj) == 1 {
			sharedServiceType = serviceAtt.Type
			target = &AttributeExpr{
				Type:         serviceAtt.Type,
				Bases:        serviceAtt.Bases,
				References:   serviceAtt.References,
				Validation:   nat.Attribute.Validation,
				Meta:         nat.Attribute.Meta,
				UserExamples: nat.Attribute.UserExamples,
			}
		}
		verr.Merge(target.validateExamples(fieldCtx+" - ", parent))
		if isRootValidatedUserType(nat.Attribute.Type) || (sharedServiceType != nil && nat.Attribute.Type == sharedServiceType) {
			continue
		}
		visited := map[*AttributeExpr]struct{}{nat.Attribute: {}}
		switch {
		case IsObject(nat.Attribute.Type):
			for _, child := range *AsObject(nat.Attribute.Type) {
				verr.Merge(child.Attribute.validateExampleValuesRecursive(
					fmt.Sprintf("%s field %q", fieldCtx, child.Name), parent, visited,
				))
			}
		case IsArray(nat.Attribute.Type):
			verr.Merge(AsArray(nat.Attribute.Type).ElemType.validateExampleValuesRecursive(
				fieldCtx+" element", parent, visited,
			))
		case IsMap(nat.Attribute.Type):
			mapped := AsMap(nat.Attribute.Type)
			verr.Merge(mapped.KeyType.validateExampleValuesRecursive(fieldCtx+" map key", parent, visited))
			verr.Merge(mapped.ElemType.validateExampleValuesRecursive(fieldCtx+" map value", parent, visited))
		case IsUnion(nat.Attribute.Type):
			for _, branch := range AsUnion(nat.Attribute.Type).Values {
				verr.Merge(branch.Attribute.validateExampleValuesRecursive(
					fmt.Sprintf("%s OneOf branch %q", fieldCtx, branch.Name), parent, visited,
				))
			}
		}
	}
	return verr
}

// defaultGRPCSecurityMetadataFields returns payload security fields that
// Finalize places into request metadata because neither Message nor Metadata
// mapped them explicitly.
func defaultGRPCSecurityMetadataFields(e *GRPCEndpointExpr) []string {
	m := e.MethodExpr
	var requirements []*SecurityExpr
	switch {
	case HasNoSecurity(m.Requirements):
		return nil
	case len(m.Requirements) > 0:
		requirements = m.Requirements
	case m.Service != nil && len(m.Service.Requirements) > 0:
		requirements = m.Service.Requirements
	case m.Service != nil && m.Service.design != nil && m.Service.design.API != nil && len(m.Service.design.API.Requirements) > 0:
		requirements = m.Service.design.API.Requirements
	}
	var fields []string
	addIfImplicit := func(field string) {
		if field == "" {
			return
		}
		if name, _ := findKey(e, field); name == "" {
			fields = append(fields, field)
		}
	}
	for _, req := range EffectiveSecurityRequirements(requirements) {
		for _, sch := range req.Schemes {
			switch sch.Kind {
			case BasicAuthKind:
				addIfImplicit(taggedExampleField(m.Payload, "security:username"))
				addIfImplicit(taggedExampleField(m.Payload, "security:password"))
			case APIKeyKind:
				addIfImplicit(taggedExampleField(m.Payload, "security:apikey:"+sch.SchemeName))
			case BearerKind:
				addIfImplicit(taggedExampleField(m.Payload, "security:bearer"))
			case JWTKind:
				addIfImplicit(taggedExampleField(m.Payload, "security:token"))
			case OAuth2Kind:
				addIfImplicit(taggedExampleField(m.Payload, "security:accesstoken"))
			}
		}
	}
	return fields
}

// taggedExampleField finds a child attribute carrying tag across attribute,
// any UserType it wraps, and transitive Extend bases.
func taggedExampleField(attribute *AttributeExpr, tag string) string {
	return taggedExampleFieldRecursive(attribute, tag, make(map[*AttributeExpr]struct{}))
}

// taggedExampleFieldRecursive walks the unfinalized inheritance graph once per
// attribute to find a tagged security field.
func taggedExampleFieldRecursive(attribute *AttributeExpr, tag string, seen map[*AttributeExpr]struct{}) string {
	if attribute == nil {
		return ""
	}
	if _, ok := seen[attribute]; ok {
		return ""
	}
	seen[attribute] = struct{}{}
	if obj, ok := attribute.Type.(*Object); ok {
		for _, nat := range *obj {
			if _, ok := nat.Attribute.Meta[tag]; ok {
				return nat.Name
			}
		}
	}
	if ut, ok := attribute.Type.(UserType); ok && ut.Attribute() != nil {
		if name := taggedExampleFieldRecursive(ut.Attribute(), tag, seen); name != "" {
			return name
		}
	}
	for _, base := range attribute.Bases {
		switch actual := base.(type) {
		case UserType:
			if name := taggedExampleFieldRecursive(actual.Attribute(), tag, seen); name != "" {
				return name
			}
		case *Object:
			for _, nat := range *actual {
				if _, ok := nat.Attribute.Meta[tag]; ok {
					return nat.Name
				}
			}
		}
	}
	return ""
}

// validateExampleValues checks every authored example on a and its inline
// descendants. Top-level UserType references owned by RootExpr.Validate are
// skipped so each declared Type and ResultType is validated once.
func (a *AttributeExpr) validateExampleValues(ctx string, parent eval.Expression) *eval.ValidationErrors {
	return a.validateExampleValuesRecursive(ctx, parent, make(map[*AttributeExpr]struct{}))
}

// validateExampleValuesRecursive descends through composite shapes while
// stopping at top-level UserType boundaries and recursive cycles.
func (a *AttributeExpr) validateExampleValuesRecursive(
	ctx string,
	parent eval.Expression,
	visited map[*AttributeExpr]struct{},
) *eval.ValidationErrors {
	if a == nil {
		return nil
	}
	if _, ok := visited[a]; ok {
		return nil
	}
	visited[a] = struct{}{}
	errors := new(eval.ValidationErrors)
	prefix := ctx
	if prefix != "" {
		prefix += " - "
	}
	errors.Merge(a.validateExamples(prefix, parent))
	if isRootValidatedUserType(a.Type) {
		return errors
	}
	switch {
	case IsObject(a.Type):
		for _, field := range *AsObject(a.Type) {
			fieldCtx := fmt.Sprintf("field %s", field.Name)
			if ctx != "" {
				fieldCtx = fmt.Sprintf("%s field %q", ctx, field.Name)
			}
			errors.Merge(field.Attribute.validateExampleValuesRecursive(fieldCtx, parent, visited))
		}
	case IsArray(a.Type):
		elemCtx := "element"
		if ctx != "" {
			elemCtx = ctx + " element"
		}
		errors.Merge(AsArray(a.Type).ElemType.validateExampleValuesRecursive(elemCtx, parent, visited))
	case IsMap(a.Type):
		mapped := AsMap(a.Type)
		keyCtx, valCtx := "map key", "map value"
		if ctx != "" {
			keyCtx = ctx + " map key"
			valCtx = ctx + " map value"
		}
		errors.Merge(mapped.KeyType.validateExampleValuesRecursive(keyCtx, parent, visited))
		errors.Merge(mapped.ElemType.validateExampleValuesRecursive(valCtx, parent, visited))
	case IsUnion(a.Type):
		for _, branch := range AsUnion(a.Type).Values {
			branchCtx := fmt.Sprintf("OneOf branch %q", branch.Name)
			if ctx != "" {
				branchCtx = fmt.Sprintf("%s OneOf branch %q", ctx, branch.Name)
			}
			errors.Merge(branch.Attribute.validateExampleValuesRecursive(branchCtx, parent, visited))
		}
	}
	return errors
}

// validate checks one reflected example value against attribute's design shape.
func (v *exampleValueValidator) validate(attribute *AttributeExpr, value reflect.Value, path string) {
	if attribute == nil || attribute.Type == nil || defaultPrimitive(attribute.Type) == Any {
		return
	}
	value, ok := concreteDefaultValue(value)
	if !ok {
		return
	}
	switch {
	case IsPrimitive(attribute.Type):
		return
	case IsArray(attribute.Type):
		if value.Kind() != reflect.Array && value.Kind() != reflect.Slice {
			v.add("%s has type %s, expected %s", path, value.Type(), attribute.Type.Name())
			return
		}
		elem := AsArray(attribute.Type).ElemType
		if viewName, hasView := attribute.Meta.Last(ViewMetaKey); hasView && elem != nil {
			if _, isRT := elem.Type.(*ResultTypeExpr); isRT {
				if _, elemHasView := elem.Meta.Last(ViewMetaKey); !elemHasView {
					meta := elem.Meta.Dup()
					if meta == nil {
						meta = make(MetaExpr)
					}
					meta[ViewMetaKey] = []string{viewName}
					elem = &AttributeExpr{
						Type:       elem.Type,
						Bases:      elem.Bases,
						References: elem.References,
						Meta:       meta,
					}
				}
			}
		}
		for index := range value.Len() {
			v.validate(elem, value.Index(index), fmt.Sprintf("%s element %d", path, index))
		}
	case IsMap(attribute.Type):
		if value.Kind() != reflect.Map {
			v.add("%s has type %s, expected %s", path, value.Type(), attribute.Type.Name())
			return
		}
		mapped := AsMap(attribute.Type)
		valType := mapped.ElemType
		if viewName, hasView := attribute.Meta.Last(ViewMetaKey); hasView && valType != nil {
			if _, isRT := valType.Type.(*ResultTypeExpr); isRT {
				if _, elemHasView := valType.Meta.Last(ViewMetaKey); !elemHasView {
					meta := valType.Meta.Dup()
					if meta == nil {
						meta = make(MetaExpr)
					}
					meta[ViewMetaKey] = []string{viewName}
					valType = &AttributeExpr{
						Type:       valType.Type,
						Bases:      valType.Bases,
						References: valType.References,
						Meta:       meta,
					}
				}
			}
		}
		for _, entry := range sortedDefaultMap(value) {
			v.validate(mapped.KeyType, entry.key, path+" map key")
			v.validate(valType, entry.value, fmt.Sprintf("%s map value for %s", path, entry.label))
		}
	case IsUnion(attribute.Type):
		v.validateUnion(attribute, value, path)
	case IsObject(attribute.Type):
		v.validateObject(attribute, value, path)
	}
}

// validateObject verifies string keys and declared field names on object
// example values, descending into present fields in deterministic name order.
func (v *exampleValueValidator) validateObject(attribute *AttributeExpr, value reflect.Value, path string) {
	fields := effectiveExampleObjectFields(attribute)
	if value.Kind() == reflect.Struct {
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			fieldAttr := fields[name]
			goName := codegenname.AttributeName(name, fieldAttr.Meta["struct:field:name"])
			fieldValue := value.FieldByName(codegenname.Goify(goName, true))
			if fieldValue.IsValid() {
				v.validate(fieldAttr, fieldValue, fmt.Sprintf("%s field %q", path, name))
			}
		}
		return
	}
	if value.Kind() != reflect.Map {
		v.add("%s has type %s, expected %s", path, value.Type(), attribute.Type.Name())
		return
	}
	values, invalidKeys := defaultStringMap(value)
	for _, keyType := range invalidKeys {
		v.add("%s object key has type %s, expected string", path, keyType)
	}
	for _, name := range sortedDefaultNames(values) {
		field, ok := fields[name]
		if !ok {
			v.addUnknownField(path, name)
			continue
		}
		v.validate(field, values[name], fmt.Sprintf("%s field %q", path, name))
	}
}

// validateUnion verifies untagged, tagged, and flattened OneOf example values
// so unknown discriminators, missing discriminators/values, or unknown branch
// keys fail validation instead of panicking transport generators.
func (v *exampleValueValidator) validateUnion(attribute *AttributeExpr, value reflect.Value, path string) {
	union := AsUnion(attribute.Type)
	if union.Untagged {
		branch := union.UntaggedBranch(value.Interface())
		if branch == nil {
			v.add("%s does not identify exactly one untagged OneOf branch", path)
			return
		}
		v.validate(branch.Attribute, value, fmt.Sprintf("%s OneOf branch %q", path, branch.Name))
		return
	}
	if value.Kind() != reflect.Map {
		v.add("%s has type %s, expected %s", path, value.Type(), attribute.Type.Name())
		return
	}
	values, invalidKeys := defaultStringMap(value)
	for _, keyType := range invalidKeys {
		v.add("%s OneOf key has type %s, expected string", path, keyType)
	}
	if len(invalidKeys) > 0 {
		return
	}
	typeKey := union.GetTypeKey()
	tagValue, hasTag := values[typeKey]
	if !hasTag {
		v.add("%s is missing OneOf discriminator %q", path, typeKey)
		return
	}
	tagValue, ok := concreteDefaultValue(tagValue)
	if !ok || tagValue.Kind() != reflect.String {
		v.add("%s OneOf discriminator %q must be a string", path, typeKey)
		return
	}
	tag := tagValue.String()
	var branch *AttributeExpr
	for _, candidate := range union.Values {
		if candidate.Name == tag {
			branch = candidate.Attribute
			break
		}
	}
	if branch == nil {
		v.add("%s selects unknown OneOf branch %q", path, tag)
		return
	}
	if union.Flatten {
		fields := make(map[string]any, len(values)-1)
		for name, field := range values {
			if name != typeKey {
				fields[name] = field.Interface()
			}
		}
		v.validate(branch, reflect.ValueOf(fields), fmt.Sprintf("%s OneOf branch %q", path, tag))
		return
	}
	valueKey := union.GetValueKey()
	for _, name := range sortedDefaultNames(values) {
		if name != typeKey && name != valueKey {
			v.addUnknownField(path, name)
		}
	}
	branchValue, hasValue := values[valueKey]
	if !hasValue {
		v.add("%s is missing the value for OneOf branch %q", path, tag)
		return
	}
	v.validate(branch, branchValue, fmt.Sprintf("%s OneOf branch %q", path, tag))
}

// addUnknownField records the field's path and the example that supplied it.
func (v *exampleValueValidator) addUnknownField(path, name string) {
	v.errors.AddError(v.parent, &UnknownExampleFieldError{AttributePath: path, Field: name, Example: v.example})
}

// add records one validation error against v.parent.
func (v *exampleValueValidator) add(format string, args ...any) {
	v.errors.Add(v.parent, format, args...)
}
