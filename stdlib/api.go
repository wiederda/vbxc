//go:build !vbx_trim || vbxns_api

// HTTP-API für VBX-Programme.
//
// Die Funktionen gehören zum optionalen Modul "api" (#use api). Server,
// Routing und Sicherheit werden von der Runtime VBXD bereitgestellt; die
// Client-Funktionen (api.Get usw.) sind reine HTTP-Aufrufe und funktionieren
// überall, wo das Modul eingebunden ist.
package stdlib

import (
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"vbxc/host"
	valpkg "vbxc/value"
)

const apiClientTimeout = 30 * time.Second
const apiMaxResponseBytes = 16 << 20 // 16 MiB

func apiHost() (host.Host, valpkg.Value) {
	h := host.Get()
	if h == nil {
		return nil, valpkg.ErrorVal("api: Serverfunktionen nur in der Dienst-Runtime VBXD verfügbar")
	}
	return h, valpkg.Value{}
}

func apiMap(m map[string]valpkg.Value) valpkg.Value {
	return valpkg.Value{Kind: valpkg.KindMap, Map: m}
}

// apiHeaderMap wandelt eine VBX-Map in HTTP-Header um.
func apiHeaderMap(v valpkg.Value) http.Header {
	h := make(http.Header)
	if v.Kind != valpkg.KindMap {
		return h
	}
	for k, val := range v.Map {
		h.Set(k, valpkg.ToString(val))
	}
	return h
}

// apiIPMatch prüft, ob eine IP-Adresse exakt oder innerhalb eines
// CIDR-Netzes liegt. IPv4-in-IPv6-Adressen werden normalisiert.
func apiIPMatch(ipStr, pattern string) (bool, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false, fmt.Errorf("ungültige IP-Adresse %q", ipStr)
	}
	addr = addr.Unmap()
	pattern = strings.TrimSpace(pattern)
	if strings.Contains(pattern, "/") {
		prefix, err := netip.ParsePrefix(pattern)
		if err != nil {
			return false, fmt.Errorf("ungültiges CIDR-Netz %q", pattern)
		}
		return prefix.Contains(addr), nil
	}
	other, err := netip.ParseAddr(pattern)
	if err != nil {
		return false, fmt.Errorf("ungültige IP-Adresse oder CIDR %q", pattern)
	}
	return other.Unmap() == addr, nil
}

// apiDo führt einen externen HTTP-Aufruf aus und liefert Status, Body und
// Header als Map zurück. Fehler kommen als Fehlerwert.
func apiDo(method, url, body string, headers valpkg.Value) valpkg.Value {
	if strings.TrimSpace(url) == "" {
		return valpkg.ErrorVal("api: URL fehlt")
	}
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return valpkg.ErrorVal("api: ungültige Anfrage: " + err.Error())
	}
	for k, vals := range apiHeaderMap(headers) {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	client := &http.Client{Timeout: apiClientTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return valpkg.ErrorVal("api: Anfrage fehlgeschlagen: " + err.Error())
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, apiMaxResponseBytes+1))
	if err != nil {
		return valpkg.ErrorVal("api: Antwort konnte nicht gelesen werden: " + err.Error())
	}
	if len(data) > apiMaxResponseBytes {
		return valpkg.ErrorVal("api: Antwort überschreitet die Größenbegrenzung")
	}
	hdrs := make(map[string]valpkg.Value, len(resp.Header))
	for k, vals := range resp.Header {
		hdrs[k] = valpkg.StrVal(strings.Join(vals, ", "))
	}
	return apiMap(map[string]valpkg.Value{
		"status":  valpkg.NumVal(float64(resp.StatusCode)),
		"body":    valpkg.StrVal(string(data)),
		"headers": {Kind: valpkg.KindMap, Map: hdrs},
	})
}

