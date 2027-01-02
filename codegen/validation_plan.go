// This file records every validation check and generated function call before
// Goa chooses Go names. It later writes those checks using the stored field
// shapes, rules, and chosen function names.
package codegen

import (
	"bytes"
	"fmt"
	"go/token"
	"path"
	"strings"
	"text/template"

	"goa.design/goa/v3/expr"
)

type (
	// ValidatorBindingRequest describes one validation call for a nested user
	// type. Attribute is available only while planning. Layout supplies its
	// generated package and chosen declaration.
	ValidatorBindingRequest struct {
		// Attribute is the nested user type whose validation call is being prepared.
		Attribute *expr.AttributeExpr
		// Layout is the planned Go layout for Attribute.
		Layout *GoTypePlan
		// View selects which result fields the nested validator checks. Service
		// types and view-specific result copies use the default view, represented by
		// the empty string.
		View string
	}

	// ValidatorDeclarationBinder returns the package-level validation function
	// chosen before Goa starts writing files. The function must accept the
	// requested Go value and return an error. Its declaring package may differ
	// from the value's type package; Link checks access from the output package.
	ValidatorDeclarationBinder func(ValidatorBindingRequest) (*NameDeclaration, error)

	// ValidationPlanOptions configures one root validation operation.
	ValidationPlanOptions struct {
		// Required reports whether the root value is required.
		Required bool
		// Alias validates the root as the underlying value of a user-type alias.
		Alias bool
		// Bind resolves every nested non-alias user validation call.
		Bind ValidatorDeclarationBinder
	}

	// ValidationPlan stores the copied checks for one service or view value,
	// including calls to validators for nested fields. It keeps expression
	// pointers only to recognize the attribute supplied by the caller.
	ValidationPlan struct {
		layout       *GoTypePlan
		root         *validationPlanNode
		declarations []*NameDeclaration
	}

	// LinkedValidationPlan renders a ValidationPlan after Goa has chosen all
	// generated function names and package aliases.
	LinkedValidationPlan struct {
		plan   *ValidationPlan
		layout LinkedGoType
	}

	// validationPlanNode stores checks for one value and for its fields,
	// collection entries, or union branches.
	validationPlanNode struct {
		occurrence *expr.AttributeExpr
		layout     *GoTypePlan
		rules      validationRulePlan
		guard      bool
		call       *validatorCallPlan
		fields     []validationFieldPlan
		array      *validationArrayPlan
		mapValue   *validationMapPlan
		union      *validationUnionPlan
	}

	// validationRulePlan stores local effective validation values in template
	// execution order.
	validationRulePlan struct {
		values           []any
		format           string
		pattern          string
		exclusiveMinimum *float64
		minimum          *float64
		exclusiveMaximum *float64
		maximum          *float64
		minLength        *int
		maxLength        *int
		required         []validationRequiredPlan
		pointer          bool
		dereference      bool
		aliasCast        string
		stringValue      bool
		arrayValue       bool
		mapValue         bool
	}

	// validationRequiredPlan stores one generated required-field check.
	validationRequiredPlan struct {
		name      string
		fieldName string
		unionKind bool
		receiver  *GoTypePlan
	}

	// validationFieldPlan stores one object child and its context path segment.
	validationFieldPlan struct {
		name string
		node *validationPlanNode
	}

	// validationArrayPlan stores one element operation and presence policy.
	validationArrayPlan struct {
		element          *validationPlanNode
		checkNilElements bool
	}

	// validationMapPlan stores map key and value validation operations.
	validationMapPlan struct {
		key   *validationPlanNode
		value *validationPlanNode
	}

	// validationPlanner performs all expression reads while validation checks and
	// function calls are copied into a plan.
	validationPlanner struct {
		bind         ValidatorDeclarationBinder
		declarations []*NameDeclaration
	}

	// validationVisit identifies a named type checked under one set of rules
	// while deciding whether an attribute needs validation. The rules are part
	// of the key because a map or OneOf can change them for the types it holds.
	validationVisit struct {
		userType     expr.UserType
		policy       GoLayoutPolicy
		viewSelected bool
	}
)

// NewValidationPlan records every check needed for attribute before Goa chooses
// the final generated names. layout must describe the same attribute and the
// requested service or view representation. Expanding a nonprimitive named
// root or checking presence of a named union value field requires a layout
// built with GoTypePlanOptions.RetainNamedValue.
func NewValidationPlan(attribute *expr.AttributeExpr, layout *GoTypePlan, options ValidationPlanOptions) (*ValidationPlan, error) {
	if attribute == nil {
		return nil, fmt.Errorf("plan validation: attribute must not be nil")
	}
	if layout == nil {
		return nil, fmt.Errorf("plan validation: Go type layout must not be nil")
	}
	if !layout.MatchesOccurrence(attribute) {
		return nil, fmt.Errorf("plan validation: Go type layout does not match the root attribute occurrence")
	}
	if !layout.Policy().SumType {
		return nil, fmt.Errorf("plan validation: service/view validation requires a sum-type Go layout")
	}
	planner := validationPlanner{bind: options.Bind}
	root, err := planner.plan(attribute, layout, options.Required, options.Alias, false, layout.ReferenceIsPointer(), "root")
	if err != nil {
		return nil, err
	}
	return &ValidationPlan{
		layout:       layout,
		root:         root,
		declarations: planner.declarations,
	}, nil
}

