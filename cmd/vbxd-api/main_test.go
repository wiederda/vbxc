package main

import (
	"strings"
	"testing"

	"vbxc/vbxd"
)

func baseConfig() *vbxd.Config {
	cfg := vbxd.DefaultConfig()
	cfg.API.Enabled = true
	cfg.API.Authentication.Enabled = true
	cfg.API.Authentication.Sec = false
	cfg.API.Authentication.Key = "api-key.txt"
	return &cfg
}

func TestValidateAPIOnlyConfigAcceptsSecureKeyFile(t *testing.T) {
	if err := ValidateAPIOnlyConfig(baseConfig()); err != nil {
		t.Fatalf("gültige Konfiguration abgelehnt: %v", err)
	}
}

func TestValidateAPIOnlyConfigRejectsDisabledAPI(t *testing.T) {
	cfg := baseConfig()
	cfg.API.Enabled = false
	if err := ValidateAPIOnlyConfig(cfg); err == nil {
		t.Fatal("api.enabled=false wurde akzeptiert")
	}
}

// sec=true hängt an der Windows-Dienstidentität (DPAPI CurrentUser + SCM).
// Die Vordergrundvariante darf keinen unsicheren Ersatzweg anbieten.
func TestValidateAPIOnlyConfigRejectsSecTrue(t *testing.T) {
	cfg := baseConfig()
	cfg.API.Authentication.Sec = true
	err := ValidateAPIOnlyConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "sec=true") {
		t.Fatalf("sec=true wurde nicht klar abgelehnt: %v", err)
	}
}

func TestValidateAPIOnlyConfigRequiresAuthentication(t *testing.T) {
	cfg := baseConfig()
	cfg.API.Authentication.Enabled = false
	cfg.API.APIKey = ""
	if err := ValidateAPIOnlyConfig(cfg); err == nil {
		t.Fatal("API ohne Authentifizierung wurde akzeptiert")
	}
	cfg.API.APIKey = "legacy-key"
	if err := ValidateAPIOnlyConfig(cfg); err != nil {
		t.Fatalf("Legacy-Schlüssel abgelehnt: %v", err)
	}
}

func TestValidateAPIOnlyConfigRequiresKeyPath(t *testing.T) {
	cfg := baseConfig()
	cfg.API.Authentication.Key = ""
	if err := ValidateAPIOnlyConfig(cfg); err == nil {
		t.Fatal("fehlender Schlüsselpfad wurde akzeptiert")
	}
}
