package vbxd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "dienst.vbb")
	if err := os.WriteFile(program, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Name = "MeinDienst"
	cfg.DisplayName = "Mein Dienst"
	cfg.Program = program
	cfg.ShutdownTimeout = 12345
	cfg.API.APIKey = "key"
	cfg.Log.Level = "debug"

	path := filepath.Join(dir, "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != cfg.Name || loaded.Program != cfg.Program {
		t.Fatalf("geladen: %+v", loaded)
	}
	if loaded.ShutdownTimeout != 12345 {
		t.Fatalf("shutdown_timeout = %d", loaded.ShutdownTimeout)
	}
	if loaded.API.APIKey != "key" {
		t.Fatalf("api_key fehlt")
	}
	if loaded.API.Bind != "127.0.0.1:8080" {
		t.Fatalf("Standard-Bind nicht gesetzt: %q", loaded.API.Bind)
	}
}

func TestConfigDefaultsAndValidation(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "p.vbb")
	if err := os.WriteFile(program, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "c.json")
	if err := os.WriteFile(path, []byte(`{"name":"x","program":"p.vbb"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Program != program {
		t.Fatalf("relativer Pfad nicht aufgelöst: %q", cfg.Program)
	}
	if cfg.ShutdownTimeout != 30000 {
		t.Fatalf("Standard-Timeout: %d", cfg.ShutdownTimeout)
	}
	if cfg.Log.Level != "info" || !cfg.Log.Console {
		t.Fatalf("Log-Standard: %+v", cfg.Log)
	}

	cfg.API.Bind = "kaputt"
	if err := cfg.Validate(); err == nil {
		t.Fatal("ungültige Bind-Adresse akzeptiert")
	}
	cfg.API.Bind = "127.0.0.1:0"
	cfg.API.TLSCert = "nur-cert"
	if err := cfg.Validate(); err == nil {
		t.Fatal("einseitige TLS-Konfiguration akzeptiert")
	}
}

func TestSpecConfigShape(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "DemoDienst.vbb"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "vbxd.json")
	content := `{
  "name": "DemoDienst",
  "display_name": "VBXD Demo-Dienst",
  "description": "Beispieldienst mit Timer und HTTP-API",
  "program": "DemoDienst.vbb",
  "shutdown_timeout": 10000,
  "service": {"start_type": "automatic", "account": "LocalSystem"},
  "log": {
    "level": "info",
    "file": "logs/DemoDienst.log",
    "console": false,
    "eventlog": true,
    "max_file_size": 10485760,
    "max_files": 10
  },
  "api": {
    "enabled": true,
    "bind": "127.0.0.1:8080",
    "authentication": {
      "enabled": true,
      "type": "bearer",
      "sec": true,
      "api_key": "HKCU\\Software\\VBX\\Services\\DemoDienst\\ApiKey"
    }
  }
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Service.StartType != "automatic" || cfg.Service.Account != "LocalSystem" {
		t.Fatalf("service: %+v", cfg.Service)
	}
	if cfg.Log.MaxFileSize != 10485760 || cfg.Log.MaxFiles != 10 {
		t.Fatalf("log: %+v", cfg.Log)
	}
	if !cfg.API.Authentication.Enabled || !cfg.API.Authentication.Sec || cfg.API.Authentication.Type != "bearer" {
		t.Fatalf("authentication: %+v", cfg.API.Authentication)
	}
	if cfg.API.Authentication.Key != `HKCU\Software\VBX\Services\DemoDienst\ApiKey` {
		t.Fatalf("api_key: %q", cfg.API.Authentication.Key)
	}
	if cfg.Program != filepath.Join(dir, "DemoDienst.vbb") {
		t.Fatalf("program: %q", cfg.Program)
	}
	if cfg.Log.File != filepath.Join(dir, "logs", "DemoDienst.log") {
		t.Fatalf("log.file: %q", cfg.Log.File)
	}
}

func TestAPIPermissionsConfig(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "p.vbb")
	if err := os.WriteFile(program, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Ohne permissions-Block bleibt Lesen erlaubt, Steuerung gesperrt.
	path := filepath.Join(dir, "default.json")
	if err := os.WriteFile(path, []byte(`{"name":"x","program":"p.vbb"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.API.Permissions.Read {
		t.Fatal("permissions.read muss standardmäßig true sein")
	}
	if cfg.API.Permissions.Services.Enabled {
		t.Fatal("Dienststeuerung muss standardmäßig gesperrt sein")
	}

	// Ausdrückliche Werte werden übernommen.
	path = filepath.Join(dir, "custom.json")
	content := `{
  "name": "x",
  "program": "p.vbb",
  "api": {
    "permissions": {
      "read": false,
      "services": {
        "enabled": true,
        "start": ["Spooler"],
        "stop": ["Spooler", "W32Time"],
        "restart": []
      }
    }
  }
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.API.Permissions.Read {
		t.Fatal("permissions.read wurde nicht übernommen")
	}
	svc := cfg.API.Permissions.Services
	if !svc.Enabled || len(svc.Start) != 1 || svc.Start[0] != "Spooler" || len(svc.Stop) != 2 {
		t.Fatalf("services: %+v", svc)
	}

	// Leere Dienstnamen werden abgelehnt.
	cfg.API.Permissions.Services.Start = []string{"  "}
	if err := cfg.Validate(); err == nil {
		t.Fatal("leerer Dienstname akzeptiert")
	}
	cfg.API.Permissions.Services.Start = []string{"Spooler\nW32Time"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Dienstname mit Zeilenumbruch akzeptiert")
	}
}

func TestServiceName(t *testing.T) {
	cases := map[string]string{
		"C:\\Pfad\\Mein Dienst.vbb": "Mein_Dienst",
		"mein-dienst.vbb":           "mein-dienst",
		"../x.vb":                   "x",
		"":                          "vbxd",
	}
	for in, want := range cases {
		if got := ServiceName(in); got != want {
			t.Errorf("ServiceName(%q) = %q, erwartet %q", in, got, want)
		}
	}
}
