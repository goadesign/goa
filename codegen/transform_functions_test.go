package codegen

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/expr"
)

// transformTestFields lists the fields of each named type in a test design. A
// field value that is not the name of a type in the design is a string.
type transformTestFields map[string][][2]string

// types returns the design's named types, with each field list in reverse
// order when reversed is set.
func (f transformTestFields) types(reversed bool) map[string]*expr.UserTypeExpr {
	types := make(map[string]*expr.UserTypeExpr, len(f))
	for name := range f {
		types[name] = &expr.UserTypeExpr{TypeName: name, UID: name}
	}
	for name, fields := range f {
		object := make(expr.Object, 0, len(fields))
		for _, field := range fields {
			var typ expr.DataType = expr.String
			if named, ok := types[field[1]]; ok {
				typ = named
			}
			object = append(object, &expr.NamedAttributeExpr{
				Name:      field[0],
				Attribute: &expr.AttributeExpr{Type: typ},
			})
		}
		if reversed {
			slices.Reverse(object)
		}
		types[name].SetAttribute(&expr.AttributeExpr{Type: &object})
	}
	return types
}

// TestTransformPlanWithLayoutsPlansEachFunctionOnce checks that a type reached
// by many routes gets one function, and that its position is the smallest route
// that repeats no function, whatever order the design lists fields in.
func TestTransformPlanWithLayoutsPlansEachFunctionOnce(t *testing.T) {
	connected := transformTestFields{"Root": {{"start", "T0"}}}
	const count = 7
	for from := range count {
		fields := make([][2]string, 0, count+1)
		fields = append(fields, [2]string{"id", ""})
		for to := range count {
			fields = append(fields, [2]string{fmt.Sprintf("to%d", (from+to)%count), fmt.Sprintf("T%d", to)})
		}
		connected[fmt.Sprintf("T%d", from)] = fields
	}
	cases := []struct {
		name   string
		design transformTestFields
	}{
		// Planning a body for each route needs more than a thousand functions.
		{"every type refers to every other", connected},
		// B is planned below A when fields are read in one order and below C in
		// the other.
		{"cycle entered at two types", transformTestFields{
			"Root": {{"z", "A"}, {"m", "C"}},
			"A":    {{"b", "B"}, {"id", ""}},
			"B":    {{"a", "A"}, {"c", "C"}},
			"C":    {{"b", "B"}, {"id", ""}},
		}},
		{"shorter route is not the smallest", transformTestFields{
			"Root":   {{"z", "Leaf"}, {"a", "Middle"}},
			"Middle": {{"b", "Leaf"}},
			"Leaf":   {{"id", ""}},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, reversed := range []bool{false, true} {
				root := &expr.AttributeExpr{Type: c.design.types(reversed)["Root"]}
				plan := transformTestPlanWithLayouts(t, root, root, nil)
				require.Len(t, plan.helpers, len(c.design)-1, "reversed=%v", reversed)

				actual := make(map[string]string)
				for _, helper := range plan.Helpers() {
					actual[helper.Source.Type.Name()] = helper.Location().encoded
				}
				require.Equal(t, smallestTransformRoutes(plan), actual, "reversed=%v", reversed)
			}
		})
	}
}

// TestTransformPlanWithLayoutsSeparatesGoTypes checks that two fields of one
// design type keep their own functions when their Go types differ on either
// side of the conversion.
func TestTransformPlanWithLayoutsSeparatesGoTypes(t *testing.T) {
	root := &expr.AttributeExpr{Type: transformTestFields{
		"Root":  {{"left", "Child"}, {"right", "Child"}},
		"Child": {{"id", ""}},
	}.types(false)["Root"]}
	for _, c := range []struct {
		name          string
		differentSide int
		want          int
	}{
		{"same Go types", -1, 1},
		{"different source types", 0, 2},
		{"different target types", 1, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan := transformTestPlanWithLayouts(t, root, root, func(side int, layout *GoTypePlan) {
				child := NewExactName(NameType, "Child")
				layout.value.fields[0].declaration = child
				layout.value.fields[1].declaration = child
				if side == c.differentSide {
					layout.value.fields[1].declaration = NewExactName(NameType, "OtherChild")
				}
			})
			require.Len(t, plan.helpers, c.want)
			require.Len(t, plan.operations[0].calls, 2)
		})
	}
}

