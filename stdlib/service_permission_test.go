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
// Dienstmanager nicht erreichen. Das gilt für alle drei Steuerungsaktionen.
func TestServiceStartUsesPermission(t *testing.T) {
	host.Set(permissionTestHost{err: errors.New("Dienststeuerung gesperrt")})
	t.Cleanup(func() { host.Set(nil) })

	for _, name := range []string{"service.Start", "service.Stop", "service.Restart"} {
		info, ok := Lookup(name)
		if !ok {
			t.Fatalf("%s ist nicht registriert", name)
		}
		res := info.Fn([]valpkg.Value{valpkg.StrVal("Spooler")})
		if res.Kind != valpkg.KindStr || !strings.Contains(res.Str, "gesperrt") {
			t.Fatalf("gesperrter Aufruf von %s wurde nicht abgefangen: %+v", name, res)
		}
	}
}

// recordingHost merkt sich protokollierte Ausführungsfehler.
type recordingHost struct {
	host.Host
	action, name string
	err          error
}

func (h *recordingHost) LogServiceControlError(action, name string, err error) {
	h.action, h.name, h.err = action, name, err
}

// TestReportServiceError prüft, dass Ausführungsfehler freigegebener
// Dienstaktionen an den VBXD-Host gemeldet werden.
func TestReportServiceError(t *testing.T) {
	host.Set(nil)
	t.Cleanup(func() { host.Set(nil) })

	// Ohne Host bleibt der Aufruf wirkungslos.
	reportServiceError("start", "Spooler", errors.New("x"))

	rec := &recordingHost{}
	host.Set(rec)
	reportServiceError("stop", "Spooler", errors.New("Zugriff verweigert"))
	if rec.action != "stop" || rec.name != "Spooler" || rec.err == nil {
		t.Fatalf("Fehler wurde nicht gemeldet: %+v", rec)
	}

	rec.action = ""
	reportServiceError("start", "Spooler", nil)
	if rec.action != "" {
		t.Fatal("nil-Fehler wurde gemeldet")
	}
}
