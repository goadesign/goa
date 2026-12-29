{{/* import locals transport: res v */ -}}
{{ comment .Description }}
func {{ .Declaration.Name }}({{- range .ClientArgs }}{{ .VarName }} {{ .TypeRef }}, {{ end }}) {{ .ReturnTypeRef }} {
{{- if .OptionalBody }}
	res := &{{ .ReturnTypeName }}{}
	if body != nil {
		{{ .ClientCode }}
		res.{{ .ReturnTypeAttribute }} = {{ if .ReturnIsPrimitivePointer }}&{{ else if .ReturnIsUnion }}*{{ end }}v
	}
{{- else }}
{{- if .ClientCode }}
	{{ .ClientCode }}
	{{- if .ReturnTypeAttribute }}
		res := &{{ .ReturnTypeName }}{
			{{ .ReturnTypeAttribute }}: {{ if .ReturnIsPrimitivePointer }}&{{ else if .ReturnIsUnion }}*{{ end }}v,
		}
	{{- end }}
{{- end }}
{{- if .ReturnIsStruct }}
	{{- if not .ClientCode }}
	{{ if .ReturnTypeAttribute }}res{{ else }}v{{ end }} := &{{ .ReturnTypeName }}{}
	{{- end }}
{{- else if not .ClientArgs }}
	{{- /* The response carries no value, for example with Body(Empty). */}}
	var v {{ .ReturnTypeRef }}
{{- end }}
	{{- end }}
	{{ fieldCode . "client" }}
	return {{ if .ReturnTypeAttribute }}res{{ else }}v{{ end }}
}