// NeedsValidation reports whether the supplied Go shape contains any checks.
// Use NeedsViewValidation when planning service views that still need projection.
func NeedsValidation(attribute *expr.AttributeExpr, policy GoLayoutPolicy) bool {
	return attributeNeedsValidation(attribute, policy, nil, true, make(map[validationVisit]struct{}))
}

// NeedsValidationExcept is NeedsValidation for a layout where unchecked reports
// the values that have no generated checks, such as values of a Go type that
// Goa does not generate.
func NeedsValidationExcept(attribute *expr.AttributeExpr, policy GoLayoutPolicy, unchecked func(*expr.AttributeExpr) bool) bool {
	return attributeNeedsValidation(attribute, policy, unchecked, true, make(map[validationVisit]struct{}))
}

// NeedsViewValidation reports whether a service view needs a check, following
// the selected result views on nested fields.
func NeedsViewValidation(attribute *expr.AttributeExpr, policy GoLayoutPolicy) bool {
	return attributeNeedsValidation(attribute, policy, nil, false, make(map[validationVisit]struct{}))
}

// ValidationRuntimeImports returns the Goa and standard library packages used
// by validation code for attribute. Calls to validators in other generated
// packages are recorded by ValidationPlan.ImportPreferences instead.
func ValidationRuntimeImports(attribute *expr.AttributeExpr, policy GoLayoutPolicy) []GoTypeImport {
	if !NeedsValidation(attribute, policy) {
		return nil
	}
	var imports []GoTypeImport
	if validationBodyUsesUTF8(attribute, false, false, make(map[expr.UserType]struct{})) {
		imports = append(imports, GoTypeImport{Path: "unicode/utf8"})
	}
	imports = append(imports, GoTypeImport{Name: "goa", Path: GoaImport("").Path})
	return imports
}

// ValidatorDeclarations returns the exact nested validator declarations in
// stable call order. Repeated calls deliberately repeat the same pointer.
func (p *ValidationPlan) ValidatorDeclarations() []*NameDeclaration {
	return append([]*NameDeclaration(nil), p.declarations...)
}

// ImportPreferences returns each package needed by the stored validation
// checks. Goa and standard library packages keep the names used by the
// templates. A package containing another generated validator includes the
// name Goa should try first. File producers must exclude their output package
// before reserving imports, as GeneratedImportPlan does.
func (p *ValidationPlan) ImportPreferences() []GoTypeImport {
	seen := make(map[string]struct{})
	var imports []GoTypeImport
	add := func(goImport GoTypeImport) {
		if _, exists := seen[goImport.Path]; exists {
			return
		}
		seen[goImport.Path] = struct{}{}
		imports = append(imports, goImport)
	}
	if p.root.usesUTF8() {
		add(GoTypeImport{Path: "unicode/utf8"})
	}
	if !p.root.empty() {
		goa := GoaImport("")
		add(GoTypeImport{Name: goa.Name, Path: goa.Path})
	}
	addReceiver := func(receiver *GoTypePlan) {
		if receiver == nil {
			return
		}
		for _, preference := range receiver.ImportPreferences() {
			add(preference)
		}
	}
	// A required field can need its union owner's methods even when none of
	// its branches need validation. Include those receivers at every depth.
	var addMethodOwners func(*validationPlanNode)
	addMethodOwners = func(node *validationPlanNode) {
		if node.call != nil {
			addReceiver(node.call.optionalUnion)
		}
		for _, required := range node.rules.required {
			addReceiver(required.receiver)
		}
		for _, field := range node.fields {
			addMethodOwners(field.node)
		}
		if node.array != nil {
			addMethodOwners(node.array.element)
		}
		if node.mapValue != nil {
			addMethodOwners(node.mapValue.key)
			addMethodOwners(node.mapValue.value)
		}
		if node.union != nil {
			addReceiver(node.union.receiver)
			for _, branch := range node.union.cases {
				addMethodOwners(branch.node)
			}
		}
	}
	addMethodOwners(p.root)
	for _, declaration := range p.declarations {
		owner := declaration.packagePath()
		add(GoTypeImport{
			Name: strings.ToLower(Goify(path.Base(owner), false)),
			Path: owner,
		})
	}
	return imports
}

