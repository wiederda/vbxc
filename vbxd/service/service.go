// Package service kapselt die Betriebssystemintegration von VBXD.
//
// Die eigentliche Programmausführung liegt in vbxc/vbxd; dieses Paket
// registriert, startet und stoppt nur den Dienst und reicht den
// Lebenszyklus an die Runtime weiter.
package service

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"vbxc/vbxd"
)

// InstallOptions steuert die Dienstinstallation.
type InstallOptions struct {
	ExePath   string // Pfad der vbxd-Binary (leer = laufende Binary)
	StartType string // auto, manual, disabled, delayed
	User      string // Linux: Benutzer für den Dienst
}

// NormalizeStartType prüft und vereinheitlicht den Starttyp.
func NormalizeStartType(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto", "automatic":
		return "auto", nil
	case "manual", "demand":
		return "manual", nil
	case "disabled":
		return "disabled", nil
	case "delayed", "delayed-auto":
		return "delayed", nil
	default:
		return "", fmt.Errorf("unbekannter Starttyp %q (erwartet: auto, manual, disabled, delayed)", s)
	}
}

// loadServiceConfig lädt die Konfiguration eines Dienstes. Der bei der
// Installation hinterlegte vollständige Pfad hat Vorrang vor der Suche im
// VBXD-Datenverzeichnis. Im Containerbetrieb wird der Pfad über VBXD_CONFIG
// übergeben, wenn kein Argument angegeben ist.
func loadServiceConfig(name, configPath string) (*vbxd.Config, string, error) {
	if strings.TrimSpace(configPath) == "" {
		configPath = strings.TrimSpace(os.Getenv("VBXD_CONFIG"))
	}
	if configPath != "" {
		cfg, err := vbxd.LoadConfig(configPath)
		return cfg, configPath, err
	}
	if strings.TrimSpace(name) == "" {
		return nil, "", errors.New("kein Dienstname und kein Konfigurationspfad angegeben (VBXD_CONFIG)")
	}
	return vbxd.LoadConfigByName(name)
}

// executable liefert den Pfad der laufenden Binary.
func executable(opts InstallOptions) (string, error) {
	if strings.TrimSpace(opts.ExePath) != "" {
		return opts.ExePath, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return exe, nil
}
