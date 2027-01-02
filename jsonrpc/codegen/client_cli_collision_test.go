package codegen_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	goacodegen "goa.design/goa/v3/codegen"
	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/eval"
	"goa.design/goa/v3/expr"
	httpcodegen "goa.design/goa/v3/http/codegen"
	jsonrpccodegen "goa.design/goa/v3/jsonrpc/codegen"
)

// TestGeneratedJSONRPCReservedFlags ensures the envelope ID and the unrelated
// query attribute are both assigned by the real generated parser.
func TestGeneratedJSONRPCReservedFlags(t *testing.T) {
	root := expr.RunDSL(t, func() {
		dsl.Service("collision", func() {
			dsl.JSONRPC(func() { dsl.POST("/rpc") })
			dsl.Method("send", func() {
				dsl.Payload(func() {
					dsl.ID("id", dsl.String)
					dsl.Attribute("request_id", dsl.String)
					dsl.Required("id", "request_id")
				})
				dsl.JSONRPC(func() { dsl.Param("request_id") })
			})
		})
	})
	generation, err := goacodegen.NewGeneration("generated.local/gen", []eval.Root{root})
	require.NoError(t, err)
	servicePlan, err := service.NewPlan(root, generation, expr.NewExampleGenerator(root.API.RandomizerFactory))
	require.NoError(t, err)
	httpPlans, err := httpcodegen.NewJSONRPCPlans(generation, httpcodegen.PlanInput{Root: root, Service: servicePlan})
	require.NoError(t, err)
	jsonPlans, err := jsonrpccodegen.NewPlans(generation, jsonrpccodegen.PlanInput{Root: root, Service: servicePlan, HTTP: httpPlans[0]})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlan.Link())
	require.NoError(t, httpPlans[0].Link())
	plan := jsonPlans[0]
	require.NoError(t, plan.Link())
	files, err := service.Files(servicePlan)
	require.NoError(t, err)
	files = append(files, plan.ClientFiles()...)
	files = append(files, plan.ClientTypeFiles()...)
	files = append(files, plan.PathFiles()...)
	files = append(files, plan.ClientCLIFiles()...)
	dir := t.TempDir()

	for _, file := range files {
		_, err := file.Render(dir)
		require.NoError(t, err)
	}
	moduleDir := filepath.Join(dir, goacodegen.Gendir)
	workingDir, err := os.Getwd()
	require.NoError(t, err)
	repository := filepath.Clean(filepath.Join(workingDir, "..", ".."))
	module := fmt.Sprintf("module generated.local/gen\n\ngo 1.26\n\nrequire goa.design/goa/v3 v3.0.0\n\nreplace goa.design/goa/v3 => %s\n", repository)
	require.NoError(t, os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte(module), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(moduleDir, "cli_test.go"), []byte(generatedJSONRPCReservedFlagsTest), 0o600))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-mod=mod", "./...")
	cmd.Dir = moduleDir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
}

const generatedJSONRPCReservedFlagsTest = `package cli_test

import (
    "flag"
    "os"
    "testing"

    "github.com/stretchr/testify/require"
    gencli "generated.local/gen/jsonrpc/cli/test_api"
    svc "generated.local/gen/collision"
    goahttp "goa.design/goa/v3/http"
)

func TestReservedRequestID(t *testing.T) {
    savedArgs, savedFlags := os.Args, flag.CommandLine
    t.Cleanup(func() { os.Args, flag.CommandLine = savedArgs, savedFlags })
    os.Args = []string{"collision-cli", "collision", "send", "--request-id", "envelope value", "--query-request-id", "query value"}
    flag.CommandLine = flag.NewFlagSet("collision-cli", flag.ContinueOnError)
    _, data, err := gencli.ParseEndpoint("http", "example.com", nil, goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
    require.NoError(t, err)
    payload := data.(*svc.SendPayload)
    require.Equal(t, "envelope value", payload.ID)
    require.Equal(t, "query value", payload.RequestID)
}
`