// Link joins p with the Go types and package aliases that Goa chose for the
// generated file. Called function names must be frozen and accessible from the
// output package. A linking error returns a zero LinkedValidationPlan.
func (p *ValidationPlan) Link(layout LinkedGoType) (LinkedValidationPlan, error) {
	if layout.plan != p.layout {
		return LinkedValidationPlan{}, fmt.Errorf("link validation: linked Go type does not belong to this validation plan")
	}
	for _, declaration := range p.declarations {
		if !declaration.frozen {
			return LinkedValidationPlan{}, fmt.Errorf("link validation: validator declaration in package %q is not frozen", declaration.packagePath())
		}
		if declaration.packagePath() != layout.outputPath && !token.IsExported(declaration.Name()) {
			return LinkedValidationPlan{}, fmt.Errorf("link validation: validator %q in package %q is not exported to output package %q",
				declaration.Name(), declaration.packagePath(), layout.outputPath)
		}
	}
	return LinkedValidationPlan{plan: p, layout: layout}, nil
}

// Render returns validation code for target. context is the root name included
// in validation errors and may differ from the Go target expression.
func (p LinkedValidationPlan) Render(target, context string) string {
	return p.renderNode(p.plan.root, target, context)
}

// Imports returns each external validation package once, using its final alias.
// Imports already supplied by the linked Go layout are not
// repeated unless validation calls require them too.
func (p LinkedValidationPlan) Imports() []GoTypeImport {
	preferences := p.plan.ImportPreferences()
	if len(preferences) == 0 {
		return nil
	}
	imports := make([]GoTypeImport, 0, len(preferences))
	for _, preference := range preferences {
		if preference.Path == p.layout.outputPath {
			continue
		}
		imports = append(imports, GoTypeImport{
			Name: p.layout.qualify(preference.Path),
			Path: preference.Path,
		})
	}
	return imports
}

