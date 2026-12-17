//go:build !vbx_trim || vbxns_service

package stdlib

import (
	"vbxc/host"
	valpkg "vbxc/value"
)

// checkServicePermission prüft eine Dienststeuerungsaktion gegen die
// VBXD-Konfiguration. Ohne Host (etwa unter VBXR) bleibt das bisherige
// Verhalten unverändert. Die Prüfung sitzt bewusst im Builtin und nicht nur im
// HTTP-Server: Auch ein direkter Aufruf aus der VBB muss die Freigabeliste
// durchlaufen und darf die HTTP-Berechtigungen nicht umgehen.
func checkServicePermission(action, name string) (valpkg.Value, bool) {
	h := host.Get()
	if h == nil {
		return valpkg.Value{}, true
	}
	if err := h.ServiceControlAllowed(action, name); err != nil {
		return valpkg.Value{Kind: valpkg.KindStr, Str: "error: " + err.Error()}, false
	}
	return valpkg.Value{}, true
}

// reportServiceError protokolliert einen Fehler bei der Ausführung einer
// freigegebenen Dienstaktion im VBXD-Protokoll. Ohne Host (etwa unter VBXR)
// hat der Aufruf keine Wirkung; der Builtin liefert den Fehler weiterhin an
// das Programm zurück.
func reportServiceError(action, name string, err error) {
	if err == nil {
		return
	}
	if h := host.Get(); h != nil {
		h.LogServiceControlError(action, name, err)
	}
}
