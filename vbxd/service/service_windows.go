//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"vbxc/vbxd"
	"vbxc/vbxd/logging"
)

// Install registriert den Dienst beim Windows-Dienstmanager.
func Install(cfg *vbxd.Config, configPath string, opts InstallOptions) error {
	startType, err := NormalizeStartType(opts.StartType)
	if err != nil {
		return err
	}
	exe, err := executable(opts)
	if err != nil {
		return err
	}
	env, err := ServiceEnvironment()
	if err != nil {
		return err
	}

	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("Dienstmanager: %w", err)
	}
	defer m.Disconnect()

	if existing, err := m.OpenService(cfg.Name); err == nil {
		existing.Close()
		return fmt.Errorf("Dienst '%s' existiert bereits", cfg.Name)
	}

	mcfg := mgr.Config{
		DisplayName:      cfg.DisplayName,
		Description:      cfg.Description,
		StartType:        mgr.StartAutomatic,
		ServiceStartName: serviceAccountName(cfg.Service.Account),
	}
	switch startType {
	case "manual":
		mcfg.StartType = mgr.StartManual
	case "disabled":
		mcfg.StartType = mgr.StartDisabled
	case "delayed":
		mcfg.StartType = mgr.StartAutomatic
		mcfg.DelayedAutoStart = true
	}
	if mcfg.DisplayName == "" {
		mcfg.DisplayName = cfg.Name
	}

	// Die Binary startet sich selbst im Dienstmodus. Der vollständige Pfad
	// der JSON-Konfiguration wird in der Dienstkommandozeile hinterlegt,
	// damit Windows den Dienst unabhängig vom Arbeitsverzeichnis starten
	// kann. Die JSON-Datei wird dabei nicht kopiert oder verändert.
	s, err := m.CreateService(cfg.Name, exe, mcfg, "service", "run", cfg.Name, configPath)
	if err != nil {
		return fmt.Errorf("Dienst anlegen: %w", err)
	}
	defer s.Close()

	// Ein Windows-Dienst erbt die Umgebung der Installationsshell nicht.
	// Die Variablen, die auch VBXR auswertet (Plugins, FFmpeg), werden
	// deshalb am Dienstschlüssel hinterlegt. Der Dienstmanager übergibt sie
	// beim Start an den Prozess; bei einem Fehler wird der Dienst wieder
	// entfernt, damit keine unvollständige Installation zurückbleibt.
	if err := setServiceEnvironment(cfg.Name, env); err != nil {
		_ = s.Delete()
		return err
	}

	// Ereignisquelle für das Windows-Ereignisprotokoll. Alle VBX-Dienste
	// verwenden dieselbe Quelle 'VBX'; sie wird zentral und idempotent
	// registriert. Schlägt die Registrierung fehl, bleibt der Dienst über
	// Logdatei/Konsole nutzbar.
	if err := logging.EnsureEventSource(); err != nil {
		fmt.Printf("Hinweis: Ereignisquelle '%s' konnte nicht registriert werden: %v\n", logging.EventSource, err)
	}
	return nil
}

// serviceAccountName übersetzt die Installationsvorgabe in den von Windows
// erwarteten Kontonamen. Für LocalSystem bleibt das Feld leer (Standard).
// Passwörter werden bewusst nicht aus der JSON übernommen.
func serviceAccountName(account string) string {
	switch strings.ToLower(strings.TrimSpace(account)) {
	case "", "localsystem", "system", `nt authority\system`:
		return ""
	case "localservice", `nt authority\localservice`:
		return `NT AUTHORITY\LocalService`
	case "networkservice", `nt authority\networkservice`:
		return `NT AUTHORITY\NetworkService`
	default:
		return strings.TrimSpace(account)
	}
}