// plan copies one recursive operation. nested distinguishes a user-type field
// call from a root definition whose anonymous layout is expanded in place.
// valuePointer describes the stored value, independently of pointer fields
// inside it and the parameter type required by its validator.
func (p *validationPlanner) plan(attribute *expr.AttributeExpr, layout *GoTypePlan, required, alias, nested, valuePointer bool, path string) (*validationPlanNode, error) {
	if !layout.MatchesOccurrence(attribute) {
		return nil, fmt.Errorf("plan validation for %s: Go type layout occurrence does not match", path)
	}
	policy := layout.Policy()
	if userType, named := attribute.Type.(expr.UserType); named && !alias && nested {
		view, needed, err := nestedUserTypeNeedsValidation(
			attribute,
			userType,
			policy,
			nil,
			false,
			make(map[validationVisit]struct{}),
		)
		if err != nil {
			return nil, fmt.Errorf("plan validation for %s: %w", path, err)
		}
		if !needed {
			return &validationPlanNode{occurrence: attribute, layout: layout}, nil
		}
		if p.bind == nil {
			return nil, fmt.Errorf("plan validation for %s: validator binder must not be nil", path)
		}
		declaration, err := p.bind(ValidatorBindingRequest{
			Attribute: attribute,
			Layout:    layout,
			View:      view,
		})
		if err != nil {
			return nil, fmt.Errorf("plan validation for %s: %w", path, err)
		}
		if declaration == nil {
			return nil, fmt.Errorf("plan validation for %s: validator declaration must not be nil", path)
		}
		if declaration.owner == nil {
			return nil, fmt.Errorf("plan validation for %s: validator declaration is not owned", path)
		}
		if declaration.Kind() != NameFunction {
			return nil, fmt.Errorf("plan validation for %s: validator declaration must be a function, got %s", path, declaration.Kind())
		}
		p.declarations = append(p.declarations, declaration)
		// Optional union fields stored by value use an empty kind for absence.
		// Keep the union method owner so absent fields skip their nested validator.
		var optionalUnion *GoTypePlan
		if expr.IsUnion(attribute.Type) && !required && !valuePointer {
			optionalUnion = layout
			for optionalUnion.kind == GoNamed && optionalUnion.value != nil {
				optionalUnion = optionalUnion.value
			}
			if optionalUnion.kind != GoUnion {
				return nil, fmt.Errorf("plan validation for %s: optional named union layout does not retain its union definition", path)
			}
		}
		return &validationPlanNode{
			occurrence: attribute,
			layout:     layout,
			guard:      valuePointer || !layout.ReferenceIsPointer() && layout.ReferenceCanBeNil(),
			call: &validatorCallPlan{
				declaration:   declaration,
				address:       layout.ReferenceIsPointer() && !valuePointer,
				optionalUnion: optionalUnion,
			},
		}, nil
	}

	structure := layout
	if !expr.IsPrimitive(attribute.Type) {
		for structure.kind == GoNamed && structure.value != nil {
			structure = structure.value
		}
	}
	node := &validationPlanNode{occurrence: attribute, layout: layout}
	switch {
	case expr.IsObject(attribute.Type):
		object := expr.AsObject(attribute.Type)
		fields := structure.Fields()
		if len(fields) != len(*object) {
			return nil, fmt.Errorf("plan validation for %s: object layout has %d fields, expected %d", path, len(fields), len(*object))
		}
		node.fields = make([]validationFieldPlan, 0, len(fields))
		for index, field := range *object {
			child, err := p.plan(
				field.Attribute,
				fields[index],
				attribute.IsRequired(field.Name),
				expr.IsAlias(field.Attribute.Type),
				true,
				fields[index].IsPointer(),
				fmt.Sprintf("field %q", field.Name),
			)
			if err != nil {
				return nil, err
			}
			if child.empty() {
				continue
			}
			node.fields = append(node.fields, validationFieldPlan{name: field.Name, node: child})
		}
	case expr.IsArray(attribute.Type):
		array := expr.AsArray(attribute.Type)
		childLayout := structure.Elem()
		if childLayout == nil {
			return nil, fmt.Errorf("plan validation for %s: array layout has no element", path)
		}
		childPolicy := policy
		if expr.IsPrimitive(array.ElemType.Type) {
			childPolicy.Pointer = childLayout.definitionPointer
		}
		childLayout = childLayout.withPolicy(childPolicy)
		child, err := p.plan(array.ElemType, childLayout, true, expr.IsAlias(array.ElemType.Type), true, childLayout.definitionPointer, path+"[*]")
		if err != nil {
			return nil, err
		}
		checkNilElements := array.NonNullableElems &&
			(childLayout.definitionPointer || IsNilable(array.ElemType.Type))
		if !child.empty() || checkNilElements {
			node.array = &validationArrayPlan{
				element:          child,
				checkNilElements: checkNilElements,
			}
		}
	case expr.IsMap(attribute.Type):
		mapping := expr.AsMap(attribute.Type)
		keyPolicy := policy
		keyPolicy.Pointer = false
		keyLayout := structure.Key()
		valueLayout := structure.Elem()
		if keyLayout == nil || valueLayout == nil {
			return nil, fmt.Errorf("plan validation for %s: map layout is incomplete", path)
		}
		key, err := p.plan(mapping.KeyType, keyLayout.withPolicy(keyPolicy), true, expr.IsAlias(mapping.KeyType.Type), true, keyLayout.definitionPointer, path+".key")
		if err != nil {
			return nil, err
		}
		valuePolicy := policy
		if expr.IsPrimitive(mapping.ElemType.Type) {
			valuePolicy.Pointer = false
		}
		value, err := p.plan(mapping.ElemType, valueLayout.withPolicy(valuePolicy), true, expr.IsAlias(mapping.ElemType.Type), true, valueLayout.definitionPointer, path+"[key]")
		if err != nil {
			return nil, err
		}
		if !key.empty() || !value.empty() {
			node.mapValue = &validationMapPlan{key: key, value: value}
		}
	case expr.IsUnion(attribute.Type):
		var err error
		node.union, err = p.planUnion(attribute, layout, structure, required, valuePointer, path)
		if err != nil {
			return nil, err
		}
	}
	// Required-field rules index the structural fields checked above. Keep
	// effective constraints on the original occurrence and its named chain.
	pointer := policy.Pointer || !required && (attribute.DefaultValue == nil || !policy.UseDefault)
	if nested && (expr.IsUnion(attribute.Type) || expr.IsPrimitive(attribute.Type) && !IsNilable(attribute.Type)) {
		// Fields and collection entries already have a planned Go representation.
		// In particular, a named scalar's default can make its field a value even
		// when the field does not declare a default of its own.
		pointer = valuePointer
	}
	var err error
	node.rules, err = planValidationRules(attribute, structure, pointer, alias)
	if err != nil {
		return nil, fmt.Errorf("plan validation for %s: %w", path, err)
	}
	if nested && !node.empty() {
		node.guard = pointer && !expr.IsArray(attribute.Type) && !expr.IsMap(attribute.Type)
	}
	return node, nil
}

