// vbxd: Laufzeit für VBX-Programme im Dienstbetrieb.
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
	"runtime"
	"strings"

	"vbxc/vbxd"
	"vbxc/vbxd/logging"
	"vbxc/vbxd/service"
)

// Version wird beim Build per -ldflags "-X main.Version=..." gesetzt.
var Version = "dev"

func help() string {
	return fmt.Sprintf(`vbxd %s — VBX-Dienstruntime

Aufruf:
  vbxd service install <konfiguration.json> [--exe <pfad>]
                          Dienst installieren (Windows: Dienst, Linux: systemd)
  vbxd service uninstall <name> [--purge]
                          Dienst deinstallieren
  vbxd service eventlog
                          Ereignisquelle VBX registrieren oder reparieren
                          (Administrator; unter Windows)

  vbxd apikey approve <konfiguration.json>
                          einmalige API-Schlüsselinitialisierung freigeben (Administrator)
  vbxd apikey status <konfiguration.json>
                          Initialisierungsstatus der API-Schlüsselablage anzeigen

  vbxd service run <name> [<konfiguration.json>]
                          Dienst im Vordergrund starten (intern: Dienstmanager
                          oder Container)
  vbxd service run         wie oben, Konfiguration aus VBXD_CONFIG

Die laufende Dienststeuerung erfolgt über das Betriebssystem:
  Windows:  sc.exe start|stop|pause|continue|query <name>
  Linux:    systemctl start|stop|status vbxd-<name>.service
            (Pause/Continue werden von systemd nicht unterstützt)

  vbxd -h | --help | help   diese Hilfe
  vbxd -v | --version       Version

Containerbetrieb (Linux):
  VBXD_CONFIG  Pfad zur Konfiguration, wenn 'service run' ohne Pfad
               aufgerufen wird (z. B. /etc/vbxd/config.json)
  VBXD_HOME    Datenverzeichnis (z. B. /var/lib/vbxd)

Umgebungsvariablen: VBX_FFMPEG, VBX_PLUGIN_PATH und VBX_PLUGIN_CACHE
werden bei 'service install' aus der aktuellen Umgebung in den Dienst
übernommen (wie bei VBXR).

Datenverzeichnis: %s (Umgebungsvariable VBXD_HOME hat Vorrang)`,
		Version, vbxd.Home())
}

func usage() {
	fmt.Fprintln(os.Stderr, help())
	os.Exit(2)
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "vbxd: "+err.Error())
	os.Exit(1)
}

type flags struct {
	exe      string
	logLevel string
	logFile  string
	purge    bool
}

func parseFlags(args []string) ([]string, flags, error) {
	var f flags
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		key := strings.TrimLeft(a, "-")
		value := ""
		if idx := strings.IndexByte(key, '='); idx >= 0 {
			key, value = key[:idx], key[idx+1:]
		}
		needValue := func() (string, error) {
			if value != "" {
				return value, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("Option --%s benötigt einen Wert", key)
			}
			i++
			return args[i], nil
		}
		var err error
		switch key {
		case "exe":
			f.exe, err = needValue()
		case "log-level":
			f.logLevel, err = needValue()
		case "log-file":
			f.logFile, err = needValue()
		case "purge":
			f.purge = true
		default:
			err = fmt.Errorf("unbekannte Option --%s", key)
		}
		if err != nil {
			return nil, f, err
		}
	}
	return pos, f, nil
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
		fmt.Println("vbxd " + Version)
		return
	}

	var err error
	switch args[0] {
	case "run":
		err = fmt.Errorf("'vbxd run' ist entfallen; Dienstprogramme werden mit 'vbxd service install' installiert und über den Betriebssystem-Dienstmanager gestartet")
	case "service":
		err = cmdService(args[1:])
	case "apikey":
		err = cmdAPIKey(args[1:])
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

func cmdService(args []string) error {
	if len(args) == 0 {
		usage()
	}
	action := args[0]
	pos, f, err := parseFlags(args[1:])
	if err != nil {
		return err
	}

	switch action {
	case "install":
		if len(pos) != 1 {
			usage()
		}
		return install(pos[0], f)
	case "uninstall":
		if len(pos) != 1 {
			usage()
		}
		if err := service.Uninstall(pos[0]); err != nil {
			return err
		}
		fmt.Printf("Dienst '%s' entfernt.\n", pos[0])
		if f.purge {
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
		return fmt.Errorf("'vbxd service %s' ist entfallen; die laufende Dienststeuerung erfolgt über das Betriebssystem (Windows: sc.exe, Linux: systemctl)", action)
	case "run":
		// Im Containerbetrieb wird der Pfad über VBXD_CONFIG übergeben;
		// dann genügt 'vbxd service run' ohne weitere Argumente.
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

func cmdAPIKey(args []string) error {
	if len(args) == 0 {
		usage()
	}
	action := args[0]
	pos, _, err := parseFlags(args[1:])
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		usage()
	}
	configPath, err := filepath.Abs(pos[0])
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(configPath), ".json") {
		return fmt.Errorf("erwartet eine JSON-Konfigurationsdatei: %s", pos[0])
	}
	cfg, err := vbxd.LoadConfig(configPath)
	if err != nil {
		return err
	}
	switch action {
	case "approve":
		message, err := vbxd.ApproveAPIKey(cfg)
		if err != nil {
			return err
		}
		fmt.Println(message)
		fmt.Println("Anschließend den Klartext-Schlüssel in die Übergabedatei legen und den Dienst starten.")
		return nil
	case "status":
		status, err := vbxd.APIKeyInitializationStatus(cfg)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %s\n", cfg.Name, status)
		return nil
	default:
		return fmt.Errorf("unbekannte apikey-Aktion %q", action)
	}
}

func install(configArg string, f flags) error {
	configPath, err := filepath.Abs(configArg)
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(configPath), ".json") {
		return fmt.Errorf("erwartet eine JSON-Konfigurationsdatei: %s", configArg)
	}
	cfg, err := vbxd.LoadConfig(configPath)
	if err != nil {
		return err
	}
	if cfg.Name == "" {
		return fmt.Errorf("name fehlt in der Dienstkonfiguration")
	}
	if cfg.DisplayName == "" {
		cfg.DisplayName = cfg.Name
	}
	if f.logLevel != "" {
		cfg.Log.Level = f.logLevel
	}
	if f.logFile != "" {
		cfg.Log.File = f.logFile
	}
	if cfg.Log.File == "" {
		cfg.Log.File = filepath.Join(vbxd.Home(), "logs", cfg.Name+".log")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	opts := service.InstallOptions{ExePath: f.exe, StartType: cfg.Service.StartType, User: cfg.Service.Account}
	if err := service.Install(cfg, configPath, opts); err != nil {
		return err
	}
	fmt.Printf("Dienst '%s' installiert.\n  Programm:      %s\n  Konfiguration: %s\n  Starttyp:      %s\n",
		cfg.Name, cfg.Program, configPath, cfg.Service.StartType)
	if env, err := service.ServiceEnvironment(); err == nil && len(env) > 0 {
		fmt.Printf("  Umgebung:      %s\n", strings.Join(env, "; "))
	}
	fmt.Printf("Starten mit: %s\n", startHint(cfg.Name))
	return nil
}

// startHint nennt den betriebssystemüblichen Befehl zum Starten des Dienstes.
// Die laufende Steuerung erfolgt bewusst nicht über vbxd.
func startHint(name string) string {
	if runtime.GOOS == "windows" {
		return "sc.exe start " + name
	}
	return "systemctl start vbxd-" + name + ".service"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
