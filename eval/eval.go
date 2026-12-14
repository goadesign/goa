package eval

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"unicode"
)

// RunDSL iterates through the root expressions and calls WalkSets on each to
// retrieve the expression sets. It iterates over the expression sets multiple
// times to first execute the DSL, then validate the resulting expressions and
// lastly to finalize them. The executed DSL may register additional roots
// during initial execution via Register to have them be executed (last) in the
// same run.
func RunDSL() error {
	roots, err := Context.Roots()
	if err != nil {
		return err
	}
	if len(roots) == 0 {
		return nil
	}
	executed := 0
	recursed := 0
	for executed < len(roots) {
		recursed++
		start := executed
		executed = len(roots)
		for _, root := range roots[start:] {
			root.WalkSets(runSet)
		}
		if recursed > 100 {
			// Let's cross that bridge once we get there
			return fmt.Errorf("too many generated roots, infinite loop?")
		}
	}
	if Context.Errors != nil {
		return Context.Errors
	}
	for _, root := range roots {
		prepareSet(ExpressionSet{root})
		root.WalkSets(prepareSet)
	}
	for _, root := range roots {
		validateSet(ExpressionSet{root})
		root.WalkSets(validateSet)
	}
	if Context.Errors != nil {
		return Context.Errors
	}
	for _, root := range roots {
		finalizeSet(ExpressionSet{root})
		root.WalkSets(finalizeSet)
	}

	return nil
}

// Execute runs the given DSL to initialize the given expression. It returns
// true on success. It returns false and appends to Context.Errors on failure.
// Note that Run takes care of calling Execute on all expressions that implement
// Source. This function is intended for use by expressions that run the DSL at
// declaration time rather than store the DSL for execution by the dsl engine
// (usually simple independent expressions). The DSL should use ReportError to
// record DSL execution errors.
func Execute(fn func(), def Expression) bool {
	if fn == nil {
		return true
	}
	var startCount int
	if Context.Errors != nil {
		startCount = len(Context.Errors)
	}
	Context.Stack = append(Context.Stack, def)
	fn()
	Context.Stack = Context.Stack[:len(Context.Stack)-1]
	var endCount int
	if Context.Errors != nil {
		endCount = len(Context.Errors)
	}
	return endCount <= startCount
}

// Current returns the expression whose DSL is currently being executed.
// As a special case Current returns Top when the execution stack is empty.
func Current() Expression {
	current := Context.Stack.Current()
	if current == nil {
		return Top
	}
	return current
}

// ReportError records a DSL error for reporting post DSL execution. It accepts
// a format and values a la fmt.Printf.
func ReportError(fm string, vals ...any) {
	var suffix string
	if cur := Context.Stack.Current(); cur != nil {
		if name := cur.EvalName(); name != "" {
			suffix = fmt.Sprintf(" in %s", name)
		}
	} else {
		suffix = " (top level)"
	}
	err := fmt.Errorf(fm+suffix, vals...)
	file, line := DSLCallLocation()
	Context.Record(&Error{
		GoError: err,
		File:    file,
		Line:    line,
	})
}

// IncompatibleDSL should be called by DSL functions when they are invoked in an
// incorrect context (e.g. "Params" in "Service").
func IncompatibleDSL() {
	ReportError("invalid use of %s", caller())
}

// InvalidArgError records an invalid argument error. It is used by DSL
// functions that take dynamic arguments.
func InvalidArgError(expected string, actual any) {
	ReportError("cannot use %#v (type %s) as type %s", actual, reflect.TypeOf(actual), expected)
}

// TooFewArgError records a too few arguments error. It is used by DSL
// functions that take dynamic arguments.
func TooFewArgError() {
	ReportError("too few arguments given to %s", caller())
}

// TooManyArgError records a too many arguments error. It is used by DSL
// functions that take dynamic arguments.
func TooManyArgError() {
	ReportError("too many arguments given to %s", caller())
}

