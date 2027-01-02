{{/* import locals transport: decodeErr decoded i rv */ -}}
	{{- if eq .Type.Name "array" }}
		{{ .VarName }}RawSlice := strings.Split({{ .VarName }}Raw, ",")
		{{ .VarName }} = make({{ goTypeRef .Type }}, len({{ .VarName }}RawSlice))
		for i, rv := range {{ .VarName }}RawSlice {
			// Array paths contain an additional escaped value per element.
			// Decode it after splitting so that an escaped comma stays inside
			// its element, preserving literal text when an external caller
			// sends an invalid escape.
			if decoded, decodeErr := url.PathUnescape(rv); decodeErr == nil {
				rv = decoded
			}
			{{- template "partial_slice_item_conversion" . }}
		}
	{{- else }}
		{{- template "partial_query_type_conversion" . }}
	{{- end }}
