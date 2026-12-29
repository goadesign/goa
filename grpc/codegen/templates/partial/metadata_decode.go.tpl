{{- /*
Decodes one gRPC metadata value into its variable and validates it. VarName is
the metadata variable to read. An absent value is an error when the attribute is
required. Otherwise its variable gets the default value from the design, if any.
*/ -}}
{{- $source := .VarName }}
{{- with .Metadata }}
	{{- $vals := "vals" }}
	{{- if and .Slice (not .StringSlice) }}
		{{- $vals = printf "%sRaw" .VarName }}
	{{- end }}
	{{- if and .StringSlice (not .Required) (not .DefaultCode) }}
		{{ .VarName }} = {{ $source }}.Get({{ printf "%q" .Name }})
	{{- else }}
		if {{ $vals }} := {{ $source }}.Get({{ printf "%q" .Name }}); len({{ $vals }}) {{ if .Required }}== 0 {
			err = goa.MergeErrors(err, goa.MissingFieldError({{ printf "%q" .Name }}, "metadata"))
		} else {
		{{- else }}> 0 {
		{{- end }}
		{{- if or (eq .Type.Name "string") (eq .Type.Name "any") }}
			{{ .VarName }} = {{ if .Pointer }}&{{ end }}vals[0]
		{{- else if .StringSlice }}
			{{ .VarName }} = vals
		{{- else if .Slice }}
			{{- template "partial_slice_conversion" . }}
		{{- else }}
			{{ .VarName }}Raw := vals[0]
			{{ template "partial_type_conversion" . }}
		{{- end }}
		}
		{{- if .DefaultCode }} else {
			{{ .DefaultCode }}
		}
		{{- end }}
	{{- end }}
	{{- if .Validate }}
		{{ .Validate }}
	{{- end }}
{{- end }}