// TestTransformPlanWithLayoutsSeparatesRules checks that two fields of one
// design type keep their own functions when their conversion rules differ.
func TestTransformPlanWithLayoutsSeparatesRules(t *testing.T) {
	child := transformTestFields{"Child": {{"id", ""}}}.types(false)["Child"]
	root := &expr.AttributeExpr{Type: &expr.Object{
		{Name: "left", Attribute: &expr.AttributeExpr{Type: child}},
		{Name: "right", Attribute: &expr.AttributeExpr{Type: child, Meta: expr.MetaExpr{"test:rule": {"other"}}}},
	}}
	program, err := NewTransformProgram(&TransformHooks{
		SameHelperDefinition: func(firstSource, _, nextSource, _ *expr.AttributeExpr) bool {
			return len(firstSource.Meta["test:rule"]) == len(nextSource.Meta["test:rule"])
		},
	})
	require.NoError(t, err)
	plan, err := program.PlanWithLayouts(root, root, "", func() (*GoTypePlan, *GoTypePlan, error) {
		layout := transformTestLayout(t, root, GoLayoutPolicy{UseDefault: true})
		return layout, layout, nil
	})
	require.NoError(t, err)
	require.Len(t, plan.helpers, 2)
}

// TestTransformPlanWithLayoutsRefusesUnknownFacts checks that a plan cannot be
// made without what it needs to decide which calls share a function.
func TestTransformPlanWithLayoutsRefusesUnknownFacts(t *testing.T) {
	attribute := &expr.AttributeExpr{Type: expr.String}
	layouts := func() (*GoTypePlan, *GoTypePlan, error) {
		layout := transformTestLayout(t, attribute, GoLayoutPolicy{})
		return layout, layout, nil
	}
	undecided, err := NewTransformProgram(&TransformHooks{})
	require.NoError(t, err)
	decided, err := NewTransformProgram(&TransformHooks{
		SameHelperDefinition: func(_, _, _, _ *expr.AttributeExpr) bool {
			return false
		},
	})
	require.NoError(t, err)
	var missing *TransformProgram

	_, err = NewTransformPlanWithLayouts(attribute, attribute, "", nil)
	require.EqualError(t, err, "transform layouts must not be nil")
	_, err = decided.PlanWithLayouts(attribute, attribute, "", nil)
	require.EqualError(t, err, "transform layouts must not be nil")
	_, err = missing.PlanWithLayouts(attribute, attribute, "", layouts)
	require.EqualError(t, err, "transform program must not be nil")
	for _, program := range []*TransformProgram{undecided, {}} {
		_, err = program.PlanWithLayouts(attribute, attribute, "", layouts)
		require.EqualError(t, err, "transform program must define SameHelperDefinition to plan with layouts")
	}
}

// TestTransformPlanWithLayoutsEndsRecursion checks that planning a recursive
// type ends even when comparing two uses of it never finds them equal.
func TestTransformPlanWithLayoutsEndsRecursion(t *testing.T) {
	node := transformTestFields{"Node": {{"next", "Node"}}}.types(false)["Node"]
	fields := expr.AsObject(node)
	*fields = append(*fields, &expr.NamedAttributeExpr{
		Name:      "weight",
		Attribute: &expr.AttributeExpr{Type: expr.Float64, DefaultValue: math.NaN()},
	})
	root := &expr.AttributeExpr{Type: &expr.Object{{Name: "node", Attribute: &expr.AttributeExpr{Type: node}}}}
	t.Run("default not equal to itself", func(t *testing.T) {
		plan := transformTestPlanWithLayouts(t, root, root, nil)
		require.Len(t, plan.helpers, 1)
	})
	t.Run("hooks never share", func(t *testing.T) {
		program, err := NewTransformProgram(&TransformHooks{
			SameHelperDefinition: func(_, _, _, _ *expr.AttributeExpr) bool {
				return false
			},
		})
		require.NoError(t, err)
		plan, err := program.PlanWithLayouts(root, root, "", func() (*GoTypePlan, *GoTypePlan, error) {
			layout := transformTestLayout(t, root, GoLayoutPolicy{UseDefault: true})
			return layout, layout, nil
		})
		require.NoError(t, err)
		// The fields node and next each get a function. The one for next calls
		// itself.
		require.Len(t, plan.helpers, 2)
		require.Equal(t, plan.helpers[1].ID, plan.operations[2].calls[0].helper)
	})
}

