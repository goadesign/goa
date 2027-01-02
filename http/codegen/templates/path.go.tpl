{{ range .Routes }}// {{ .PathInit.Description }}
{{- $args := .PathInit.ServerArgs }}
{{- if $.Client }}{{ $args = .PathInit.ClientArgs }}{{ end }}
func {{ if $.Client }}{{ .PathInit.ClientDeclaration.Name }}{{ else }}{{ .PathInit.Declaration.Name }}{{ end }}({{ range $args }}{{ .VarName }} {{ .TypeRef }}, {{ end }}) {{ .PathInit.ReturnTypeRef }} {
{{- .PathInit.ServerCode }}
}
{{ end }}
