package codegen

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/expr"
)

// validationCountedType counts reads of a named definition during collection.
type validationCountedType struct {
	expr.UserType
	reads int
}

// TestCollectValidationsRecursiveDiamond checks that adding routes through
// the same types neither repeats expansion nor changes validator names.
func TestCollectValidationsRecursiveDiamond(t *testing.T) {
	const levels = 4
	minimum := 2
	newType := func(name string) *expr.UserTypeExpr {
		return grpcValidationTraversalType(name, name, &expr.AttributeExpr{
			Type:       expr.String,
			Validation: &expr.ValidationExpr{MinLength: &minimum},
		})
	}
	var diamond [levels][2]*expr.UserTypeExpr
	for level := range diamond {
		diamond[level] = [2]*expr.UserTypeExpr{
			newType(fmt.Sprintf("Left%d", level)),
			newType(fmt.Sprintf("Right%d", level)),
		}
	}
	addBranches := func(parent *expr.UserTypeExpr, left, right expr.UserType) {
		fields := expr.AsObject(parent)
		*fields = append(*fields,
			&expr.NamedAttributeExpr{Name: "z", Attribute: &expr.AttributeExpr{
				Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: right}},
				Meta: expr.MetaExpr{"rpc:tag": {"2"}},
			}},
			&expr.NamedAttributeExpr{Name: "a", Attribute: &expr.AttributeExpr{
				Type: &expr.Array{ElemType: &expr.AttributeExpr{Type: left}},
				Meta: expr.MetaExpr{"rpc:tag": {"3"}},
			}},
		)
	}
	rootType := newType("Root")
	addBranches(rootType, diamond[0][0], diamond[0][1])
	root := &expr.AttributeExpr{Type: rootType}
	for level, pair := range diamond {
		next := diamond[(level+1)%levels]
		addBranches(pair[0], next[0], next[1])
		addBranches(pair[1], next[0], next[1])
	}
	sd := grpcTraversalServiceData()
	freezeTraversalMessages(t, sd, root)

	// Count definition reads only in validation collection. Every definition
	// needs one check for rules and one expansion in each walk. Comparing
	// two uses of the same definition costs at most two reads per edge.
	counted := map[expr.UserType]*validationCountedType{
		rootType: {UserType: rootType},
	}
	for _, pair := range diamond {
		for _, typ := range pair {
			counted[typ] = &validationCountedType{UserType: typ}
		}
	}
	root.Type = counted[rootType]
	for typ := range counted {
		fields := expr.AsObject(typ)
		for _, field := range (*fields)[1:] {
			element := expr.AsArray(field.Attribute.Type).ElemType
			element.Type = counted[element.Type.(expr.UserType)]
		}
	}
	source := grpcTraversalValidationSource()
	sd.protobuf.collectValidation(root, validateServer, source, "message", "message")
	t.Run("bounded reads", func(t *testing.T) {
		reads := 0
		for _, typ := range counted {
			reads += typ.reads
		}
		vertices := len(counted)
		edges := 2 * vertices
		require.LessOrEqual(t, reads, 3*vertices+2*edges)
	})
	t.Run("names match exhaustive paths", func(t *testing.T) {
		want := make(map[*protobufValidationRecord]protobufValidationSource)
		active := make(map[*protobufValidationRecord]bool)
		var exhaustive func(*expr.AttributeExpr, protobufValidationSource)
		exhaustive = func(attribute *expr.AttributeExpr, source protobufValidationSource) {
			switch actual := attribute.Type.(type) {
			case expr.UserType:
				record := sd.protobuf.validationRecord(attribute, validateServer)
				require.NotNil(t, record)
				if previous, ok := want[record]; !ok || compareProtobufValidationSources(source, previous) < 0 {
					want[record] = source
				}
				if active[record] {
					return
				}
				active[record] = true
				exhaustive(actual.Attribute(), source)
				delete(active, record)
			case *expr.Object:
				for _, field := range *actual {
					exhaustive(field.Attribute, source.field(field.Name))
				}
			case *expr.Array:
				exhaustive(actual.ElemType, source.arrayElement())
			}
		}
		exhaustive(root, source)
		require.Len(t, sd.protobuf.validators, len(counted))
		for _, validator := range sd.protobuf.validators {
			expected := *validator
			require.Contains(t, want, validator)
			expected.source = want[validator]
			// Include the whole path, as a private name collision would.
			actualName, _ := grpcValidationName(validator, true)
			expectedName, _ := grpcValidationName(&expected, true)
			require.Equal(t, expectedName, actualName)
			require.Equal(t, expected.source.pathSteps, validator.source.pathSteps)
		}
	})
}

func (typ *validationCountedType) Attribute() *expr.AttributeExpr {
	typ.reads++
	return typ.UserType.Attribute()
}