// planValidationRules copies local rules and the method owner needed by each
// required union field. A missing retained named union returns an error.
func planValidationRules(attribute *expr.AttributeExpr, layout *GoTypePlan, pointer, alias bool) (validationRulePlan, error) {
	validation := expr.EffectiveValidation(attribute)
	if validation == nil {
		return validationRulePlan{}, nil
	}
	policy := layout.Policy()
	unaliased := unalias(attribute.Type)
	rules := validationRulePlan{
		format:           string(validation.Format),
		pattern:          validation.Pattern,
		exclusiveMinimum: copyValidationFloat(validation.ExclusiveMinimum),
		minimum:          copyValidationFloat(validation.Minimum),
		exclusiveMaximum: copyValidationFloat(validation.ExclusiveMaximum),
		maximum:          copyValidationFloat(validation.Maximum),
		minLength:        copyValidationInt(validation.MinLength),
		maxLength:        copyValidationInt(validation.MaxLength),
		pointer:          pointer,
		dereference: pointer && expr.IsPrimitive(attribute.Type) &&
			unaliased.Kind() != expr.BytesKind && unaliased.Kind() != expr.AnyKind,
		stringValue: unaliased.Kind() == expr.StringKind,
		arrayValue:  expr.IsArray(attribute.Type),
		mapValue:    expr.IsMap(attribute.Type),
	}
	if validation.Values != nil {
		rules.values = make([]any, len(validation.Values))
		for index, value := range validation.Values {
			rules.values[index] = copyValidationValue(value)
		}
	}
	if custom, _ := GetMetaType(attribute); custom != "" {
		rules.format = ""
	}
	if alias {
		rules.aliasCast = unaliased.Name()
	}
	object := expr.AsObject(attribute.Type)
	fields := layout.Fields()
	for _, name := range generatedRequiredValidationNames(attribute, validation, policy) {
		var fieldLayout *GoTypePlan
		for index, field := range *object {
			if field.Name == name {
				fieldLayout = fields[index]
				break
			}
		}
		requiredAttribute := object.Attribute(name)
		check := validationRequiredPlan{
			name:      name,
			fieldName: fieldLayout.FieldName(true),
			unionKind: expr.IsUnion(requiredAttribute.Type) &&
				policy.SumType && !fieldLayout.IsPointer(),
		}
		if check.unionKind && fieldLayout.kind == GoNamed {
			receiver := fieldLayout
			for receiver.kind == GoNamed && receiver.value != nil {
				receiver = receiver.value
			}
			if receiver.kind != GoUnion {
				return validationRulePlan{}, fmt.Errorf("required field %q: named union layout does not retain its union definition", name)
			}
			check.receiver = receiver
		}
		rules.required = append(rules.required, check)
	}
	return rules, nil
}

// generatedRequiredValidationNames retains required checks emitted for policy.
func generatedRequiredValidationNames(attribute *expr.AttributeExpr, validation *expr.ValidationExpr, policy GoLayoutPolicy) []string {
	var names []string
	if len(validation.Required) == 0 {
		return names
	}
	mapped := mappedObjectDefinition(attribute)
	object := expr.AsObject(mapped.Type)
	for _, name := range validation.Required {
		required := object.Attribute(name)
		if required == nil {
			continue
		}
		if !policy.Pointer && expr.IsPrimitive(required.Type) &&
			required.Type.Kind() != expr.BytesKind && required.Type.Kind() != expr.AnyKind &&
			!mapped.IsPrimitivePointer(name, policy.UseDefault) {
			continue
		}
		if policy.IgnoreRequired && expr.IsPrimitive(required.Type) {
			continue
		}
		if policy.IgnoreRequiredCollections && (expr.IsArray(required.Type) || expr.IsMap(required.Type)) {
			continue
		}
		names = append(names, name)
	}
	return names
}

// nestedUserTypeNeedsValidation resolves any explicit result view on attribute,
// returning the non-default view name for validator binding and whether the
// nested user type emits at least one validation check.
func nestedUserTypeNeedsValidation(
	attribute *expr.AttributeExpr,
	userType expr.UserType,
	policy GoLayoutPolicy,
	unchecked func(*expr.AttributeExpr) bool,
	viewSelected bool,
	visited map[validationVisit]struct{},
) (string, bool, error) {
	view := ""
	if !viewSelected {
		if result, ok := userType.(*expr.ResultTypeExpr); ok {
			if selected, ok := attribute.Meta.Last(expr.ViewMetaKey); ok {
				narrowed, err := expr.Project(result, selected)
				if err != nil {
					return "", false, err
				}
				if selected != expr.DefaultView {
					view = selected
				}
				return view, userTypeNeedsValidation(narrowed, policy, unchecked, true, visited), nil
			}
		}
	}
	return view, userTypeNeedsValidation(userType, policy, unchecked, viewSelected, visited), nil
}

// userTypeNeedsValidation reports whether a user-defined type or any value
// inside it needs a generated check. viewSelected reports whether userType
// already contains only the fields of a chosen result view. A type already in
// visited returns false: the walk stops at the first check it finds, so the
// earlier visit found none or is still looking.
func userTypeNeedsValidation(
	userType expr.UserType,
	policy GoLayoutPolicy,
	unchecked func(*expr.AttributeExpr) bool,
	viewSelected bool,
	visited map[validationVisit]struct{},
) bool {
	visit := validationVisit{userType: userType, policy: policy, viewSelected: viewSelected}
	if _, exists := visited[visit]; exists {
		return false
	}
	visited[visit] = struct{}{}
	return attributeNeedsValidation(userType.Attribute(), policy, unchecked, viewSelected, visited)
}

