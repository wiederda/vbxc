// vbxd-api: Laufzeit für VBX-Programme als reiner Vordergrundprozess mit
// HTTP-API.
//
// Diese Variante enthält den Kern und die HTTP-Serverimplementierung, aber
// keine Betriebssystem-Dienstverwaltung. Sie ist für Container und manuelle
// Vordergrundprozesse gedacht. Das Programm wird beim Beenden über SIGINT
// beziehungsweise SIGTERM geordnet heruntergefahren.
//
//	vbxd-api run <konfiguration.json>
//	vbxd-api run            (Konfiguration aus VBXD_CONFIG)
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"vbxc/vbxd"
	"vbxc/vbxd/apibridge"
	"vbxc/vbxd/cli"
	"vbxc/vbxd/logging"
)

// Version wird beim Build per -ldflags "-X main.Version=..." gesetzt.
var Version = "dev"

func help() string {
	return fmt.Sprintf(`vbxd-api %s — VBX-Dienstruntime (nur HTTP-API, Vordergrund)

Aufruf:
  vbxd-api run <konfiguration.json>
                          Dienstprogramm im Vordergrund ausführen
  vbxd-api run            Konfiguration aus VBXD_CONFIG

  vbxd-api -h | --help | help   diese Hilfe
  vbxd-api -v | --version       Version

Diese Variante enthält keine Dienstinstallation und keine Dienststeuerung.
Sie verwendet die vorhandene Konfiguration; api.enabled muss true sein.
Authentifizierung ist verpflichtend. api.authentication.sec=true setzt die
Windows-Dienstintegration voraus und wird hier bewusst abgelehnt; für den
API-Betrieb wird sec=false mit einer geschützten Schlüsseldatei verwendet.

Umgebungsvariablen:
  VBXD_CONFIG  Pfad zur Konfiguration
  VBXD_HOME    Datenverzeichnis

Datenverzeichnis: %s (Umgebungsvariable VBXD_HOME hat Vorrang)`,
		Version, vbxd.Home())
}

func usage() {
	fmt.Fprintln(os.Stderr, help())
	os.Exit(2)
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "vbxd-api: "+err.Error())
	os.Exit(1)
}

func main() {
	logging.SetVersion(Version)
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
	}
	switch args[0] {
	case "-h", "--help", "help", "/?":
		fmt.Println(help())
		return
	case "-v", "--version", "version":
		fmt.Println("vbxd-api " + Version)
		return
	}

	var err error
	switch args[0] {
	case "run":
		err = runCommand(args[1:])
	case "service":
		err = fmt.Errorf("'vbxd-api service ...' ist nicht verfügbar; diese Variante enthält keine Dienstverwaltung. Dienstbefehle stellt vbxd-service bereit")
	default:
		fmt.Fprintf(os.Stderr, "unbekannter Befehl: %s\n\n%s\n", args[0], help())
		os.Exit(2)
	}
	if err != nil {
		die(err)
	}
}

func runCommand(args []string) error {
	pos, _, err := cli.ParseFlags(args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		usage()
	}
	configArg := ""
	if len(pos) == 1 {
		configArg = pos[0]
	}
	cfg, _, err := cli.LoadConfigFile(configArg)
	if err != nil {
		return err
	}
	if err := ValidateAPIOnlyConfig(cfg); err != nil {
		return err
	}

	apibridge.Install()
	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals()...)
	defer stop()
	return vbxd.RunConfig(ctx, cfg)
}

// ValidateAPIOnlyConfig prüft die Sicherheitsvoraussetzungen der
// API-Vordergrundvariante. Fehlkonfigurationen werden abgelehnt, statt einen
// ungeschützten oder nicht funktionsfähigen Server zu starten.
func ValidateAPIOnlyConfig(cfg *vbxd.Config) error {
	if cfg == nil {
		return errors.New("keine Konfiguration")
	}
	if !cfg.API.Enabled {
		return errors.New("vbxd-api verlangt api.enabled=true in der Konfiguration")
	}
	auth := cfg.API.Authentication
	if auth.Sec {
		return errors.New("api.authentication.sec=true erfordert die Windows-Dienstintegration (Dienstkonto und SCM-Identitätsprüfung); vbxd-api unterstützt dies nicht. Für den API-Betrieb sec=false mit einer geschützten Schlüsseldatei verwenden")
	}
	if !auth.Enabled && strings.TrimSpace(cfg.API.APIKey) == "" {
		return errors.New("vbxd-api verlangt Authentifizierung: api.authentication.enabled=true mit Schlüsseldatei (sec=false) oder einen Legacy-Schlüssel api.api_key setzen")
	}
	if auth.Enabled && strings.TrimSpace(auth.Key) == "" {
		return errors.New("api.authentication.api_key fehlt (Pfad zur Schlüsseldatei)")
	}
	return nil
}
