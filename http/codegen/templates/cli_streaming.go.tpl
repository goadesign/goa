{{/* import locals example client: dialer */ -}}
{{- if needDialer .Services }}
	var (
    dialer *websocket.Dialer
  )
  {
    dialer = websocket.DefaultDialer
  }
	{{ end }}
