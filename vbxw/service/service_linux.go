//go:build linux

package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	systemdDir = "/etc/systemd/system"
	unitFile   = Name + ".service"
)

func unitPath() string { return filepath.Join(systemdDir, unitFile) }

// IsService meldet unter Linux immer false. systemd startet VBXW im
// Vordergrund und beendet es über SIGTERM.
func IsService() bool { return false }

// Run führt den Server im Vordergrund aus. Die Signalbehandlung übernimmt die
// Kommandozeile.
func Run(opts RunOptions) error { return opts.Run(context.Background()) }

// Install schreibt eine systemd-Unit und aktiviert sie beim Systemstart.
func Install(opts InstallOptions) error {
	if os.Geteuid() != 0 {
		return errors.New("Installation als root erforderlich (z. B. sudo vbxw install)")
	}
	exe, err := executable(opts)
	if err != nil {
		return err
	}
	cfg, err := configPath(opts)
	if err != nil {
		return err
	}
	if _, err := os.Stat(unitPath()); err == nil {
		return fmt.Errorf("Dienst %q ist bereits installiert (%s)", Name, unitPath())
	}

	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=" + Description + "\n")
	b.WriteString("After=network.target\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=simple\n")
	b.WriteString("ExecStart=" + systemdQuote(exe) + " -config " + systemdQuote(cfg) + "\n")
	b.WriteString("WorkingDirectory=" + systemdQuote(filepath.Dir(cfg)) + "\n")
	if user := strings.TrimSpace(opts.User); user != "" {
		b.WriteString("User=" + user + "\n")
	}
	b.WriteString("Restart=on-failure\n")
	b.WriteString("RestartSec=5s\n\n")
	b.WriteString("[Install]\n")
	b.WriteString("WantedBy=multi-user.target\n")

	if err := os.WriteFile(unitPath(), []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("Unit-Datei schreiben: %w", err)
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("systemctl", "enable", unitFile).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl enable: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Uninstall stoppt, deaktiviert und entfernt die Unit.
func Uninstall() error {
	if os.Geteuid() != 0 {
		return errors.New("Deinstallation als root erforderlich (z. B. sudo vbxw uninstall)")
	}
	_, _ = exec.Command("systemctl", "stop", unitFile).CombinedOutput()
	_, _ = exec.Command("systemctl", "disable", unitFile).CombinedOutput()
	if err := os.Remove(unitPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	_, _ = exec.Command("systemctl", "daemon-reload").CombinedOutput()
	_, _ = exec.Command("systemctl", "reset-failed", unitFile).CombinedOutput()
	return nil
}

// Start startet den Dienst.
func Start() error { return systemctl("start") }

// Stop stoppt den Dienst.
func Stop() error { return systemctl("stop") }

// Status liefert den systemd-Zustand als Text.
func Status() (string, error) {
	if _, err := os.Stat(unitPath()); err != nil {
		return "", fmt.Errorf("Dienst %q ist nicht installiert", Name)
	}
	out, _ := exec.Command("systemctl", "is-active", unitFile).Output()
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

// Logger schreibt auf die Standardfehlerausgabe. systemd übernimmt sie ins
// Journal.
func Logger(level slog.Level) (*slog.Logger, io.Closer, error) {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})), nopCloser{}, nil
}

func systemctl(action string) error {
	out, err := exec.Command("systemctl", action, unitFile).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s %s: %v: %s", action, unitFile, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// systemdQuote setzt ein Argument für ExecStart in Anführungszeichen. Prozent-
// zeichen müssen als Spezifizierer maskiert werden.
func systemdQuote(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`)
	return `"` + replacer.Replace(value) + `"`
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
