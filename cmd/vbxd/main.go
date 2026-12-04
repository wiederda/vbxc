// vbxd: Laufzeit für VBX-Programme im Dienstbetrieb.
//
//	vbxd run <programm.vbb> [--config <datei>] [--name <name>]
//	vbxd service install <konfiguration.json> [--exe <pfad>]
//	vbxd service uninstall <name> [--purge]
//	vbxd service start|stop|status|pause|continue <name>
//	vbxd service run <name> [<konfiguration.json>] (wird vom Betriebssystem aufgerufen)
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"vbxc/vbxd"
	"vbxc/vbxd/logging"
	"vbxc/vbxd/service"
)

// Version wird beim Build per -ldflags "-X main.Version=..." gesetzt.
var Version = "dev"

func help() string {
	return fmt.Sprintf(`vbxd %s — VBX-Dienstruntime

Aufruf:
  vbxd run <programm.vbb> [--config <datei>] [--name <name>]
                          [--log-level <stufe>] [--log-file <pfad>] [--console]
                          Programm im Vordergrund ausführen

  vbxd service install <konfiguration.json> [--exe <pfad>]
                          Dienst installieren (Windows: Dienst, Linux: systemd)
  vbxd service uninstall <name> [--purge]
  vbxd service start <name>
  vbxd service stop <name>
  vbxd service status <name>
  vbxd service pause <name>
  vbxd service continue <name>
  vbxd service failguard <name>
                          Fehlstartschutz auswerten und ggf. Starttyp auf Manuell setzen
                          (Administrator; unter Windows)
  vbxd service eventlog
                          Ereignisquelle VBX registrieren oder reparieren
                          (Administrator; unter Windows)
  vbxd service run <name> [<konfiguration.json>] (intern: Start durch den Dienstmanager)

  vbxd apikey approve <konfiguration.json>
                          einmalige API-Schlüsselinitialisierung freigeben (Administrator)
  vbxd apikey status <konfiguration.json>
                          Initialisierungsstatus der API-Schlüsselablage anzeigen

  vbxd <programm.vbb>       Kurzform für "vbxd run"
  vbxd -h | --help | help   diese Hilfe
  vbxd -v | --version       Version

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
	config   string
	name     string
	start    string
	exe      string
	user     string
	logLevel string
	logFile  string
	console  bool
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
		case "config":
			f.config, err = needValue()
		case "name":
			f.name, err = needValue()
		case "start":
			f.start, err = needValue()
		case "exe":
			f.exe, err = needValue()
		case "user":
			f.user, err = needValue()
		case "log-level":
			f.logLevel, err = needValue()
		case "log-file":
			f.logFile, err = needValue()
		case "console":
			f.console = true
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
		err = cmdRun(args[1:])
	case "service":
		err = cmdService(args[1:])
	case "apikey":
		err = cmdAPIKey(args[1:])
	default:
		if strings.EqualFold(filepath.Ext(args[0]), ".vbb") {
			err = cmdRun(args)
		} else {
			fmt.Fprintf(os.Stderr, "unbekannter Befehl: %s\n\n%s\n", args[0], help())
			os.Exit(2)
		}
	}
	if err != nil {
		die(err)
	}
}

func cmdRun(args []string) error {
	pos, f, err := parseFlags(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		usage()
	}
	program, err := filepath.Abs(pos[0])
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(program), ".vbb") {
		return fmt.Errorf("erwartet eine .vbb-Datei: %s", pos[0])
	}

	cfg, err := baseConfig(f.config)
	if err != nil {
		return err
	}
	cfg.Program = program
	if f.name != "" {
		cfg.Name = f.name
	}
	if cfg.Name == "" {
		cfg.Name = vbxd.ServiceName(program)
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
	if f.console {
		cfg.Log.Console = true
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return vbxd.RunConfig(ctx, cfg)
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
	case "start":
		if len(pos) != 1 {
			usage()
		}
		return service.Start(pos[0])
	case "stop":
		if len(pos) != 1 {
			usage()
		}
		return service.Stop(pos[0])
	case "pause":
		if len(pos) != 1 {
			usage()
		}
		return service.Pause(pos[0])
	case "continue":
		if len(pos) != 1 {
			usage()
		}
		return service.Continue(pos[0])
	case "failguard":
		if len(pos) != 1 {
			usage()
		}
		message, err := service.FailGuard(pos[0])
		if err != nil {
			return err
		}
		fmt.Println(message)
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
	case "status":
		if len(pos) != 1 {
			usage()
		}
		state, err := service.Status(pos[0])
		if err != nil {
			return err
		}
		fmt.Printf("%s: %s\n", pos[0], state)
		return nil
	case "run":
		if len(pos) < 1 || len(pos) > 2 {
			usage()
		}
		configPath := ""
		if len(pos) == 2 {
			configPath = pos[1]
		}
		return service.Run(pos[0], configPath)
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

func baseConfig(path string) (*vbxd.Config, error) {
	if path == "" {
		cfg := vbxd.DefaultConfig()
		return &cfg, nil
	}
	return vbxd.LoadConfig(path)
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
	fmt.Printf("Starten mit: vbxd service start %s\n", cfg.Name)
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