// attributeNeedsValidation reports whether Goa would generate a check for the
// attribute or a value inside it. unchecked, when set, reports values that
// have no checks.
func attributeNeedsValidation(
	attribute *expr.AttributeExpr,
	policy GoLayoutPolicy,
	unchecked func(*expr.AttributeExpr) bool,
	viewSelected bool,
	visited map[validationVisit]struct{},
) bool {
	if unchecked != nil && unchecked(attribute) {
		return false
	}
	validation := expr.EffectiveValidation(attribute)
	if validation != nil {
		if len(validation.Values) > 0 || validation.Pattern != "" ||
			validation.ExclusiveMinimum != nil || validation.Minimum != nil ||
			validation.ExclusiveMaximum != nil || validation.Maximum != nil ||
			validation.MinLength != nil || validation.MaxLength != nil {
			return true
		}
		if validation.Format != "" {
			if custom, _ := GetMetaType(attribute); custom == "" {
				return true
			}
		}
		if len(generatedRequiredValidationNames(attribute, validation, policy)) > 0 {
			return true
		}
	}
	if nested, ok := attribute.Type.(expr.UserType); ok && !expr.IsAlias(nested) {
		_, needed, err := nestedUserTypeNeedsValidation(attribute, nested, policy, unchecked, viewSelected, visited)
		return err == nil && needed
	}
	switch {
	case expr.IsObject(attribute.Type):
		for _, field := range *expr.AsObject(attribute.Type) {
			if attributeNeedsValidation(field.Attribute, policy, unchecked, viewSelected, visited) {
				return true
			}
		}
	case expr.IsArray(attribute.Type):
		array := expr.AsArray(attribute.Type)
		if array.NonNullableElems &&
			(IsNilable(array.ElemType.Type) || arrayElementIsPointer(array, policy.ArrayElementPointer)) {
			return true
		}
		return attributeNeedsValidation(array.ElemType, policy, unchecked, viewSelected, visited)
	case expr.IsMap(attribute.Type):
		mapping := expr.AsMap(attribute.Type)
		keyPolicy := policy
		keyPolicy.Pointer = false
		valuePolicy := policy
		if expr.IsPrimitive(mapping.ElemType.Type) {
			valuePolicy.Pointer = false
		}
		return attributeNeedsValidation(mapping.KeyType, keyPolicy, unchecked, viewSelected, visited) ||
			attributeNeedsValidation(mapping.ElemType, valuePolicy, unchecked, viewSelected, visited)
	case expr.IsUnion(attribute.Type):
		if policy.SumType {
			return true
		}
		for _, branch := range expr.AsUnion(attribute.Type).Values {
			branchPolicy := policy
			branchPolicy.Pointer = policy.Pointer && expr.IsObject(branch.Attribute.Type)
			if attributeNeedsValidation(branch.Attribute, branchPolicy, unchecked, viewSelected, visited) {
				return true
			}
		}
	}
	return false
}

// validationBodyUsesUTF8 reports whether one emitted validator counts string
// characters. A nested named object has its own validator, so the caller does
// not reserve packages used only by that separate function.
func validationBodyUsesUTF8(attribute *expr.AttributeExpr, nested, alias bool, seen map[expr.UserType]struct{}) bool {
	if attribute == nil || attribute.Type == nil || attribute.Type == expr.Empty {
		return false
	}
	validation := expr.EffectiveValidation(attribute)
	if isStringDataType(attribute.Type) && validation != nil &&
		(validation.MinLength != nil || validation.MaxLength != nil) {
		return true
	}
	switch actual := attribute.Type.(type) {
	case expr.UserType:
		if nested && !alias {
			return false
		}
		origin := actual.Origin()
		if _, exists := seen[origin]; exists {
			return false
		}
		seen[origin] = struct{}{}
		defer delete(seen, origin)
		return validationBodyUsesUTF8(actual.Attribute(), nested, alias, seen)
	case *expr.Object:
		for _, field := range *actual {
			if validationBodyUsesUTF8(field.Attribute, true, expr.IsAlias(field.Attribute.Type), seen) {
				return true
			}
		}
	case *expr.Array:
		return validationBodyUsesUTF8(actual.ElemType, true, expr.IsAlias(actual.ElemType.Type), seen)
	case *expr.Map:
		return validationBodyUsesUTF8(actual.KeyType, true, expr.IsAlias(actual.KeyType.Type), seen) ||
			validationBodyUsesUTF8(actual.ElemType, true, expr.IsAlias(actual.ElemType.Type), seen)
	case *expr.Union:
		for _, branch := range actual.Values {
			if validationBodyUsesUTF8(branch.Attribute, true, expr.IsAlias(branch.Attribute.Type), seen) {
				return true
			}
		}
	}
	return false
}

// isStringDataType reports whether dataType is a string or a named string.
func isStringDataType(dataType expr.DataType) bool {
	for {
		switch actual := dataType.(type) {
		case expr.Primitive:
			return actual == expr.String
		case expr.UserType:
			dataType = actual.Attribute().Type
		default:
			return false
		}
	}
}

