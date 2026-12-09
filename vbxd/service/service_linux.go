//go:build linux

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"vbxc/vbxd"
)

const systemdDir = "/etc/systemd/system"

func unitName(name string) string { return "vbxd-" + name + ".service" }

func unitPath(name string) string { return filepath.Join(systemdDir, unitName(name)) }

// Install schreibt eine systemd-Unit und aktiviert sie je nach Starttyp.
func Install(cfg *vbxd.Config, configPath string, opts InstallOptions) error {
	if os.Geteuid() != 0 {
		return errors.New("Installation als root erforderlich (z. B. sudo vbxd service install ...)")
	}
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
	if _, err := os.Stat(unitPath(cfg.Name)); err == nil {
		return fmt.Errorf("Dienst '%s' existiert bereits (%s)", cfg.Name, unitPath(cfg.Name))
	}

	workDir := cfg.WorkingDir
	if workDir == "" {
		workDir = filepath.Dir(cfg.Program)
	}
	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=" + firstNonEmpty(cfg.Description, cfg.DisplayName, cfg.Name) + "\n")
	b.WriteString("After=network.target\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=simple\n")
	b.WriteString(fmt.Sprintf("ExecStart=\"%s\" service run \"%s\" \"%s\"\n", exe, cfg.Name, configPath))
	b.WriteString("WorkingDirectory=" + workDir + "\n")
	b.WriteString("Environment=" + systemdEnvironmentValue("VBXD_HOME="+vbxd.Home()) + "\n")
	// Wie bei VBXR wirkende Umgebungsvariablen übernimmt die Unit aus der
	// Installationsumgebung. systemd selbst reicht die Shell-Umgebung nicht
	// weiter; deshalb werden die Werte fest in die Unit geschrieben.
	for _, kv := range env {
		b.WriteString("Environment=" + systemdEnvironmentValue(kv) + "\n")
	}
	b.WriteString("Restart=on-failure\nRestartSec=5\n")
	user := strings.TrimSpace(opts.User)
	if strings.EqualFold(user, "LocalSystem") {
		user = ""
	}
	if user != "" {
		b.WriteString("User=" + user + "\n")
	}
	if startType != "disabled" {
		b.WriteString("\n[Install]\nWantedBy=multi-user.target\n")
	}

	if err := os.WriteFile(unitPath(cfg.Name), []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("Unit-Datei schreiben: %w", err)
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if startType != "disabled" {
		if out, err := exec.Command("systemctl", "enable", unitName(cfg.Name)).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl enable: %v: %s", err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// Uninstall stoppt, deaktiviert und entfernt die Unit.
func Uninstall(name string) error {
	if os.Geteuid() != 0 {
		return errors.New("Deinstallation als root erforderlich (z. B. sudo vbxd service uninstall ...)")
	}
	_, _ = exec.Command("systemctl", "stop", unitName(name)).CombinedOutput()
	_, _ = exec.Command("systemctl", "disable", unitName(name)).CombinedOutput()
	if err := os.Remove(unitPath(name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	_, _ = exec.Command("systemctl", "daemon-reload").CombinedOutput()
	_, _ = exec.Command("systemctl", "reset-failed", unitName(name)).CombinedOutput()
	return nil
}

// Start startet den Dienst.
func Start(name string) error { return systemctl("start", name) }

// Stop stoppt den Dienst.
func Stop(name string) error { return systemctl("stop", name) }

// Pause wird von systemd nicht unterstützt.
func Pause(string) error {
	return errors.New("Pause wird unter systemd nicht unterstützt")
}

// Continue wird von systemd nicht unterstützt.
func Continue(string) error {
	return errors.New("Continue wird unter systemd nicht unterstützt")
}

// Status liefert den systemd-Zustand als Text.
func Status(name string) (string, error) {
	out, _ := exec.Command("systemctl", "is-active", unitName(name)).Output()
	switch strings.TrimSpace(string(out)) {
	case "active":
		return "Running", nil
	case "activating":
		return "StartPending", nil
	case "deactivating":
		return "StopPending", nil
	case "failed":
		return "Failed", nil
	default:
		return "Stopped", nil
	}
}

// Run wird von systemd gestartet ("vbxd service run <name> [konfiguration]").
func Run(name, configPath string) error {
	cfg, _, err := loadServiceConfig(name, configPath)
	if err != nil {
		return err
	}
	// Ein systemd-Dienst besitzt keine interaktive Konsole. Im Container
	// (kein INVOCATION_ID/JOURNAL_STREAM) bleibt die Konfiguration
	// maßgeblich, damit 'log.console' die Ausgabe für 'docker logs' liefert.
	// Die JSON-Datei wird dabei nicht verändert.
	if os.Getenv("INVOCATION_ID") != "" || os.Getenv("JOURNAL_STREAM") != "" {
		cfg.Log.Console = false
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return vbxd.RunConfig(ctx, cfg)
}

func systemctl(action, name string) error {
	out, err := exec.Command("systemctl", action, unitName(name)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s %s: %v: %s", action, unitName(name), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return "VBXD"
}
