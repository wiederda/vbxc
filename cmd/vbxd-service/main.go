// vbxd-service: Laufzeit für VBX-Programme im Dienstbetrieb, ohne HTTP-API.
//
// Diese Variante enthält ausschließlich den Kern und die
// Betriebssystemintegration. Sie importiert weder vbxc/vbxd/api noch
// vbxc/vbxd/apibridge.
//
//	vbxd-service service install <konfiguration.json> [--exe <pfad>]
//	vbxd-service service uninstall <name> [--purge]
//	vbxd-service service run <name> [<konfiguration.json>]
//	vbxd-service service eventlog
//	vbxd-service apikey approve|status <konfiguration.json>
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"vbxc/vbxd"
	"vbxc/vbxd/cli"
	"vbxc/vbxd/logging"
	"vbxc/vbxd/servicecmd"
)

// Version wird beim Build per -ldflags "-X main.Version=..." gesetzt.
var Version = "dev"

func help() string {
	return fmt.Sprintf(`vbxd-service %s — VBX-Dienstruntime (nur Dienstintegration)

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

  vbxd-service -h | --help | help   diese Hilfe
  vbxd-service -v | --version       Version

Diese Variante enthält keine HTTP-API. Für API-Betrieb stehen vbxd (Voll) und
vbxd-api (Vordergrundprozess) zur Verfügung.

Datenverzeichnis: %s (Umgebungsvariable VBXD_HOME hat Vorrang)`,
		Version, servicecmd.HelpText, vbxd.Home())
}

func usage() {
	fmt.Fprintln(os.Stderr, help())
	os.Exit(2)
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "vbxd-service: "+err.Error())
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
		fmt.Println("vbxd-service " + Version)
		return
	}

	var err error
	switch args[0] {
	case "run":
		err = fmt.Errorf("'vbxd-service run' ist entfallen; Dienstprogramme werden mit 'vbxd-service service install' installiert und über den Betriebssystem-Dienstmanager gestartet")
	case "service":
		err = servicecmd.Run(args[1:], usage)
	case "apikey":
		err = cli.APIKeyDispatch(args[1:], usage)
	default:
		if strings.EqualFold(filepath.Ext(args[0]), ".vbb") {
			err = fmt.Errorf("der direkte Programmstart ist entfallen; ein Dienstprogramm wird mit 'vbxd-service service install' installiert und über den Betriebssystem-Dienstmanager gestartet")
		} else {
			fmt.Fprintf(os.Stderr, "unbekannter Befehl: %s\n\n%s\n", args[0], help())
			os.Exit(2)
		}
	}
	if err != nil {
		die(err)
	}
}
