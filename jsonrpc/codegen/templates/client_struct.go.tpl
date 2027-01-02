{{ printf "%s lists the %s service endpoint HTTP clients." .ClientStructDeclaration.Name .Service.Name | comment }}
type {{ .ClientStructDeclaration.Name }} struct {
	{{ printf "%s is the HTTP client used to make requests to the %s service." .ClientFields.Doer .Service.Name | comment }}
	{{ .ClientFields.Doer }} goahttp.Doer
	{{- range .Endpoints }}
	{{- if .ClientDoer.Name }}
	{{ printf "%s is the HTTP client used to make requests to the %s endpoint." .ClientDoer.DocName .Method.Name | comment }}
	{{ .ClientDoer.Name }} goahttp.Doer
	{{- end }}
	{{- end }}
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

	scheme     string
	host       string
	encoder    func(*http.Request) goahttp.Encoder
	decoder    func(*http.Response) goahttp.Decoder
}
{{ printf "%s reuses byte buffers while requests are encoded." .BufferPool.Name | comment }}
var {{ .BufferPool.Name }} = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}