func initAPIFunctions() {
	ns := "api"

	Register(ns+".Start", "api", "-", "Startet den HTTP-Server mit der konfigurierten Bind-Adresse und Sicherheit.", func(args []valpkg.Value) valpkg.Value {
		h, errVal := apiHost()
		if h == nil {
			return errVal
		}
		if err := h.APIStart(); err != nil {
			return valpkg.ErrorVal("api.Start: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Stop", "api", "-", "Stoppt den HTTP-Server.", func(args []valpkg.Value) valpkg.Value {
		h, errVal := apiHost()
		if h == nil {
			return errVal
		}
		if err := h.APIStop(); err != nil {
			return valpkg.ErrorVal("api.Stop: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Route", "api", "method, path, handler, [requireAuth]", "Registriert einen HTTP-Endpunkt. handler ist der Name einer Function (Rückgabe: Map oder String) oder eines Subs. requireAuth erzwingt auch für GET/HEAD einen Token.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 3 {
			return valpkg.ErrorVal("api.Route: Methode, Pfad und Handler benötigt")
		}
		method := strings.ToUpper(strings.TrimSpace(valpkg.ToString(args[0])))
		path := strings.TrimSpace(valpkg.ToString(args[1]))
		handler := strings.TrimSpace(valpkg.ToString(args[2]))
		switch method {
		case "GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE", "*":
		default:
			return valpkg.ErrorVal("api.Route: Methode muss GET, HEAD, OPTIONS, POST, PUT, PATCH, DELETE oder * sein")
		}
		if !strings.HasPrefix(path, "/") {
			return valpkg.ErrorVal("api.Route: Pfad muss mit '/' beginnen")
		}
		if handler == "" {
			return valpkg.ErrorVal("api.Route: Handler darf nicht leer sein")
		}
		requireAuth := len(args) >= 4 && valpkg.ToBool(args[3])
		h, errVal := apiHost()
		if h == nil {
			return errVal
		}
		if err := h.APIRoute(method, path, handler, requireAuth); err != nil {
			return valpkg.ErrorVal("api.Route: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Response", "api", "status, body, [contentType]", "Erstellt eine HTTP-Antwort als Map (status, body, contentType).", func(args []valpkg.Value) valpkg.Value {
		status := 200
		if len(args) >= 1 {
			if n := int(valpkg.ToFloatSafe(args, 0)); n >= 100 && n <= 599 {
				status = n
			}
		}
		body := ""
		if len(args) >= 2 {
			body = valpkg.ToString(args[1])
		}
		contentType := "text/plain; charset=utf-8"
		if len(args) >= 3 {
			if ct := strings.TrimSpace(valpkg.ToString(args[2])); ct != "" {
				contentType = ct
			}
		}
		resp := host.APIResponse{Status: status, Body: body, Headers: map[string]string{"Content-Type": contentType}}
		if h := host.Get(); h != nil {
			h.SetAPIResponse(resp)
		}
		return apiMap(map[string]valpkg.Value{
			"status":      valpkg.NumVal(float64(status)),
			"body":        valpkg.StrVal(body),
			"contentType": valpkg.StrVal(contentType),
			"headers":     {Kind: valpkg.KindMap, Map: map[string]valpkg.Value{"Content-Type": valpkg.StrVal(contentType)}},
		})
	})

	Register(ns+".IPMatch", "api", "ip, pattern", "Prüft, ob eine IP-Adresse mit einer einzelnen Adresse oder einem CIDR-Netz übereinstimmt (z. B. für OnAccess).", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 2 {
			return valpkg.ErrorVal("api.IPMatch: IP-Adresse und Muster benötigt")
		}
		ok, err := apiIPMatch(valpkg.ToString(args[0]), valpkg.ToString(args[1]))
		if err != nil {
			return valpkg.ErrorVal("api.IPMatch: " + err.Error())
		}
		return valpkg.BoolVal(ok)
	})

	Register(ns+".Get", "api", "url, [headers]", "Führt eine externe GET-Anfrage aus. Rückgabe: Map mit status, body, headers.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("api.Get: URL benötigt")
		}
		var headers valpkg.Value
		if len(args) >= 2 {
			headers = args[1]
		}
		return apiDo(http.MethodGet, valpkg.ToString(args[0]), "", headers)
	})

	Register(ns+".Post", "api", "url, [body], [headers]", "Führt eine externe POST-Anfrage aus. Rückgabe: Map mit status, body, headers.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("api.Post: URL benötigt")
		}
		body := ""
		if len(args) >= 2 {
			body = valpkg.ToString(args[1])
		}
		var headers valpkg.Value
		if len(args) >= 3 {
			headers = args[2]
		}
		return apiDo(http.MethodPost, valpkg.ToString(args[0]), body, headers)
	})

	Register(ns+".Put", "api", "url, [body], [headers]", "Führt eine externe PUT-Anfrage aus. Rückgabe: Map mit status, body, headers.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("api.Put: URL benötigt")
		}
		body := ""
		if len(args) >= 2 {
			body = valpkg.ToString(args[1])
		}
		var headers valpkg.Value
		if len(args) >= 3 {
			headers = args[2]
		}
		return apiDo(http.MethodPut, valpkg.ToString(args[0]), body, headers)
	})

	Register(ns+".Delete", "api", "url, [body], [headers]", "Führt eine externe DELETE-Anfrage aus. Rückgabe: Map mit status, body, headers.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("api.Delete: URL benötigt")
		}
		body := ""
		if len(args) >= 2 {
			body = valpkg.ToString(args[1])
		}
		var headers valpkg.Value
		if len(args) >= 3 {
			headers = args[2]
		}
		return apiDo(http.MethodDelete, valpkg.ToString(args[0]), body, headers)
	})
}

func init() { initAPIFunctions() }