// renderNode writes the Go checks for node and its children without reading the
// original design expression.
func (p LinkedValidationPlan) renderNode(node *validationPlanNode, target, context string) string {
	if node.call != nil {
		name := p.validatorName(node.call.declaration)
		argument := target
		if node.call.address {
			argument = "&" + target
		}
		var buffer bytes.Buffer
		if err := userValT.Execute(&buffer, map[string]any{
			"call": fmt.Sprintf("%s(%s)", name, argument),
			"goa":  p.goaPackage(),
		}); err != nil {
			panic(err)
		}
		if node.call.optionalUnion != nil {
			receiver := p.layout.Enter(node.call.optionalUnion).Name()
			return fmt.Sprintf("if (%s)(%s).Kind() != \"\" {\n\t%s\n}", receiver, target, buffer.String())
		}
		if node.guard {
			return fmt.Sprintf("if %s != nil {\n\t%s\n}", target, buffer.String())
		}
		return buffer.String()
	}
	var sections []string
	if local := p.renderValidationRules(node.rules, target, context, !node.guard); local != "" {
		sections = append(sections, local)
	}
	for _, field := range node.fields {
		validation := p.renderNode(
			field.node,
			target+"."+field.node.layout.FieldName(true),
			context+"."+field.name,
		)
		if validation != "" {
			sections = append(sections, validation)
		}
	}
	if node.array != nil {
		validation := p.renderNode(node.array.element, "e", context+"[*]")
		var buffer bytes.Buffer
		if err := arrayValT.Execute(&buffer, map[string]any{
			"target":           target,
			"validation":       validation,
			"checkNilElements": node.array.checkNilElements,
			"context":          literalValidationPath(context),
			"goa":              p.goaPackage(),
		}); err != nil {
			panic(err)
		}
		sections = append(sections, buffer.String())
	}
	if node.mapValue != nil {
		keyValidation := p.renderNode(node.mapValue.key, "k", context+".key")
		if keyValidation != "" {
			keyValidation = "\n" + keyValidation
		}
		valueValidation := p.renderNode(node.mapValue.value, "v", context+"[key]")
		if valueValidation != "" {
			valueValidation = "\n" + valueValidation
		}
		var buffer bytes.Buffer
		if err := mapValT.Execute(&buffer, map[string]any{
			"target":          target,
			"keyValidation":   keyValidation,
			"valueValidation": valueValidation,
		}); err != nil {
			panic(err)
		}
		sections = append(sections, buffer.String())
	}
	if node.union != nil {
		cases := make([]map[string]any, len(node.union.cases))
		for index, unionCase := range node.union.cases {
			cases[index] = map[string]any{
				"typeTag":    unionCase.typeTag,
				"fieldName":  unionCase.fieldName,
				"validation": p.renderNode(unionCase.node, "actual", context+".value"),
			}
		}
		unionTarget := target
		if node.union.receiver != nil {
			receiver := p.layout.Enter(node.union.receiver).RefWithPointer(node.layout.ReferenceIsPointer())
			unionTarget = fmt.Sprintf("(%s)(%s)", receiver, target)
		}
		var buffer bytes.Buffer
		if err := unionSumValT.Execute(&buffer, map[string]any{"target": unionTarget, "cases": cases, "optional": node.union.optional, "goa": p.goaPackage()}); err != nil {
			panic(err)
		}
		sections = append(sections, buffer.String())
	}
	code := strings.Join(sections, "\n")
	if node.guard && code != "" {
		condition := fmt.Sprintf("if %s != nil {\n", target)
		code = condition + code + "\n}"
	}
	return code
}

// renderValidationRules renders copied local rules through the shared
// validation templates using the package names assigned to the linked file.
func (p LinkedValidationPlan) renderValidationRules(rules validationRulePlan, target, context string, localGuards bool) string {
	targetValue := target
	if rules.dereference {
		targetValue = "*" + targetValue
	}
	if rules.aliasCast != "" {
		targetValue = fmt.Sprintf("%s(%s)", rules.aliasCast, targetValue)
	}
	utf8Package := ""
	if rules.stringValue && (rules.minLength != nil || rules.maxLength != nil) {
		utf8Package = p.utf8Package()
	}
	data := map[string]any{
		"isPointer": rules.pointer && localGuards,
		"context":   literalValidationPath(context),
		"target":    target,
		"targetVal": targetValue,
		"goa":       p.goaPackage(),
		"utf8":      utf8Package,
		"string":    rules.stringValue,
		"array":     rules.arrayValue,
		"map":       rules.mapValue,
	}
	var rendered []string
	if rules.values != nil {
		data["values"] = rules.values
		rendered = appendValidationTemplate(rendered, enumValT, data)
	}
	if rules.format != "" {
		data["format"] = rules.format
		rendered = appendValidationTemplate(rendered, formatValT, data)
	}
	if rules.pattern != "" {
		data["pattern"] = rules.pattern
		rendered = appendValidationTemplate(rendered, patternValT, data)
	}
	if rules.exclusiveMinimum != nil {
		data["exclMin"] = *rules.exclusiveMinimum
		data["isExclMin"] = true
		rendered = appendValidationTemplate(rendered, exclMinMaxValT, data)
	}
	if rules.minimum != nil {
		data["min"] = *rules.minimum
		data["isMin"] = true
		rendered = appendValidationTemplate(rendered, minMaxValT, data)
	}
	if rules.exclusiveMaximum != nil {
		data["exclMax"] = *rules.exclusiveMaximum
		data["isExclMin"] = false
		rendered = appendValidationTemplate(rendered, exclMinMaxValT, data)
	}
	if rules.maximum != nil {
		data["max"] = *rules.maximum
		data["isMin"] = false
		rendered = appendValidationTemplate(rendered, minMaxValT, data)
	}
	if rules.minLength != nil {
		data["minLength"] = rules.minLength
		data["isMinLength"] = true
		delete(data, "maxLength")
		rendered = appendValidationTemplate(rendered, lengthValT, data)
	}
	if rules.maxLength != nil {
		data["maxLength"] = rules.maxLength
		data["isMinLength"] = false
		delete(data, "minLength")
		rendered = appendValidationTemplate(rendered, lengthValT, data)
	}
	for _, required := range rules.required {
		if required.unionKind {
			receiver := target + "." + required.fieldName
			if required.receiver != nil {
				receiver = fmt.Sprintf("(%s)(%s)", p.layout.Enter(required.receiver).Name(), receiver)
			}
			rendered = append(rendered, fmt.Sprintf(
				"if %s.Kind() == \"\" {\n        err = %s.MergeErrors(err, %s.MissingFieldError(%q, %q))\n}",
				receiver, p.goaPackage(), p.goaPackage(), required.name, context,
			))
			continue
		}
		rendered = append(rendered, fmt.Sprintf(
			"if %s.%s == nil {\n        err = %s.MergeErrors(err, %s.MissingFieldError(%q, %q))\n}",
			target, required.fieldName, p.goaPackage(), p.goaPackage(), required.name, context,
		))
	}
	return strings.Join(rendered, "\n")
}

