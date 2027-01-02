package codegen

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/codegen/service"
	"goa.design/goa/v3/dsl"
	"goa.design/goa/v3/expr"
)

// TestGeneratedClientMarshalsTextQueryFields exercises custom text values
// through the generated client, URL, and server decoder.
func TestGeneratedClientMarshalsTextQueryFields(t *testing.T) {
	root := expr.RunDSL(t, func() {
		legacyID := dsl.Type("LegacyID", dsl.String)
		uuid := func() {
			dsl.Format(dsl.FormatUUID)
			dsl.Meta("struct:field:type", "uuid.UUID", "github.com/google/uuid")
		}
		token := func() {
			dsl.Meta("struct:field:type", "model.Token", "generated.local/model")
		}
		dsl.Service("products", func() {
			dsl.Method("find", func() {
				dsl.Payload(func() {
					dsl.Attribute("product_id", dsl.String, uuid)
					dsl.Attribute("other_product_id", dsl.String, uuid)
					dsl.Attribute("token", dsl.String, token)
					dsl.Attribute("optional", dsl.String, token)
					dsl.Attribute("legacy", legacyID, func() {
						dsl.Meta("struct:field:type", "model.LegacyID", "generated.local/model")
					})
					dsl.Required("product_id", "other_product_id", "token", "legacy")
				})
				dsl.HTTP(func() {
					dsl.GET("/products/{product_id}")
					dsl.Param("other_product_id:other")
					dsl.Param("token")
					dsl.Param("optional")
					dsl.Param("legacy")
				})
			})
		})
	})
	plan := linkedHTTPPlanForRoot(t, root)
	files, err := service.Files(plan.servicePlan)
	require.NoError(t, err)
	files = append(files, plan.ClientFiles()...)
	files = append(files, plan.ClientTypeFiles()...)
	files = append(files, plan.ServerFiles()...)
	files = append(files, plan.ServerTypeFiles()...)
	files = append(files, plan.PathFiles()...)
	directory := t.TempDir()
	writeHTTPGeneratedModule(t, directory)
	modelDir := filepath.Join(directory, "model")
	require.NoError(t, os.Mkdir(modelDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(modelDir, "token.go"), []byte(queryTextModel), 0o600))
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	clientDir := filepath.Join(directory, "gen", "http", "products", "client")
	require.NoError(t, os.WriteFile(filepath.Join(clientDir, "query_text_test.go"), []byte(generatedQueryTextTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "./gen/http/products/client")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated query text test:\n%s", output)
}

const queryTextModel = `package model

import "errors"

var ErrInvalidToken = errors.New("invalid token")

type Token [1]byte

func (Token) String() string { return "debug output" }

func (token *Token) MarshalText() ([]byte, error) {
	if token[0] == 0 {
		return nil, ErrInvalidToken
	}
	return []byte{'t', '/', token[0]}, nil
}

func (token *Token) UnmarshalText(text []byte) error {
	if len(text) != 3 || text[0] != 't' || text[1] != '/' {
		return ErrInvalidToken
	}
	token[0] = text[2]
	return nil
}

type LegacyID string

func (id *LegacyID) UnmarshalText(text []byte) error {
	*id = LegacyID(text)
	return nil
}
`

const generatedQueryTextTest = `package client

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"generated.local/gen/http/products/server"
	"generated.local/gen/products"
	"generated.local/model"
	goahttp "goa.design/goa/v3/http"
)

type queryDoer func(*http.Request) (*http.Response, error)

func (do queryDoer) Do(request *http.Request) (*http.Response, error) { return do(request) }

func TestQueryTextRoundTrip(t *testing.T) {
	productID := uuid.MustParse("01234567-89ab-cdef-0123-456789abcdef")
	otherID := uuid.MustParse("fedcba98-7654-3210-fedc-ba9876543210")
	payload := &products.FindPayload{ProductID: productID, OtherProductID: otherID, Token: model.Token{'+'}, Legacy: "prior wire value"}
	mux := goahttp.NewMuxer()
	decode := server.DecodeFindRequest(mux, goahttp.RequestDecoder)
	mux.Handle(http.MethodGet, "/products/{product_id}", func(w http.ResponseWriter, r *http.Request) {
		decoded, err := decode(r)
		require.NoError(t, err)
		require.Equal(t, payload, decoded)
		w.WriteHeader(http.StatusNoContent)
	})
	sent := 0
	client := NewClient("http", "example.test", queryDoer(func(request *http.Request) (*http.Response, error) {
		sent++
		require.Equal(t, "/products/"+productID.String(), request.URL.Path)
		query := request.URL.Query()
		require.Equal(t, otherID.String(), query.Get("other"))
		require.Equal(t, "t/+", query.Get("token"))
		require.Equal(t, "prior wire value", query.Get("legacy"))
		if payload.Optional == nil {
			require.False(t, query.Has("optional"))
		} else {
			require.Equal(t, "t/&", query.Get("optional"))
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response.Result(), nil
	}), goahttp.RequestEncoder, goahttp.ResponseDecoder, false)
	find := client.Find()
	_, err := find(t.Context(), payload)
	require.NoError(t, err)
	optional := model.Token{'&'}
	payload.Optional = &optional
	_, err = find(t.Context(), payload)
	require.NoError(t, err)
	payload.Token = model.Token{}
	_, err = find(t.Context(), payload)
	require.ErrorIs(t, err, model.ErrInvalidToken)
	var encodingError *goahttp.ClientError
	require.ErrorAs(t, err, &encodingError)
	require.Equal(t, "encoding_error", encodingError.Name)
	require.Contains(t, encodingError.Message, "query parameter \"token\"")
	require.Equal(t, 2, sent)
}
`
