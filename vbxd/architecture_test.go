package vbxd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestArchitectureBoundaries prüft die im Arbeitsauftrag festgelegten
// Abhängigkeitsgrenzen anhand der tatsächlich aufgelösten Importe. Der Test
// baut die Pakete nicht, sondern fragt go list; dadurch bleibt er schnell und
// erkennt auch indirekte Abhängigkeiten.
func TestArchitectureBoundaries(t *testing.T) {
	if testing.Short() {
		t.Skip("Architekturprüfung benötigt go list")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go nicht gefunden")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	deps := func(pkg string) map[string]bool {
		t.Helper()
		cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", pkg)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				t.Fatalf("go list %s: %v\n%s", pkg, err, ee.Stderr)
			}
			t.Fatalf("go list %s: %v", pkg, err)
		}
		set := make(map[string]bool)
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			set[strings.TrimSpace(line)] = true
		}
		return set
	}

	core := deps("vbxc/vbxd")
	if core["vbxc/vbxd/api"] {
		t.Error("Kern vbxc/vbxd importiert vbxc/vbxd/api")
	}
	if core["vbxc/vbxd/service"] {
		t.Error("Kern vbxc/vbxd importiert vbxc/vbxd/service")
	}
	if core["vbxc/vbxd/apibridge"] {
		t.Error("Kern vbxc/vbxd importiert vbxc/vbxd/apibridge")
	}

	full := deps("./cmd/vbxd")
	if !full["vbxc/vbxd/api"] || !full["vbxc/vbxd/service"] {
		t.Error("Vollvariante muss API und Dienstintegration enthalten")
	}

	svc := deps("./cmd/vbxd-service")
	if svc["vbxc/vbxd/api"] {
		t.Error("vbxd-service importiert vbxc/vbxd/api")
	}
	if svc["vbxc/vbxd/apibridge"] {
		t.Error("vbxd-service importiert vbxc/vbxd/apibridge")
	}
	if !svc["vbxc/vbxd/service"] {
		t.Error("vbxd-service muss die Dienstintegration enthalten")
	}

	api := deps("./cmd/vbxd-api")
	if api["vbxc/vbxd/service"] {
		t.Error("vbxd-api importiert vbxc/vbxd/service")
	}
	if !api["vbxc/vbxd/apibridge"] || !api["vbxc/vbxd/api"] {
		t.Error("vbxd-api muss die HTTP-API enthalten")
	}
}

// TestNoForbiddenDependencyFiles stellt zusätzlich sicher, dass die
// Einstiegspunkte ihre Grenzen nicht über direkte Importe umgehen, die von
// Build-Tags verdeckt wären.
func TestNoForbiddenDependencyFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("Quelltextprüfung")
	}
	checks := []struct {
		file      string
		forbidden string
	}{
		{"../cmd/vbxd-service/main.go", `"vbxc/vbxd/api"`},
		{"../cmd/vbxd-api/main.go", `"vbxc/vbxd/service"`},
	}
	for _, check := range checks {
		data, err := os.ReadFile(check.file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), check.forbidden) {
			t.Errorf("%s enthält den verbotenen Import %s", check.file, check.forbidden)
		}
	}
}
