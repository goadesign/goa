{{ printf "%s creates HTTP clients for all the %s service servers." .ClientInitDeclaration.Name .Service.Name | comment }}
func {{ .ClientInitDeclaration.Name }}(
	scheme string,
	host string,
	doer goahttp.Doer,
	enc func(*http.Request) goahttp.Encoder,
	dec func(*http.Response) goahttp.Decoder,
	restoreBody bool,
) *{{ .ClientStructDeclaration.Name }} {
	return &{{ .ClientStructDeclaration.Name }}{
		{{ .ClientFields.Doer }}:                doer,
		{{- range .Endpoints }}
		{{- if .ClientDoer.Name }}
		{{ .ClientDoer.Name }}: doer,
		{{- end }}
		{{- end }}
		{{ .ClientFields.RestoreResponseBody }}: restoreBody,
		scheme:              scheme,
		host:                host,
		decoder:             dec,
		encoder:             enc,
	}
}
