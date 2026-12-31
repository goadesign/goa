// This file decides when a conversion plan can call a function it has already
// planned, and finds the position that orders each function's name.
package codegen

import (
	"fmt"
	"slices"
	"strings"

	"goa.design/goa/v3/expr"
)

type (
	// TransformLayouts returns the complete Go types of the source and target
	// values supplied to a conversion plan, including the fields beneath named
	// types. A plan calls it at most once, when the conversion first needs a
	// function.
	TransformLayouts func() (source, target *GoTypePlan, err error)

	// transformFunctions selects the function used by each call while a plan is
	// built.
	transformFunctions interface {
		// use returns the function that must convert types for this call. It
		// returns next.ID, and remembers next, when the plan needs another body.
		use(types transformPair, next TransformHelper) (TransformHelperID, error)
		// leave reports that the body of the last function planned for types is
		// complete.
		leave(types transformPair)
	}

	// transformEnclosingFunctions holds the functions whose bodies are being
	// planned. Only a call inside a body can use its function, which ends
	// recursive types.
	transformEnclosingFunctions map[transformPair]TransformHelperID

	// transformSharedFunctions holds every function planned so far. A call uses
	// one when TransformHelperRegistry would give both the same declaration.
	transformSharedFunctions struct {
		plan         *TransformPlan
		layouts      TransformLayouts
		sourceLayout *GoTypePlan
		targetLayout *GoTypePlan
		planned      map[transformFunctionTypes][]transformPlannedFunction
	}

	// transformFunctionTypes holds the exact copied types converted by a
	// function body and those of its parameter and result. They differ when a
	// custom union conversion passes a wrapper to the function.
	transformFunctionTypes struct {
		body      transformPair
		signature transformPair
	}

	// transformPlannedFunction is one function that later calls can use.
	transformPlannedFunction struct {
		id    TransformHelperID
		facts transformFunctionFacts
	}

	// transformFunctionFacts holds what decides the code of one function, apart
	// from the functions it calls.
	transformFunctionFacts struct {
		source       *expr.AttributeExpr
		target       *expr.AttributeExpr
		sourceLayout *GoTypePlan
		targetLayout *GoTypePlan
	}
)

// use returns the function being planned for types, if any.
func (f transformEnclosingFunctions) use(types transformPair, next TransformHelper) (TransformHelperID, error) {
	if id, ok := f[types]; ok {
		return id, nil
	}
	f[types] = next.ID
	return next.ID, nil
}

// leave ends the body that calls for types could use.
func (f transformEnclosingFunctions) leave(types transformPair) {
	delete(f, types)
}

// use returns the planned function that converts the same types with the same
// rules between the same Go types. A field that is reached again uses its own
// function without asking the hooks. This ends recursive types even when the
// hooks never let two fields share a function.
func (f *transformSharedFunctions) use(types transformPair, next TransformHelper) (TransformHelperID, error) {
	if f.sourceLayout == nil {
		source, target, err := f.layouts()
		if err != nil {
			return TransformHelperID{}, fmt.Errorf("plan transform layouts: %w", err)
		}
		f.sourceLayout, f.targetLayout = source, target
	}
	source, target, err := f.plan.helperLayouts(next, f.sourceLayout, f.targetLayout)
	if err != nil {
		return TransformHelperID{}, err
	}
	facts := transformFunctionFacts{
		source:       next.Source,
		target:       next.Target,
		sourceLayout: source,
		targetLayout: target,
	}
	key := transformFunctionTypes{
		body:      types,
		signature: transformPair{source: next.Source.Type, target: next.Target.Type},
	}
	for _, function := range f.planned[key] {
		sameField := function.facts.source == facts.source && function.facts.target == facts.target
		if transformFunctionLayoutsEqual(function.facts, facts) &&
			(sameField || transformFunctionRulesEqual(f.plan.program, function.facts, facts)) {
			return function.id, nil
		}
	}
	f.planned[key] = append(f.planned[key], transformPlannedFunction{id: next.ID, facts: facts})
	return next.ID, nil
}

// leave keeps the function for later calls.
func (*transformSharedFunctions) leave(transformPair) {}

// transformFunctionFactsEqual reports whether two functions of one program have
// the same code whenever they call the same functions. Different Go types
// reject sharing before transport hooks walk source and target fields.
func transformFunctionFactsEqual(program *TransformProgram, left, right transformFunctionFacts) bool {
	return transformFunctionLayoutsEqual(left, right) && transformFunctionRulesEqual(program, left, right)
}

// transformFunctionLayoutsEqual reports whether two functions accept and return
// the same Go types.
func transformFunctionLayoutsEqual(left, right transformFunctionFacts) bool {
	return transformGoLayoutsEqual(left.sourceLayout, right.sourceLayout, true, make(map[transformGoLayoutPair]struct{})) &&
		transformGoLayoutsEqual(left.targetLayout, right.targetLayout, true, make(map[transformGoLayoutPair]struct{}))
}

// transformFunctionRulesEqual reports whether program converts both functions'
// attributes in the same way.
func transformFunctionRulesEqual(program *TransformProgram, left, right transformFunctionFacts) bool {
	return transformProgramFactsEqual(program, left, right) &&
		transformSemanticAttributesEqual(left.source, right.source, make(map[transformSemanticAttributePair]struct{})) &&
		transformSemanticAttributesEqual(left.target, right.target, make(map[transformSemanticAttributePair]struct{}))
}

// transformProgramFactsEqual asks the hooks of a custom program whether two
// functions have the same conversion inputs. Hooks that do not say must see the
// same complete attributes.
func transformProgramFactsEqual(program *TransformProgram, left, right transformFunctionFacts) bool {
	if program == nil {
		return true
	}
	if program.hooks.SameHelperDefinition == nil {
		return transformAttributesEqual(left.source, right.source, make(map[transformAttributePair]struct{})) &&
			transformAttributesEqual(left.target, right.target, make(map[transformAttributePair]struct{}))
	}
	return program.hooks.SameHelperDefinition(left.source, left.target, right.source, right.target)
}

// locateHelpers gives each function the smallest position that calls it, where
// a position never passes through one function twice. It follows calls in
// position order, whatever order the bodies make them in, and enters each
// function once. The first position found is the smallest: a smaller one would
// leave the current path at an earlier call, and every function that call leads
// to without returning to the current path was already entered.
func (p *TransformPlan) locateHelpers() {
	located := make([]bool, len(p.helpers))
	var visit func(*transformOperation, string)
	visit = func(operation *transformOperation, position string) {
		calls := slices.Clone(operation.calls)
		slices.SortStableFunc(calls, func(left, right transformCall) int {
			return strings.Compare(left.path, right.path)
		})
		for _, call := range calls {
			index := call.helper.index
			if located[index] {
				continue
			}
			located[index] = true
			p.helpers[index].location.encoded = position + call.path
			visit(p.operations[index+1], position+call.path)
		}
	}
	visit(p.operations[0], "")
	for index := range p.definitions {
		definition := &p.definitions[index]
		definition.Location = p.helpers[definition.helpers[0]].location
		for _, helper := range definition.helpers[1:] {
			if location := p.helpers[helper].location; location.Compare(definition.Location) < 0 {
				definition.Location = location
			}
		}
	}
}