// setServiceEnvironment hinterlegt die Zuweisungen als Umgebung des Dienstes.
// Windows speichert sie als REG_MULTI_SZ im Dienstschlüssel und übergibt sie
// beim Start an den Dienstprozess. Systemweite Variablen bleiben zusätzlich
// wirksam; bei gleichem Namen hat der Dienstwert Vorrang.
func setServiceEnvironment(name string, values []string) error {
	if len(values) == 0 {
		return nil
	}
	key, _, err := registry.CreateKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Services\`+name,
		registry.SET_VALUE,
	)
	if err != nil {
		return fmt.Errorf("Dienstumgebung: Dienstschlüssel öffnen: %w", err)
	}
	defer key.Close()
	if err := key.SetStringsValue("Environment", values); err != nil {
		return fmt.Errorf("Dienstumgebung schreiben: %w", err)
	}
	return nil
}

// Uninstall stoppt und entfernt den Dienst.
func Uninstall(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("Dienstmanager: %w", err)
	}
	defer m.Disconnect()

	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("Dienst '%s': %w", name, err)
	}

	status, err := s.Query()
	if err != nil {
		s.Close()
		return err
	}
	if status.State != svc.Stopped {
		_, _ = s.Control(svc.Stop)
		if err := waitState(s, svc.Stopped, 15*time.Second); err != nil {
			s.Close()
			return err
		}
	}
	if err := s.Delete(); err != nil {
		s.Close()
		return fmt.Errorf("Dienst löschen: %w", err)
	}
	s.Close()

	// Die Ereignisquelle wird von allen VBX-Diensten gemeinsam genutzt und
	// deshalb erst entfernt, wenn kein VBX-Dienst mehr installiert ist.
	removeEventSourceIfUnused(m)
	return nil
}

// removeEventSourceIfUnused entfernt die gemeinsame Ereignisquelle nur, wenn
// kein weiterer Dienst mehr auf die vbxd-Binary verweist.
func removeEventSourceIfUnused(m *mgr.Mgr) {
	names, err := m.ListServices()
	if err != nil {
		return
	}
	for _, name := range names {
		s, err := m.OpenService(name)
		if err != nil {
			continue
		}
		cfg, err := s.Config()
		s.Close()
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(cfg.BinaryPathName), "vbxd") {
			return
		}
	}
	_ = logging.RemoveEventSource()
}

// Start startet den Dienst und wartet auf den Zustand Running.
func Start(name string) error {
	s, m, err := open(name)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()

	state, err := s.Query()
	if err != nil {
		return fmt.Errorf("Dienst '%s': Zustand nicht abrufbar: %w", name, err)
	}
	if state.State == svc.Running {
		// Der Dienst läuft bereits; ein Neustart ist nicht erforderlich.
		return nil
	}

	if err := s.Start(); err != nil {
		return fmt.Errorf("Dienst starten: %w", err)
	}
	return waitState(s, svc.Running, 30*time.Second)
}

// Stop stoppt den Dienst und wartet auf den Zustand Stopped.
func Stop(name string) error {
	s, m, err := open(name)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()
	_, _ = s.Control(svc.Stop)
	return waitState(s, svc.Stopped, 30*time.Second)
}

// Pause pausiert den Dienst.
func Pause(name string) error {
	s, m, err := open(name)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()
	if _, err := s.Control(svc.Pause); err != nil {
		return fmt.Errorf("Dienst pausieren: %w", err)
	}
	return waitState(s, svc.Paused, 15*time.Second)
}

// Continue setzt den Dienst fort.
func Continue(name string) error {
	s, m, err := open(name)
	if err != nil {
		return err
	}
	defer m.Disconnect()
	defer s.Close()
	if _, err := s.Control(svc.Continue); err != nil {
		return fmt.Errorf("Dienst fortsetzen: %w", err)
	}
	return waitState(s, svc.Running, 15*time.Second)
}

// Status liefert den Zustand des Dienstes als Text.
func Status(name string) (string, error) {
	s, m, err := open(name)
	if err != nil {
		// Ohne Administratorrechte verweigert mgr.Connect den Zugriff.
		// Die reine Statusabfrage ist auch mit eingeschränkten Rechten
		// möglich, deshalb dieser Fallback.
		if state, qerr := queryStatus(name); qerr == nil {
			return state, nil
		} else if errors.Is(qerr, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return "", fmt.Errorf("Dienst '%s' existiert nicht", name)
		}
		return "", err
	}
	defer m.Disconnect()
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return "", err
	}
	return stateString(st.State), nil
}

// queryStatus liest den Dienstzustand mit nur LESEN-Rechten.
func queryStatus(name string) (string, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "", err
	}
	defer windows.CloseServiceHandle(scm)
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "", err
	}
	h, err := windows.OpenService(scm, ptr, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return "", err
	}
	defer windows.CloseServiceHandle(h)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &st); err != nil {
		return "", err
	}
	return stateString(svc.State(st.CurrentState)), nil
}

func open(name string) (*mgr.Service, *mgr.Mgr, error) {
	m, err := mgr.Connect()
	if err != nil {
		return nil, nil, fmt.Errorf("Dienstmanager: %w", err)
	}
	s, err := m.OpenService(name)
	if err != nil {
		m.Disconnect()
		return nil, nil, fmt.Errorf("Dienst '%s': %w", name, err)
	}
	return s, m, nil
}

func waitState(s *mgr.Service, want svc.State, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == want {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("Dienst hat den Zustand %s nicht innerhalb von %s erreicht", stateString(want), timeout)
}

func stateString(st svc.State) string {
	switch st {
	case svc.Stopped:
		return "Stopped"
	case svc.StartPending:
		return "StartPending"
	case svc.StopPending:
		return "StopPending"
	case svc.Running:
		return "Running"
	case svc.ContinuePending:
		return "ContinuePending"
	case svc.PausePending:
		return "PausePending"
	case svc.Paused:
		return "Paused"
	default:
		return "Unknown"
	}
}

// Run wird vom Windows-Dienstmanager gestartet ("vbxd service run <name> [konfiguration]").
func Run(name, configPath string) error {
	isSvc, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !isSvc {
		return errors.New("'service run' muss vom Windows-Dienstmanager gestartet werden; Dienstprogramme werden mit 'vbxd service install' installiert und über den Dienstmanager gestartet")
	}
	cfg, configPath, err := loadServiceConfig(name, configPath)
	if err != nil {
		return err
	}
	// Ein Dienst besitzt keine interaktive Konsole. Die JSON-Datei wird
	// dabei nicht verändert.
	cfg.Log.Console = false
	log, err := cfg.NewLogger()
	if err != nil {
		return err
	}
	defer log.Close()

	initialized, err := vbxd.PrepareAPIKey(cfg, log)
	if err != nil {
		log.Criticalf("Dienst '%s': API-Schlüssel: %v", name, err)
		log.EventServiceStartFailed(err)
		markStartFailure(name, log)
		return err
	}
	if initialized {
		log.Infof("API-Schlüsselinitialisierung für '%s' abgeschlossen; Programm wird nicht ausgeführt.", name)
		markStartSuccess(name, log)
		return svc.Run(name, &setupHandler{})
	}

	rt, err := vbxd.NewRuntime(cfg, log)
	if err != nil {
		log.Criticalf("Dienst '%s': %v", name, err)
		log.EventServiceStartFailed(err)
		markStartFailure(name, log)
		return err
	}
	log.Infof("Dienst '%s' wird über den Dienstmanager gestartet (%s)", name, configPath)
	return svc.Run(name, &handler{rt: rt, cfg: cfg, log: log})
}

// setupHandler meldet dem Dienstmanager einen erfolgreich abgeschlossenen
// Einrichtungslauf, ohne die VBB-Datei auszuführen.
type setupHandler struct{}

func (*setupHandler) Execute(_ []string, _ <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}
	changes <- svc.Status{State: svc.Stopped}
	return false, 0
}

type handler struct {
	rt  *vbxd.Runtime
	cfg *vbxd.Config
	log *logging.Logger
}

func (h *handler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (svcSpecific bool, code uint32) {
	// Ein Panic im Dienstbetrieb wird als schwerwiegender Laufzeitfehler
	// protokolliert und beendet den Dienst kontrolliert, statt den Prozess
	// unkontrolliert abzubrechen.
	defer func() {
		if rec := recover(); rec != nil {
			err := fmt.Errorf("Panic: %v", rec)
			h.log.Criticalf("Dienst '%s': %v", h.cfg.Name, err)
			h.log.EventRuntimeFatalError(err)
			svcSpecific, code = false, 1
		}
	}()

	const accepted = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPauseAndContinue
	changes <- svc.Status{State: svc.StartPending}

	if err := h.rt.Start(context.Background()); err != nil {
		h.log.Criticalf("Dienststart fehlgeschlagen: %v", err)
		h.log.EventServiceStartFailed(err)
		markStartFailure(h.cfg.Name, h.log)
		changes <- svc.Status{State: svc.Stopped}
		return false, 1
	}
	markStartSuccess(h.cfg.Name, h.log)
	changes <- svc.Status{State: svc.Running, Accepts: accepted}
	current := svc.Status{State: svc.Running, Accepts: accepted}

	for req := range r {
		switch req.Cmd {
		case svc.Interrogate:
			changes <- current
		case svc.Stop, svc.Shutdown:
			changes <- svc.Status{State: svc.StopPending}
			reason := vbxd.ReasonStop
			if req.Cmd == svc.Shutdown {
				reason = vbxd.ReasonShutdown
			}
			timeout := time.Duration(h.cfg.ShutdownTimeout) * time.Millisecond
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			err := h.rt.Shutdown(ctx, reason)
			cancel()
			if err != nil {
				h.log.Errorf("Beendigung: %v", err)
			}
			changes <- svc.Status{State: svc.Stopped}
			return false, 0
		case svc.Pause:
			if err := h.rt.Pause(); err != nil {
				h.log.Errorf("Pause: %v", err)
			}
			current = svc.Status{State: svc.Paused, Accepts: accepted}
			changes <- current
		case svc.Continue:
			if err := h.rt.Continue(); err != nil {
				h.log.Errorf("Continue: %v", err)
			}
			current = svc.Status{State: svc.Running, Accepts: accepted}
			changes <- current
		}
	}

	// Kanal geschlossen: Dienst kontrolliert beenden.
	timeout := time.Duration(h.cfg.ShutdownTimeout) * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	_ = h.rt.Shutdown(ctx, vbxd.ReasonShutdown)
	return false, 0
}