// appendValidationTemplate executes one shared local validation template.
func appendValidationTemplate(rendered []string, validationTemplate *template.Template, data map[string]any) []string {
	var buffer bytes.Buffer
	if err := validationTemplate.Execute(&buffer, data); err != nil {
		panic(err)
	}
	if validation := strings.Trim(buffer.String(), "\n"); validation != "" {
		return append(rendered, validation)
	}
	return rendered
}

// validatorName qualifies one exact validator declaration for the linked file.
func (p LinkedValidationPlan) validatorName(declaration *NameDeclaration) string {
	name := declaration.Name()
	owner := declaration.packagePath()
	if owner == p.layout.outputPath {
		return name
	}
	return p.layout.qualify(owner) + "." + name
}

// goaPackage returns the final name of Goa's generated-error package.
func (p LinkedValidationPlan) goaPackage() string {
	return p.layout.qualify(GoaImport("").Path)
}

// utf8Package returns the final name of the standard UTF-8 package.
func (p LinkedValidationPlan) utf8Package() string {
	return p.layout.qualify("unicode/utf8")
}

// empty reports whether node emits any validation code.
func (n *validationPlanNode) empty() bool {
	return n.call == nil && n.rules.empty() && len(n.fields) == 0 &&
		n.array == nil && n.mapValue == nil && n.union == nil
}

// usesUTF8 reports whether this validation tree counts runes in a string.
func (n *validationPlanNode) usesUTF8() bool {
	if n.rules.stringValue && (n.rules.minLength != nil || n.rules.maxLength != nil) {
		return true
	}
	for _, field := range n.fields {
		if field.node.usesUTF8() {
			return true
		}
	}
	if n.array != nil && n.array.element.usesUTF8() {
		return true
	}
	if n.mapValue != nil && (n.mapValue.key.usesUTF8() || n.mapValue.value.usesUTF8()) {
		return true
	}
	if n.union != nil {
		for _, unionCase := range n.union.cases {
			if unionCase.node.usesUTF8() {
				return true
			}
		}
	}
	return false
}

// empty reports whether these rules would write no Go checks.
func (p validationRulePlan) empty() bool {
	return p.values == nil && p.format == "" && p.pattern == "" &&
		p.exclusiveMinimum == nil && p.minimum == nil &&
		p.exclusiveMaximum == nil && p.maximum == nil &&
		p.minLength == nil && p.maxLength == nil && len(p.required) == 0
}

// withPolicy copies the prepared type and changes only the rules used to write
// its Go value. It does not modify the original type description.
func (p *GoTypePlan) withPolicy(policy GoLayoutPolicy) *GoTypePlan {
	clone := *p
	clone.policy = policy
	if p.key != nil {
		clone.key = p.key.withPolicy(policy)
	}
	if p.element != nil {
		clone.element = p.element.withPolicy(policy)
	}
	if len(p.fields) > 0 {
		clone.fields = make([]*GoTypePlan, len(p.fields))
		for index, field := range p.fields {
			clone.fields[index] = field.withPolicy(policy)
		}
	}
	if len(p.branches) > 0 {
		clone.branches = make([]*GoTypePlan, len(p.branches))
		for index, branch := range p.branches {
			clone.branches[index] = branch.withPolicy(policy)
		}
	}
	return &clone
}
