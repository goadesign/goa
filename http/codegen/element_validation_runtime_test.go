// This fixture compiles generated HTTP code whose query parameters, headers
// and cookies have validations and defaults, then decodes real messages.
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

// TestGeneratedElementValidation checks that validation reads a decoded element
// as a value when it is required or when its field, its type or both define a
// default, and as a pointer otherwise. Result types follow the same rule.
func TestGeneratedElementValidation(t *testing.T) {
	root := expr.RunDSL(t, validatedElementsDSL)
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
	for _, file := range files {
		_, err := file.Render(directory)
		require.NoError(t, err)
	}
	testPath := filepath.Join(directory, "gen", "http", "products", "client", "element_validation_test.go")
	require.NoError(t, os.WriteFile(testPath, []byte(generatedElementValidationTest), 0o600))

	parallelHTTPTest(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-mod=readonly", "-count=1", "./gen/http/products/client")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "run generated element validation test:\n%s", output)
}

// validatedElementsDSL maps the same fields to every HTTP element that
// can be left out of a message.
func validatedElementsDSL() {
	pageSize := dsl.Type("PageSize", dsl.Int, func() {
		dsl.Minimum(1)
		dsl.Maximum(100)
	})
	order := dsl.Type("Order", dsl.String, func() {
		dsl.Enum("name", "price")
	})
	limit := dsl.Type("Limit", dsl.Int, func() {
		dsl.Minimum(1)
		dsl.Default(7)
	})
	fields := func() {
		dsl.Attribute("size", pageSize, func() {
			dsl.Default(20)
		})
		dsl.Attribute("order", order, func() {
			dsl.Default("name")
		})
		dsl.Attribute("limit", limit)
		dsl.Attribute("depth", limit, func() {
			dsl.Default(9)
		})
		dsl.Attribute("optional", pageSize)
	}
	page := dsl.ResultType("application/vnd.page", func() {
		dsl.TypeName("Page")
		dsl.Attributes(func() {
			fields()
			dsl.Attribute("total", dsl.Int, func() {
				dsl.Minimum(0)
			})
			dsl.Required("total")
		})
	})
	each := func(element func(string, ...any)) func() {
		return func() {
			for _, name := range []string{"size", "order", "limit", "depth", "optional"} {
				element(name)
			}
		}
	}
	viewed := func(element func(string, ...any)) func() {
		return func() {
			each(element)()
			element("total")
		}
	}
	dsl.Service("products", func() {
		dsl.Method("query", func() {
			dsl.Payload(fields)
			dsl.HTTP(func() {
				dsl.GET("/query")
				each(dsl.Param)()
			})
		})
		dsl.Method("header", func() {
			dsl.Payload(fields)
			dsl.Result(fields)
			dsl.HTTP(func() {
				dsl.GET("/header")
				each(dsl.Header)()
				dsl.Response(dsl.StatusOK, each(dsl.Header))
			})
		})
		dsl.Method("cookie", func() {
			dsl.Payload(fields)
			dsl.Result(fields)
			dsl.HTTP(func() {
				dsl.GET("/cookie")
				each(dsl.Cookie)()
				dsl.Response(dsl.StatusOK, each(dsl.Cookie))
			})
		})
		dsl.Method("viewed_header", func() {
			dsl.Result(page)
			dsl.HTTP(func() {
				dsl.GET("/viewed_header")
				dsl.Response(dsl.StatusOK, viewed(dsl.Header))
			})
		})
		dsl.Method("viewed_cookie", func() {
			dsl.Result(page)
			dsl.HTTP(func() {
				dsl.GET("/viewed_cookie")
				dsl.Response(dsl.StatusOK, viewed(dsl.Cookie))
			})
		})
	})
}

const generatedElementValidationTest = `package client

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	genserver "generated.local/gen/http/products/server"
	genproducts "generated.local/gen/products"
	goahttp "goa.design/goa/v3/http"
)

type (
	values  map[string]string
	decoder func(values) (any, error)

	viewDecoder func(values) (*genproducts.Page, error)
)

func decodeQuery(v values) (any, error) {
	r := httptest.NewRequest(http.MethodGet, "/query", nil)
	q := r.URL.Query()
	for name, value := range v {
		q.Set(name, value)
	}
	r.URL.RawQuery = q.Encode()
	p, err := genserver.DecodeQueryRequest(goahttp.NewMuxer(), goahttp.RequestDecoder)(r)
	return genproducts.HeaderResult(deref(p)), err
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

func decodeRequestHeader(v values) (any, error) {
	r := httptest.NewRequest(http.MethodGet, "/header", nil)
	for name, value := range v {
		r.Header.Set(name, value)
	}
	p, err := genserver.DecodeHeaderRequest(goahttp.NewMuxer(), goahttp.RequestDecoder)(r)
	return genproducts.HeaderResult(deref(p)), err
}

func decodeRequestCookie(v values) (any, error) {
	r := httptest.NewRequest(http.MethodGet, "/cookie", nil)
	for name, value := range v {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	p, err := genserver.DecodeCookieRequest(goahttp.NewMuxer(), goahttp.RequestDecoder)(r)
	return genproducts.HeaderResult(deref(p)), err
}

func decodeResponseHeader(v values) (any, error) {
	w := httptest.NewRecorder()
	for name, value := range v {
		w.Header().Set(name, value)
	}
	r, err := DecodeHeaderResponse(goahttp.ResponseDecoder, false, nil)(w.Result())
	if err != nil {
		return nil, err
	}
	return *r.(*genproducts.HeaderResult), nil
}

func decodeResponseCookie(v values) (any, error) {
	w := httptest.NewRecorder()
	for name, value := range v {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value})
	}
	r, err := DecodeCookieResponse(goahttp.ResponseDecoder, false, nil)(w.Result())
	if err != nil {
		return nil, err
	}
	return genproducts.HeaderResult(*r.(*genproducts.CookieResult)), nil
}

func decodeViewedHeader(v values) (*genproducts.Page, error) {
	w := httptest.NewRecorder()
	for name, value := range v {
		w.Header().Set(name, value)
	}
	r, err := DecodeViewedHeaderResponse(goahttp.ResponseDecoder, false, nil)(w.Result())
	if err != nil {
		return nil, err
	}
	return r.(*genproducts.Page), nil
}

func decodeViewedCookie(v values) (*genproducts.Page, error) {
	w := httptest.NewRecorder()
	for name, value := range v {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value})
	}
	r, err := DecodeViewedCookieResponse(goahttp.ResponseDecoder, false, nil)(w.Result())
	if err != nil {
		return nil, err
	}
	return r.(*genproducts.Page), nil
}

func TestViewedResults(t *testing.T) {
	optional := genproducts.PageSize(3)
	for name, decode := range (map[string]viewDecoder{
		"header": decodeViewedHeader,
		"cookie": decodeViewedCookie,
	}) {
		t.Run(name, func(t *testing.T) {
			got, err := decode(values{"total": "0"})
			require.NoError(t, err)
			require.Equal(t, &genproducts.Page{Size: 20, Order: "name", Limit: 7, Depth: 9}, got)

			got, err = decode(values{"total": "6", "size": "5", "order": "price", "limit": "2", "depth": "4", "optional": "3"})
			require.NoError(t, err)
			require.Equal(t, &genproducts.Page{Total: 6, Size: 5, Order: "price", Limit: 2, Depth: 4, Optional: &optional}, got)

			_, err = decode(nil)
			require.ErrorContains(t, err, "total")
			for field, invalid := range (values{"size": "0", "order": "other", "limit": "0", "depth": "0", "optional": "101", "total": "-1"}) {
				message := values{"total": "1"}
				message[field] = invalid
				_, err := decode(message)
				require.ErrorContains(t, err, field)
			}
		})
	}
}

func TestDefaultedAliases(t *testing.T) {
	optional := genproducts.PageSize(3)
	for name, decode := range map[string]decoder{
		"query":           decodeQuery,
		"request header":  decodeRequestHeader,
		"request cookie":  decodeRequestCookie,
		"response header": decodeResponseHeader,
		"response cookie": decodeResponseCookie,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := decode(nil)
			require.NoError(t, err)
			require.Equal(t, genproducts.HeaderResult{Size: 20, Order: "name", Limit: 7, Depth: 9}, got)

			got, err = decode(values{"size": "5", "order": "price", "limit": "2", "depth": "4", "optional": "3"})
			require.NoError(t, err)
			require.Equal(t, genproducts.HeaderResult{Size: 5, Order: "price", Limit: 2, Depth: 4, Optional: &optional}, got)

			for field, invalid := range (values{"size": "0", "order": "other", "limit": "0", "depth": "0", "optional": "101"}) {
				_, err := decode(values{field: invalid})
				require.ErrorContains(t, err, field)
			}
		})
	}
}
`
