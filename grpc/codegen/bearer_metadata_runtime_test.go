// This file compiles and runs the generated gRPC encoder and decoder of a
// method whose bearer token travels in metadata named "Authorization".
package codegen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen/service"
	d "goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestBearerTokenInAuthorizationMetadata checks that the generated client adds
// the Bearer prefix once and that the generated server removes it.
func TestBearerTokenInAuthorizationMetadata(t *testing.T) {
	root := expr.RunDSL(t, bearerMetadataDSL)
	generation, servicePlans := grpcServicePlans(t, []*expr.RootExpr{root})
	grpcPlans, err := NewPlans(generation, PlanInput{Root: root, Service: servicePlans[0]})
	require.NoError(t, err)
	require.NoError(t, generation.Freeze())
	require.NoError(t, servicePlans[0].Link())
	require.NoError(t, grpcPlans[0].Link())
	files, err := service.Files(servicePlans...)
	require.NoError(t, err)
	files = append(files, grpcPlans[0].ServerFiles()...)
	files = append(files, grpcPlans[0].ClientFiles()...)
	files = append(files, grpcPlans[0].ServerTypeFiles()...)
	files = append(files, grpcPlans[0].ClientTypeFiles()...)
	files = append(files, grpcPlans[0].ProtoFiles()...)

	directory := t.TempDir()
	writeProtobufDescriptorModule(t, directory)
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	require.NoError(t, os.WriteFile(filepath.Join(directory, "vault_test.go"), []byte(bearerMetadataRuntimeTest), 0o600))
	compileProtobufDescriptorModule(t, directory)
}

// bearerMetadataDSL maps a JWT to the capitalized metadata name, which makes
// the client add the Bearer prefix.
func bearerMetadataDSL() {
	jwt := d.JWTSecurity("jwt")
	d.Service("vault", func() {
		d.Method("open", func() {
			d.Security(jwt)
			d.Payload(func() {
				d.TokenField(1, "token", d.String)
				d.Required("token")
			})
			d.GRPC(func() {
				d.Metadata(func() {
					d.Attribute("token:Authorization")
				})
			})
		})
	})
}

const bearerMetadataRuntimeTest = `package vault_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	client "generated.local/gen/grpc/vault/client"
	server "generated.local/gen/grpc/vault/server"
	"generated.local/gen/vault"
	"google.golang.org/grpc/metadata"
)

func TestBearerToken(t *testing.T) {
	for _, token := range []string{"secret", "Bearer secret"} {
		md := metadata.MD{}
		message, err := client.EncodeOpenRequest(context.Background(), &vault.OpenPayload{Token: token}, &md)
		require.NoError(t, err)
		require.Equal(t, []string{"Bearer secret"}, md.Get("Authorization"))
		payload, err := server.DecodeOpenRequest(context.Background(), message, md)
		require.NoError(t, err)
		require.Equal(t, "secret", payload.(*vault.OpenPayload).Token)
	}
}
`
