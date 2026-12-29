{{- $dynamic := and .Endpoint.Method.ViewedResult (not .Endpoint.Method.ViewedResult.ViewName) -}}
{{ comment "Prepare upgrades and configures the WebSocket once without sending a message. Call it after authorization, application checks and any view selection. Otherwise the stream upgrades lazily." }}
func (s *{{ .VarDeclaration.Name }}) Prepare() error {
	{{- if $dynamic }}
	view := s.view
	if view == "" {
		view = "default"
	}
	switch view {
	{{- range .Endpoint.Method.ViewedResult.Views }}
	case {{ printf "%q" .Name }}:
	{{- end }}
	default:
		return goa.InvalidEnumValueError("view", view, []any{ {{ range .Endpoint.Method.ViewedResult.Views }}{{ printf "%q" .Name }}, {{ end }} })
	}
	{{- end }}
	s.once.Do(func() {
		{{- if $dynamic }}
		respHdr := make(http.Header)
		respHdr.Add("goa-view", view)
		conn, err := s.upgrader.Upgrade(s.w, s.r, respHdr)
		{{- else }}
		conn, err := s.upgrader.Upgrade(s.w, s.r, nil)
		{{- end }}
		if err != nil {
			s.upgradeErr = err
			return
		}
		{{- if $dynamic }}
		s.sentView = view
		{{- end }}
		if s.configurer != nil {
			conn = s.configurer(conn, s.cancel)
		}
		s.conn = conn
	})
	{{- if $dynamic }}
	if s.sentView != "" && view != s.sentView {
		return goa.InvalidEnumValueError("view", view, []any{s.sentView})
	}
	{{- end }}
	return s.upgradeErr
}
