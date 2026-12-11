// vbxd: Laufzeit für VBX-Programme im Dienstbetrieb (Vollvariante).
//
// Die Vollvariante enthält Dienstintegration und HTTP-API. Die schlanken
// Varianten sind vbxd-service (nur Dienstintegration) und vbxd-api (nur
// HTTP-API im Vordergrund).
//
//	vbxd service install <konfiguration.json> [--exe <pfad>]
//	vbxd service uninstall <name> [--purge]
//	vbxd service run <name> [<konfiguration.json>] (wird vom Betriebssystem aufgerufen)
//	vbxd service eventlog (Administrator; unter Windows)
//	vbxd apikey approve|status <konfiguration.json>
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"vbxc/vbxd"
	"vbxc/vbxd/apibridge"
	"vbxc/vbxd/cli"
	"vbxc/vbxd/logging"
	"vbxc/vbxd/servicecmd"
)

// Version wird beim Build per -ldflags "-X main.Version=..." gesetzt.
var Version = "dev"

func help() string {
	return fmt.Sprintf(`vbxd %s — VBX-Dienstruntime (Vollvariante)

Aufruf:
%s

  apikey approve <konfiguration.json>
                          einmalige API-Schlüsselinitialisierung freigeben (Administrator)
  apikey status <konfiguration.json>
                          Initialisierungsstatus der API-Schlüsselablage anzeigen

Die laufende Dienststeuerung erfolgt über das Betriebssystem:
  Windows:  sc.exe start|stop|pause|continue|query <name>
  Linux:    systemctl start|stop|status vbxd-<name>.service
            (Pause/Continue werden von systemd nicht unterstützt)

  vbxd -h | --help | help   diese Hilfe
  vbxd -v | --version       Version

Schlanke Varianten:
  vbxd-service  nur Dienstintegration, ohne HTTP-API
  vbxd-api      nur HTTP-API als Vordergrundprozess (z. B. Container)

Containerbetrieb (Linux):
  VBXD_CONFIG  Pfad zur Konfiguration, wenn 'service run' ohne Pfad
               aufgerufen wird (z. B. /etc/vbxd/config.json)
  VBXD_HOME    Datenverzeichnis (z. B. /var/lib/vbxd)

Umgebungsvariablen: VBX_FFMPEG, VBX_PLUGIN_PATH und VBX_PLUGIN_CACHE
werden bei 'service install' aus der aktuellen Umgebung in den Dienst
übernommen (wie bei VBXR).

Datenverzeichnis: %s (Umgebungsvariable VBXD_HOME hat Vorrang)`,
		Version, servicecmd.HelpText, vbxd.Home())
}

func usage() {
	fmt.Fprintln(os.Stderr, help())
	os.Exit(2)
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "vbxd: "+err.Error())
	os.Exit(1)
}

func main() {
	logging.SetVersion(Version)
	// Die Vollvariante stellt sowohl Dienstintegration als auch HTTP-API
	// bereit. Die Installation der API-Brücke ist ein reiner
	// Kompositionsschritt; der Kern bleibt unverändert.
	apibridge.Install()

	args := os.Args[1:]
	if len(args) == 0 {
		usage()
	}
	switch args[0] {
	case "-h", "--help", "help", "/?":
		fmt.Println(help())
		return
	case "-v", "--version", "version":
		fmt.Println("vbxd " + Version)
		return
	}

	var err error
	switch args[0] {
	case "run":
		err = fmt.Errorf("'vbxd run' ist entfallen; Dienstprogramme werden mit 'vbxd service install' installiert und über den Betriebssystem-Dienstmanager gestartet")
	case "service":
		err = servicecmd.Run(args[1:], usage)
	case "apikey":
		err = cli.APIKeyDispatch(args[1:], usage)
	default:
		if strings.EqualFold(filepath.Ext(args[0]), ".vbb") {
			err = fmt.Errorf("der direkte Programmstart ist entfallen; ein Dienstprogramm wird mit 'vbxd service install' installiert und über den Betriebssystem-Dienstmanager gestartet")
		} else {
			fmt.Fprintf(os.Stderr, "unbekannter Befehl: %s\n\n%s\n", args[0], help())
			os.Exit(2)
		}
	}
	if err != nil {
		die(err)
	}
}
