// This file selects the planning path for Goa's built-in conversion rules.
package codegen

import (
	"fmt"

	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

// NewTransformProgramWithRules combines Goa's internal structural rules with
// hooks for writing Go code. The rules own operand selection and helper
// identity, so callers cannot also supply those callbacks. A plan that uses
// an extension type keeps the same structural checks as a callback program.
// All programs check the retained expressions when rendering.
func NewTransformProgramWithRules(
	rules transformrules.Rules, render *TransformHooks,
) (*TransformProgram, error) {
	if !rules.Valid() || render == nil {
		return nil, fmt.Errorf("a built-in transform requires structural rules and render hooks")
	}
	if render.UnwrapPair != nil || render.FieldPairAttrs != nil ||
		render.PlanUnionHelpers != nil || render.SameHelperDefinition != nil {
		return nil, fmt.Errorf("built-in transform rules cannot be replaced by structural callbacks")
	}

	hooks := *render
	hooks.UnwrapPair = func(source, target *expr.AttributeExpr) (*expr.AttributeExpr, *expr.AttributeExpr, *WrapDirective) {
		source, target, wrapper := rules.UnwrapPair(source, target)
		if wrapper.FieldName == "" {
			return source, target, nil
		}
		return source, target, &WrapDirective{
			WrapTarget: wrapper.Target != nil,
			Target:     wrapper.Target,
			FieldName:  wrapper.FieldName,
		}
	}
	hooks.FieldPairAttrs = rules.FieldPair
	hooks.PlanUnionHelpers = rules.PlanUnionHelpers
	hooks.SameHelperDefinition = rules.SameHelperDefinition
	return &TransformProgram{hooks: &hooks, planHooks: builtInTransformHooks}, nil
}

// builtInTransformHooks applies fixed rules directly to graphs whose types
// are implemented by Goa. An extension can execute user code during type
// inspection, so its graph keeps the existing callback audit and recorder.
func builtInTransformHooks(plan *TransformPlan) (*TransformHooks, *transformStructuralChoices) {
	if plan.sourceCopier.HasExtensionTypes() || plan.targetCopier.HasExtensionTypes() {
		return auditedTransformHooks(plan)
	}
	hooks, choices := captureTransformStructuralHooks(plan, nil)
	// Keep the first check at its original location. For example, a NaN
	// default can make a copied graph compare unequal before any mutation.
	choices.unchanged = func() bool {
		choices.unchanged = nil
		return !plan.changed()
	}
	return hooks, choices
}
