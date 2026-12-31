package generator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
)

// TestGeneratedAuthoredCollectionExamples exercises named collection examples
// while planning and rendering the service and its HTTP and gRPC transports.
func TestGeneratedAuthoredCollectionExamples(t *testing.T) {
	for _, tc := range []struct {
		name       string
		collection func(expr.UserType) expr.DataType
		want       string
	}{
		{
			name: "map of named arrays",
			collection: func(item expr.UserType) expr.DataType {
				row := dsl.Type("Row", dsl.ArrayOf(item), func() {
					dsl.Example([]dsl.Val{{"itemID": "keep-row"}})
				})
				return dsl.MapOf(dsl.String, row)
			},
			want: `[{"itemID":"keep-row"}]`,
		},
		{
			name: "array of named maps",
			collection: func(item expr.UserType) expr.DataType {
				table := dsl.Type("Table", dsl.MapOf(dsl.String, item), func() {
					dsl.Example(map[string]dsl.Val{"first": {"itemID": "keep-table"}})
				})
				return dsl.ArrayOf(table)
			},
			want: `{"first":{"itemID":"keep-table"}}`,
		},
		{
			name: "nested ArrayVal and MapVal",
			collection: func(item expr.UserType) expr.DataType {
				shelf := dsl.Type("Shelf", dsl.ArrayOf(dsl.MapOf(dsl.String, item)), func() {
					dsl.Example(expr.ArrayVal{expr.MapVal{"first": dsl.Val{"itemID": "keep-shelf"}}})
				})
				return dsl.MapOf(dsl.String, shelf)
			},
			want: `[{"first":{"itemID":"keep-shelf"}}]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := codegen.RunDSL(t, func() {
				item := dsl.Type("Item", func() {
					dsl.Field(1, "itemID", dsl.String)
				})
				collection := tc.collection(item)
				dsl.Service("Catalog", func() {
					dsl.Method("List", func() {
						dsl.Payload(func() { dsl.Field(1, "entries", collection) })
						dsl.HTTP(func() { dsl.POST("/list") })
						dsl.GRPC(func() {})
					})
				})
			})

			plan := mustTestPlan(t, "generated.local/gen", []eval.Root{root}, planServiceData, planTransportData)
			example := plan.Service(root).Services().Get("Catalog").Method("List").PayloadEx
			payload, err := json.Marshal(example)
			require.NoError(t, err)
			require.Contains(t, string(payload), tc.want)

			files, err := testTransportFiles(plan)
			require.NoError(t, err)
			dir := t.TempDir()
			renderGeneratedFiles(t, dir, files)
			httpCLI, err := os.ReadFile(filepath.Join(dir, "gen", "http", "catalog", "client", "cli.go"))
			require.NoError(t, err)
			require.Contains(t, string(httpCLI), "keep-")
			require.FileExists(t, filepath.Join(dir, "gen", "grpc", "catalog", "client", "cli.go"))
		})
	}
}
