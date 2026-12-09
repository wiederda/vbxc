package vbxd

import "testing"

func runtimeWithServicePermissions(perms ServiceControlPermissions) *Runtime {
	cfg := DefaultConfig()
	cfg.API.Permissions.Services = perms
	return &Runtime{cfg: &cfg}
}

func TestServiceControlAllowed(t *testing.T) {
	rt := runtimeWithServicePermissions(ServiceControlPermissions{
		Enabled: true,
		Start:   []string{"Spooler"},
		Stop:    []string{"Spooler", "W32Time"},
		Restart: []string{"W32Time"},
	})

	// Dienstnamen werden ohne Beachtung der Groß-/Kleinschreibung und ohne
	// umgebende Leerzeichen verglichen.
	if err := rt.ServiceControlAllowed("start", "spooler"); err != nil {
		t.Fatalf("start Spooler: %v", err)
	}
	if err := rt.ServiceControlAllowed("stop", " W32TIME "); err != nil {
		t.Fatalf("stop W32Time: %v", err)
	}

	// Nicht aufgeführte Aktionen und Dienste sind verboten.
	if err := rt.ServiceControlAllowed("restart", "Spooler"); err == nil {
		t.Fatal("nicht freigegebener Neustart wurde erlaubt")
	}
	if err := rt.ServiceControlAllowed("start", "AndererDienst"); err == nil {
		t.Fatal("nicht freigegebener Dienst wurde gestartet")
	}
	if err := rt.ServiceControlAllowed("delete", "Spooler"); err == nil {
		t.Fatal("unbekannte Aktion wurde erlaubt")
	}
}

func TestServiceControlDisabled(t *testing.T) {
	rt := runtimeWithServicePermissions(ServiceControlPermissions{
		Enabled: false,
		Start:   []string{"Spooler"},
	})
	if err := rt.ServiceControlAllowed("start", "Spooler"); err == nil {
		t.Fatal("Dienststeuerung trotz enabled=false erlaubt")
	}
}
