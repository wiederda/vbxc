package stdlib

import (
	"errors"
	"strings"
	"testing"

	"vbxc/host"
	valpkg "vbxc/value"
)

// permissionTestHost nutzt die eingebettete Host-Schnittstelle nur, um
// ServiceControlAllowed zu überschreiben.
type permissionTestHost struct {
	host.Host
	err error
}

func (h permissionTestHost) ServiceControlAllowed(string, string) error { return h.err }

func TestCheckServicePermission(t *testing.T) {
	host.Set(nil)
	t.Cleanup(func() { host.Set(nil) })

	// Ohne VBXD-Host (etwa unter VBXR) bleibt das Verhalten unverändert.
	if _, ok := checkServicePermission("start", "Spooler"); !ok {
		t.Fatal("ohne Host muss die Prüfung erlauben")
	}

	// Eine Sperre aus der Konfiguration wird als Fehlerwert zurückgegeben.
	host.Set(permissionTestHost{err: errors.New("Dienststeuerung ist deaktiviert")})
	val, ok := checkServicePermission("start", "Spooler")
	if ok {
		t.Fatal("Sperre wurde ignoriert")
	}
	if val.Kind != valpkg.KindStr || val.Str == "" {
		t.Fatalf("unerwarteter Fehlerwert: %+v", val)
	}

	// Eine Freigabe lässt den Aufruf durch.
	host.Set(permissionTestHost{})
	if _, ok := checkServicePermission("start", "Spooler"); !ok {
		t.Fatal("Freigabe wurde nicht beachtet")
	}
}

// TestServiceStartUsesPermission stellt sicher, dass das echte Builtin die
// Prüfung vor dem Dienstmanager aufruft. Der gesperrte Aufruf darf den
// Dienstmanager nicht erreichen.
func TestServiceStartUsesPermission(t *testing.T) {
	host.Set(permissionTestHost{err: errors.New("Dienststeuerung gesperrt")})
	t.Cleanup(func() { host.Set(nil) })

	info, ok := Lookup("service.Start")
	if !ok {
		t.Fatal("service.Start ist nicht registriert")
	}
	res := info.Fn([]valpkg.Value{valpkg.StrVal("Spooler")})
	if res.Kind != valpkg.KindStr || !strings.Contains(res.Str, "gesperrt") {
		t.Fatalf("gesperrter Aufruf wurde nicht abgefangen: %+v", res)
	}
}