// TestTransformHelperRegistryAsksHooksAboutOneField checks that a plan made
// without layouts keeps a function for each route when its hooks never let two
// calls share one, even for routes that end at the same field.
func TestTransformHelperRegistryAsksHooksAboutOneField(t *testing.T) {
	root := &expr.AttributeExpr{Type: transformTestFields{
		"Root":       {{"left", "Child"}, {"right", "Child"}},
		"Child":      {{"sub", "Grandchild"}},
		"Grandchild": {{"id", ""}},
	}.types(false)["Root"]}
	for _, share := range []bool{false, true} {
		program, err := NewTransformProgram(&TransformHooks{
			SameHelperDefinition: func(_, _, _, _ *expr.AttributeExpr) bool {
				return share
			},
		})
		require.NoError(t, err)
		plan, err := program.Plan(root, root, "")
		require.NoError(t, err)
		layout := transformTestLayout(t, root, GoLayoutPolicy{UseDefault: true})
		registry := NewTransformHelperRegistry()
		require.NoError(t, registry.Collect(plan, layout, layout, transformTestOrderFactory("").order))
		groups, err := registry.Finalize()
		require.NoError(t, err)
		want := 4
		if share {
			want = 2
		}
		require.Len(t, groups, want, "share=%v", share)
	}
}

// TestTransformPlanWithLayoutsReadsLayoutsOnDemand checks that a conversion
// without functions does not build the Go types of its values.
func TestTransformPlanWithLayoutsReadsLayoutsOnDemand(t *testing.T) {
	flat := &expr.AttributeExpr{Type: &expr.Object{{Name: "id", Attribute: &expr.AttributeExpr{Type: expr.String}}}}
	plan, err := NewTransformPlanWithLayouts(flat, flat, "", func() (*GoTypePlan, *GoTypePlan, error) {
		return nil, nil, fmt.Errorf("layouts are not needed")
	})
	require.NoError(t, err)
	require.Empty(t, plan.helpers)
}

// transformTestPlanWithLayouts plans a built-in conversion whose Go types are
// the design types. change can edit those of the source, side 0, and of the
// target, side 1.
func transformTestPlanWithLayouts(t *testing.T, source, target *expr.AttributeExpr, change func(side int, layout *GoTypePlan)) *TransformPlan {
	t.Helper()
	plan, err := NewTransformPlanWithLayouts(source, target, "", func() (*GoTypePlan, *GoTypePlan, error) {
		layouts := [2]*GoTypePlan{
			transformTestLayout(t, source, GoLayoutPolicy{UseDefault: true}),
			transformTestLayout(t, target, GoLayoutPolicy{UseDefault: true}),
		}
		for side, layout := range layouts {
			if change != nil {
				change(side, layout)
			}
		}
		return layouts[0], layouts[1], nil
	})
	require.NoError(t, err)
	return plan
}

// smallestTransformRoutes follows every route through the plan's calls that
// repeats no function, and returns the smallest one to each source type.
func smallestTransformRoutes(plan *TransformPlan) map[string]string {
	routes := make(map[string]string)
	active := make(map[TransformHelperID]bool)
	var visit func(*transformOperation, string)
	visit = func(operation *transformOperation, route string) {
		for _, call := range operation.calls {
			if active[call.helper] {
				continue
			}
			position := route + call.path
			name := plan.helpers[call.helper.index].Source.Type.Name()
			if smallest, ok := routes[name]; !ok || position < smallest {
				routes[name] = position
			}
			active[call.helper] = true
			visit(plan.operations[call.helper.index+1], position)
			delete(active, call.helper)
		}
	}
	visit(plan.operations[0], "")
	return routes
}
