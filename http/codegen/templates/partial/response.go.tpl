{{/* import locals transport: body enc val */ -}}
	{{- $servBodyLen := len .ServerBody }}
	{{- if gt $servBodyLen 0 }}
	enc := encoder(ctx, w)
		{{- if and (gt $servBodyLen 1) $.ViewedResult }}
	var body any
	switch res.View	{
			{{- range $.ViewedResult.Views }}
	case {{ printf "%q" .Name }}{{ if eq .Name "default" }}, ""{{ end }}:
		{{- $vsb := (viewedServerBody $.ServerBody .Name) }}
		body = {{ $vsb.Init.Declaration.Name }}({{ range $vsb.Init.ServerArgs }}{{ .Ref }}, {{ end }})
			{{- end }}
	}
		{{- else if (index .ServerBody 0).Init }}
			{{- if .ErrorHeader }}
	var body any
	if formatter != nil {
		body = formatter(ctx, {{ (index (index .ServerBody 0).Init.ServerArgs 0).Ref }})
	} else {
			{{- end }}
	body {{ if not .ErrorHeader}}:{{ end }}= {{ (index .ServerBody 0).Init.Declaration.Name }}({{ range (index .ServerBody 0).Init.ServerArgs }}{{ .Ref }}, {{ end }})
			{{- if .ErrorHeader }}
	}
			{{- end }}
		{{- else }}
	body := res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .ResultAttr }}.{{ .ResultAttr }}{{ end }}
		{{- end }}
	{{- end }}
	{{- range .Headers }}
		{{- $initDef := and (or .FieldPointer .Slice) .DefaultValue (not $.TagName) }}
		{{- $checkNil := and (or .FieldPointer .Slice (eq .Type.Name "bytes") (eq .Type.Name "any") $initDef) (not $.TagName) }}
		{{- if $checkNil }}
	if res{{ if .FieldName }}.{{ end }}{{ if $.ViewedResult }}Projected.{{ end }}{{ if .FieldName }}{{ .FieldName }}{{ end }} != nil {
		{{- end }}

		{{- if and (eq .Type.Name "string") (not (isAliased .FieldType)) }}
	w.Header().Set("{{ .CanonicalName }}", {{ if or .FieldPointer $.ViewedResult }}*{{ end }}res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .FieldName }}.{{ .FieldName }}{{ end }})
		{{- else }}
{{- if not $checkNil }}
{
{{- end }}
			{{- if isAliased .FieldType }}
	val := {{ goTypeRef .Type }}({{ if .FieldPointer }}*{{ end }}res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .FieldName }}.{{ .FieldName }}{{ end }})
			{{- else }}
	val := res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .FieldName }}.{{ .FieldName }}{{ end }}
			{{- end }}
			{{- if eq .Type.Name "array" }}
	if len(val) == 0 {
		w.Header().Set("{{ .CanonicalName }}", "")
	} else {
		w.Header().Del("{{ .CanonicalName }}")
	}
	for _, e := range val {
		{{ template "partial_header_conversion" (headerConversionData .Type.ElemType.Type "es" true "e") }}
		w.Header().Add("{{ .CanonicalName }}", es)
	}
			{{- else }}
	{{ template "partial_header_conversion" (headerConversionData .Type (printf "%ss" .VarName) (or (isAliased .FieldType) (not .FieldPointer)) "val") }}
	w.Header().Set("{{ .CanonicalName }}", {{ .VarName }}s)
			{{- end }}
{{- if not $checkNil }}
}
{{- end }}
		{{- end }}

		{{- if $initDef }}
	{{ if $checkNil }} } else { {{ else }}if res{{ if $.ViewedResult }}.Projected{{ end }}.{{ .FieldName }} == nil { {{ end }}
			{{- if and (eq .Type.Name "array") .DefaultValue }}
		w.Header().Del("{{ .CanonicalName }}")
				{{- $elem := .Type.ElemType.Type }}
				{{- $name := .CanonicalName }}
				{{- range .DefaultValue }}
		w.Header().Add("{{ $name }}", "{{ printValue $elem . }}")
				{{- end }}
			{{- else }}
		w.Header().Set("{{ .CanonicalName }}", "{{ printValue .Type .DefaultValue }}")
			{{- end }}
		{{- end }}

		{{- if or $checkNil $initDef }}
	}
		{{- end }}

	{{- end }}

	{{- range .Cookies }}
		{{- $initDef := and (or .FieldPointer .Slice) .DefaultValue }}
		{{- $checkNil := and (or .FieldPointer .Slice (eq .Type.Name "bytes") (eq .Type.Name "any") $initDef) }}
		{{- $val := printf "%sVal" .VarName }}
		{{- $conv := $val }}
		{{- if or (not $checkNil) $initDef }}
	{
		{{- end }}
		{{- if $initDef }}
			{{- $conv = .VarName }}
	var {{ $val }} string
		{{- end }}
		{{- if $checkNil }}
	if res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .FieldName }}.{{ .FieldName }}{{ end }} != nil {
		{{- end }}

		{{- if and (eq .Type.Name "string") (not (isAliased .FieldType)) }}
	{{ $conv }} := {{ if or .FieldPointer $.ViewedResult }}*{{ end }}res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .FieldName }}.{{ .FieldName }}{{ end }}
		{{- else }}
			{{- if isAliased .FieldType }}
	{{ .VarName }}raw := {{ goTypeRef .Type }}({{ if .FieldPointer }}*{{ end }}res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .FieldName }}.{{ .FieldName }}{{ end }})
	{{ template "partial_header_conversion" (headerConversionData .Type $conv true (printf "%sraw" .VarName)) }}
			{{- else }}
	{{ .VarName }}raw := res{{ if $.ViewedResult }}.Projected{{ end }}{{ if .FieldName }}.{{ .FieldName }}{{ end }}
	{{ template "partial_header_conversion" (headerConversionData .Type $conv (not .FieldPointer) (printf "%sraw" .VarName)) }}
			{{- end }}
		{{- end }}

		{{- if $initDef }}
		{{ $val }} = {{ .VarName }}
	} else {
		{{ $val }} = "{{ printValue .Type .DefaultValue }}"
	}
		{{- end }}
		http.SetCookie(w, &http.Cookie{
			Name: {{ printf "%q" .HTTPName }},
			Value: {{ $val }},
			{{- if .MaxAge }}
			MaxAge: {{ .MaxAge }},
			{{- end }}
			{{- if .Path }}
			Path: {{ printf "%q" .Path }},
			{{- end }}
			{{- if .Domain }}
			Domain: {{ printf "%q" .Domain }},
			{{- end }}
			{{- if .Secure }}
			Secure: true,
			{{- end }}
			{{- if .HTTPOnly }}
			HttpOnly: true,
			{{- end }}
			{{- if .SameSite }}
			SameSite: {{ .SameSite }},
			{{- end }}
		})
	}

	{{- end }}

	{{- if .ErrorHeader }}
	w.Header().Set("goa-error", {{ printf "%q" .ErrorHeader }})
	{{- end }}
	w.WriteHeader({{ .StatusCode }})