// ValidationErrors records the errors encountered when running Validate.
type ValidationErrors struct {
	Errors      []error
	Expressions []Expression
}

// Error implements the error interface.
func (verr *ValidationErrors) Error() string {
	msg := make([]string, len(verr.Errors))
	for i, err := range verr.Errors {
		expr := verr.Expressions[i]
		if file, line, ok := validationErrorLocation(expr); ok {
			msg[i] = fmt.Sprintf("[%s:%d] %s: %s", file, line, expr.EvalName(), err)
		} else {
			msg[i] = fmt.Sprintf("%s: %s", expr.EvalName(), err)
		}
	}
	return strings.Join(msg, "\n")
}

// Unwrap returns the individual validation errors in the order they were added.
func (verr *ValidationErrors) Unwrap() []error {
	return verr.Errors
}

// Merge merges validation errors into the target.
func (verr *ValidationErrors) Merge(err *ValidationErrors) {
	if err == nil {
		return
	}
	verr.Errors = append(verr.Errors, err.Errors...)
	verr.Expressions = append(verr.Expressions, err.Expressions...)
}

// Add adds a validation error to the target.
func (verr *ValidationErrors) Add(def Expression, format string, vals ...any) {
	verr.AddError(def, fmt.Errorf(format, vals...))
}

// AddError adds a validation error to the target. It merges a validation
// collection reached through single-error wrapping. A collection inside a
// multi-error stays with its siblings.
func (verr *ValidationErrors) AddError(def Expression, err error) {
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if validation, ok := cause.(*ValidationErrors); ok { //nolint:errorlint // Inspect this node alone so a collection's siblings survive.
			verr.Merge(validation)
			return
		}
	}
	verr.Errors = append(verr.Errors, err)
	verr.Expressions = append(verr.Expressions, def)
}

// runSet executes the DSL for all expressions in the given set. The expression
// DSLs may append to the set as they execute.
func runSet(set ExpressionSet) {
	executed := 0
	recursed := 0
	for executed < len(set) {
		recursed++
		for _, def := range set[executed:] {
			executed++
			if def == nil {
				continue
			}
			if source, ok := def.(Source); ok {
				Execute(source.DSL(), def)
			}
		}
		if recursed > 100 {
			Context.Record(&Error{GoError: fmt.Errorf("too many generated expressions, infinite loop?")})
			return
		}
	}
}

// prepareSet runs the pre validation steps on all the set expressions that
// define one.
func prepareSet(set ExpressionSet) {
	for _, def := range set {
		if def == nil {
			continue
		}
		if p, ok := def.(Preparer); ok {
			p.Prepare()
		}
	}
}

// validateSet runs the validation on all the set expressions that define one.
func validateSet(set ExpressionSet) {
	errors := &ValidationErrors{}
	for _, def := range set {
		if def == nil {
			continue
		}
		if validate, ok := def.(Validator); ok {
			if err := validate.Validate(); err != nil {
				errors.AddError(def, err)
			}
		}
	}
	if len(errors.Errors) > 0 {
		Context.Record(&Error{GoError: errors})
	}
}

// finalizeSet runs the finalizer on all the set expressions that define one.
func finalizeSet(set ExpressionSet) {
	for _, def := range set {
		if def == nil {
			continue
		}
		if f, ok := def.(Finalizer); ok {
			f.Finalize()
		}
	}
}

// caller returns the name of calling function.
func caller() string {
	var latest string
	for skip := 2; skip <= 5; skip++ {
		pc, _, _, ok := runtime.Caller(skip)
		if !ok {
			break
		}
		name := runtime.FuncForPC(pc).Name()
		if !strings.HasPrefix(name, "goa.design/goa/v3/dsl.") {
			break
		}
		caller := strings.Split(strings.TrimPrefix(name, "goa.design/goa/v3/dsl."), ".")[0]
		for _, first := range caller {
			if unicode.IsUpper(first) {
				latest = caller
			}
			break
		}
	}
	if latest != "" {
		return latest
	}
	return "<unknown>"
}
