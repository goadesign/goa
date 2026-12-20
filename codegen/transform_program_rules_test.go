// This file verifies which transform programs need to check structural callbacks.
package codegen

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/expr"
	"goa.design/goa/v3/internal/transformrules"
)

// transformExtensionType represents a user-defined type that can execute code
// when a conversion examines its attribute, even after the graph was copied.
type transformExtensionType struct {
	*expr.UserTypeExpr
	// changeOnInspect changes the attribute the next time a rule reads it.
	changeOnInspect bool
}

func TestTransformProgramWithRulesRejectsStructuralHooks(t *testing.T) {
	for _, test := range []struct {
		name  string
		hooks TransformHooks
	}{
		{name: "unwrap", hooks: TransformHooks{UnwrapPair: func(a, b *expr.AttributeExpr) (*expr.AttributeExpr, *expr.AttributeExpr, *WrapDirective) {
			return a, b, nil
		}}},
		{name: "fields", hooks: TransformHooks{FieldPairAttrs: func(a, b *expr.AttributeExpr) (*expr.AttributeExpr, *expr.AttributeExpr) {
			return a, b
		}}},
		{name: "union helpers", hooks: TransformHooks{PlanUnionHelpers: func(_, _ *expr.AttributeExpr, _ func(*expr.AttributeExpr, *expr.AttributeExpr)) {
			panic("unexpected planning callback")
		}}},
		{name: "helper equality", hooks: TransformHooks{SameHelperDefinition: func(_, _, _, _ *expr.AttributeExpr) bool {
			return true
		}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewTransformProgramWithRules(transformrules.Protobuf(true), &test.hooks)
			require.ErrorContains(t, err, "cannot be replaced by structural callbacks")
		})
	}
}

func TestTransformProgramWithRulesChecksExtensionTypeMutation(t *testing.T) {
	program, err := NewTransformProgramWithRules(transformrules.Protobuf(true), &TransformHooks{})
	require.NoError(t, err)
	plan := &TransformPlan{
		program:      program,
		sourceCopier: expr.NewAttributeGraphCopier(),
		targetCopier: expr.NewAttributeGraphCopier(),
	}
	plan.source = plan.sourceCopier.Copy(&expr.AttributeExpr{Type: expr.String})
	plan.target = plan.targetCopier.Copy(&expr.AttributeExpr{Type: &transformExtensionType{
		UserTypeExpr: &expr.UserTypeExpr{
			TypeName:      "RegularValue",
			AttributeExpr: &expr.AttributeExpr{Type: expr.String},
		},
	}})
	plan.sourceBaseline = expr.NewAttributeGraphCopier().Copy(plan.source)
	plan.targetBaseline = expr.NewAttributeGraphCopier().Copy(plan.target)
	plan.target.Type.(*transformExtensionType).changeOnInspect = true

	hooks, choices := program.planHooks(plan)
	require.NotNil(t, choices)
	hooks.UnwrapPair(plan.source, plan.target)
	require.EqualError(t, choices.mutationErr, "transform planning hook UnwrapPair changed the retained plan")
}

func TestTransformProgramWithRulesKeepsInitialSnapshotError(t *testing.T) {
	callback, err := NewTransformProgram(&TransformHooks{
		UnwrapPair: func(source, target *expr.AttributeExpr) (*expr.AttributeExpr, *expr.AttributeExpr, *WrapDirective) {
			return source, target, nil
		},
	})
	require.NoError(t, err)
	fixed, err := NewTransformProgramWithRules(transformrules.Protobuf(true), &TransformHooks{})
	require.NoError(t, err)
	source := &expr.AttributeExpr{Type: expr.Float64, DefaultValue: math.NaN()}
	target := &expr.AttributeExpr{Type: expr.Float64}
	_, want := callback.Plan(source, target, "")
	require.ErrorContains(t, want, "UnwrapPair changed the retained plan")
	_, got := fixed.Plan(source, target, "")
	require.EqualError(t, got, want.Error())
}

// Attribute models a custom type that changes the copied attribute on its
// first planning inspection.
func (e *transformExtensionType) Attribute() *expr.AttributeExpr {
	if e.changeOnInspect {
		e.changeOnInspect = false
		e.AttributeExpr.Description = "edited during planning"
	}
	return e.AttributeExpr
}

// Dup keeps the user-defined type in the copy.
func (e *transformExtensionType) Dup(att *expr.AttributeExpr) expr.UserType {
	return &transformExtensionType{UserTypeExpr: e.UserTypeExpr.Dup(att).(*expr.UserTypeExpr)}
}
