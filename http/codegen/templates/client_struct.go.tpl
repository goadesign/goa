{{ printf "%s lists the %s service endpoint HTTP clients." .ClientStructDeclaration.Name .Service.Name | comment }}
type {{ .ClientStructDeclaration.Name }} struct {
	{{- range .Endpoints }}
	{{ printf "%s Doer is the HTTP client used to make requests to the %s endpoint." .Method.VarName .Method.Name | comment }}
	{{ .Method.VarName }}Doer goahttp.Doer
	{{ end }}
	// RestoreResponseBody controls whether the response bodies are reset after
	// decoding so they can be read again.
	RestoreResponseBody bool
	// BasePath is an unescaped URL path prefix, such as the Path field of a
	// url.URL returned by url.Parse, prepended to every request path. Leading,
	// trailing and repeated slashes are optional: "api/v1", "/api/v1" and
	// "/api/v1/" select the same prefix. A trailing slash is kept only for
	// routes whose path is "/". The prefix is escaped once, so "%2F" is sent as
	// "%252F". An empty BasePath or "/" leaves request paths unchanged.
	BasePath string

	scheme     string
	host       string
	encoder    func(*http.Request) goahttp.Encoder
	decoder    func(*http.Response) goahttp.Decoder
	{{- if hasWebSocket . }}
	dialer goahttp.Dialer
	configurer *ConnConfigurer
	{{- end }}
}
