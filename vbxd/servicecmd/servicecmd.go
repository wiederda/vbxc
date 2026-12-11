// Package servicecmd setzt die 'service'-Unterbefehle der VBXD-Varianten um.
//
// Das Paket wird von vbxd (Full) und vbxd-service verwendet. vbxd-api
// importiert es bewusst nicht, damit die API-Variante keine
// Betriebssystem-Dienstverwaltung enthält.
package servicecmd

import (
	"fmt"
	"os"
	"strings"

	"vbxc/vbxd"
	"vbxc/vbxd/cli"
	"vbxc/vbxd/logging"
	"vbxc/vbxd/service"
)

// HelpText beschreibt die service-Unterbefehle für die Hilfeausgabe.
const HelpText = `  service install <konfiguration.json> [--exe <pfad>]
                          Dienst installieren (Windows: Dienst, Linux: systemd)
  service uninstall <name> [--purge]
                          Dienst deinstallieren
  service eventlog
                          Ereignisquelle VBX registrieren oder reparieren
                          (Administrator; unter Windows)
  service run <name> [<konfiguration.json>]
                          Dienst im Vordergrund starten (intern: Dienstmanager
                          oder Container)
  service run             wie oben, Konfiguration aus VBXD_CONFIG`

// Run führt eine service-Aktion aus. args beginnt mit der Aktion.
func Run(args []string, usage func()) error {
	if len(args) == 0 {
		usage()
	}
	action := args[0]
	pos, f, err := cli.ParseFlags(args[1:])
	if err != nil {
		return err
	}

	switch action {
	case "install":
		if len(pos) != 1 {
			usage()
		}
		return Install(pos[0], f)
	case "uninstall":
		if len(pos) != 1 {
			usage()
		}
		if err := service.Uninstall(pos[0]); err != nil {
			return err
		}
		fmt.Printf("Dienst '%s' entfernt.\n", pos[0])
		if f.Purge {
			if err := os.Remove(vbxd.ConfigPath(pos[0])); err != nil && !os.IsNotExist(err) {
				return err
			}
			fmt.Printf("Konfiguration '%s' gelöscht.\n", vbxd.ConfigPath(pos[0]))
		}
		return nil
	case "eventlog":
		if len(pos) != 0 {
			usage()
		}
		if err := logging.EnsureEventSource(); err != nil {
			return err
		}
		fmt.Printf("Ereignisquelle '%s' registriert.\n", logging.EventSource)
		return nil
	case "start", "stop", "status", "pause", "continue", "failguard":
		return fmt.Errorf("'service %s' ist entfallen; die laufende Dienststeuerung erfolgt über das Betriebssystem (Windows: sc.exe, Linux: systemctl)", action)
	case "run":
		// Im Containerbetrieb wird der Pfad über VBXD_CONFIG übergeben;
		// dann genügt 'service run' ohne weitere Argumente.
		if len(pos) > 2 {
			usage()
		}
		name := ""
		if len(pos) >= 1 {
			name = pos[0]
		}
		configPath := ""
		if len(pos) == 2 {
			configPath = pos[1]
		}
		if name == "" && configPath == "" && strings.TrimSpace(os.Getenv("VBXD_CONFIG")) == "" {
			return fmt.Errorf("service run benötigt einen Dienstnamen, einen Konfigurationspfad oder VBXD_CONFIG")
		}
		return service.Run(name, configPath)
	default:
		return fmt.Errorf("unbekannte service-Aktion %q", action)
	}
}

// Install bereitet die Konfiguration auf und installiert den Dienst.
func Install(configArg string, f cli.Flags) error {
	cfg, configPath, err := cli.PrepareInstall(configArg, f)
	if err != nil {
		return err
	}
	opts := service.InstallOptions{ExePath: f.Exe, StartType: cfg.Service.StartType, User: cfg.Service.Account}
	if err := service.Install(cfg, configPath, opts); err != nil {
		return err
	}
	fmt.Printf("Dienst '%s' installiert.\n  Programm:      %s\n  Konfiguration: %s\n  Starttyp:      %s\n",
		cfg.Name, cfg.Program, configPath, cfg.Service.StartType)
	if env, err := service.ServiceEnvironment(); err == nil && len(env) > 0 {
		fmt.Printf("  Umgebung:      %s\n", strings.Join(env, "; "))
	}
	fmt.Printf("Starten mit: %s\n", cli.StartHint(cfg.Name))
	return nil
}
