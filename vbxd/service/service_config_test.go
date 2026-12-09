package service

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestConfig(t *testing.T, dir, name string) string {
	t.Helper()
	program := filepath.Join(dir, "program.vbb")
	if err := os.WriteFile(program, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".json")
	content := `{"name":"` + name + `","program":"program.vbb"}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadServiceConfigUsesVBXDConfig(t *testing.T) {
	dir := t.TempDir()
	path := writeTestConfig(t, dir, "Umgebung")
	t.Setenv("VBXD_CONFIG", path)

	cfg, used, err := loadServiceConfig("", "")
	if err != nil {
		t.Fatal(err)
	}
	if used != path {
		t.Fatalf("verwendeter Pfad = %q, erwartet %q", used, path)
	}
	if cfg.Name != "Umgebung" {
		t.Fatalf("Name = %q", cfg.Name)
	}
}

func TestLoadServiceConfigExplicitPathWins(t *testing.T) {
	dir := t.TempDir()
	envPath := writeTestConfig(t, dir, "Umgebung")
	explicitDir := t.TempDir()
	explicitPath := writeTestConfig(t, explicitDir, "Argument")
	t.Setenv("VBXD_CONFIG", envPath)

	cfg, used, err := loadServiceConfig("", explicitPath)
	if err != nil {
		t.Fatal(err)
	}
	if used != explicitPath {
		t.Fatalf("verwendeter Pfad = %q, erwartet %q", used, explicitPath)
	}
	if cfg.Name != "Argument" {
		t.Fatalf("Name = %q", cfg.Name)
	}
}

func TestLoadServiceConfigRequiresNameOrPath(t *testing.T) {
	t.Setenv("VBXD_CONFIG", "")
	if _, _, err := loadServiceConfig("", ""); err == nil {
		t.Fatal("ohne Name, Pfad und VBXD_CONFIG wurde ein Fehler erwartet")
	}
}
