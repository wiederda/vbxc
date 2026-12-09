' Minimaler VBXD-Dienst für den Containerbetrieb.
'
' Bauen für Linux/amd64 (im Repository-Hauptverzeichnis):
'   vbxc build linux deploy/vbxd/BeispielDienst.vb -o deploy/vbxd/BeispielDienst.vbb
'
' Die API-Route /api/status ist geschützt, sobald in vbxd.json
' api.authentication.enabled gesetzt ist. /healthz stellt VBXD selbst bereit.

#use api

Sub OnStart()
    api.Route("GET", "/api/status", "GetStatus")
    api.Start()
End Sub

Sub OnStop()
    api.Stop()
End Sub

Function GetStatus(req)
    Return api.Response(200, "ok", "text/plain; charset=utf-8")
End Function
