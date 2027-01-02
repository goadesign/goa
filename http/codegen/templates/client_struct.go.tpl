{{ printf "%s lists the %s service endpoint HTTP clients." .ClientStructDeclaration.Name .Service.Name | comment }}
type {{ .ClientStructDeclaration.Name }} struct {
	{{- range .Endpoints }}
	{{ printf "%s is the HTTP client used to make requests to the %s endpoint." .ClientDoer.DocName .Method.Name | comment }}
	{{ .ClientDoer.Name }} goahttp.Doer
	{{ end }}
	// {{ .ClientFields.RestoreResponseBody }} controls whether the response bodies are reset after
	// decoding so they can be read again.
	{{ .ClientFields.RestoreResponseBody }} bool
	// {{ .ClientFields.BasePath }} is an unescaped URL path prefix, such as the Path field of a
	// url.URL returned by url.Parse, prepended to every request path. Leading,
	// trailing and repeated slashes are optional: "api/v1", "/api/v1" and
	// "/api/v1/" select the same prefix. A trailing slash is kept only for
	// routes whose path is "/". The prefix is escaped once, so "%2F" is sent as
	// "%252F". An empty {{ .ClientFields.BasePath }} or "/" leaves request paths unchanged.
	{{ .ClientFields.BasePath }} string
	// {{ .ClientFields.ResponseErrorDecoder }} decodes a response the generated decoder does not
	// recognize, such as a validation error written with a custom formatter.
	// It runs only for a response matched by no generated status or goa-error
	// case, where the decoder would otherwise return goahttp.ErrInvalidResponse.
	// A status code with a single declared error dispatches straight to that
	// error without checking goa-error. A nil hook, or a hook that returns a
	// nil error, keeps the fallback. The hook receives a copy of the response
	// whose body it can read; the original body stays owned by the decoder.
	// Like {{ .ClientFields.RestoreResponseBody }}, it is read when an endpoint closure is built
	// (for example c.Read()), so set it before calling the endpoint constructors.
	{{ .ClientFields.ResponseErrorDecoder }} func(*http.Response) error

	scheme     string
	host       string
	encoder    func(*http.Request) goahttp.Encoder
	decoder    func(*http.Response) goahttp.Decoder
	{{- if hasWebSocket . }}
	dialer goahttp.Dialer
	configurer *ConnConfigurer
	{{- end }}
}
