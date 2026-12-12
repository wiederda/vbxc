// Package configfile liest die zentrale config.json von VBXW.
//
// Die Datei enthält alle Servereinstellungen. Relative Pfade (Dokumenten-
// verzeichnis, TLS-Dateien) beziehen sich auf das Verzeichnis der
// Konfigurationsdatei, damit ein Dienst unabhängig vom Arbeitsverzeichnis
// gestartet werden kann.
package configfile

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultName ist der standardmäßig verwendete Dateiname.
	DefaultName = "config.json"

	defaultAddress        = "0.0.0.0"
	defaultHTTPPort       = 80
	defaultHTTPSPort      = 443
	defaultRoot           = "./www"
	defaultSessionTimeout = 30 * time.Minute
	defaultMaxBody        = 1048576
	defaultShutdown       = 10 * time.Second
	defaultLogLevel       = "info"
)

// File ist der vollständige Inhalt der config.json.
type File struct {
	Server   ServerConfig   `json:"server"`
	Session  SessionConfig  `json:"session"`
	Request  RequestConfig  `json:"request"`
	Shutdown ShutdownConfig `json:"shutdown"`
	Logging  LoggingConfig  `json:"logging"`

	// Path ist der absolute Pfad der geladenen Datei.
	Path string `json:"-"`

	// BaseDir ist das Verzeichnis der geladenen Datei.
	BaseDir string `json:"-"`

	// Container kennzeichnet den Containerbetrieb. Die folgenden Felder
	// gelten nur dort und werden nicht aus der config.json gelesen.
	Container bool   `json:"-"`
	HTTPPort  int    `json:"-"`
	HTTPSPort int    `json:"-"`
	LogTarget string `json:"-"`

	sessionTimeout  time.Duration
	shutdownTimeout time.Duration
}

// ServerConfig beschreibt Dokumentenverzeichnis, Bind-Adresse und TLS.
type ServerConfig struct {
	Root    string    `json:"root"`
	Address string    `json:"address"`
	Port    int       `json:"port"`
	TLS     TLSConfig `json:"tls"`
}

// TLSConfig steuert HTTPS. Cert und Key sind PEM-Dateien.
type TLSConfig struct {
	Enabled bool   `json:"enabled"`
	Cert    string `json:"cert"`
	Key     string `json:"key"`

	// PQC steuert den hybriden Schlüsselaustausch. Nil bedeutet, dass das
	// bisherige TLS-Verhalten unverändert bleibt.
	PQC *bool `json:"pqc,omitempty"`
}

// SessionConfig steuert die Lebensdauer von Sessions.
type SessionConfig struct {
	Timeout string `json:"timeout"`
}

// RequestConfig begrenzt Anfragen und schaltet die CSRF-Prüfung ein.
type RequestConfig struct {
	MaxBody int64 `json:"max_body"`
	CSRF    bool  `json:"csrf"`
}

// ShutdownConfig begrenzt das geordnete Beenden.
type ShutdownConfig struct {
	Timeout string `json:"timeout"`
}

// LoggingConfig legt die Protokollierungsstufe fest.
type LoggingConfig struct {
	Level string `json:"level"`
}

// Default liefert die Standardwerte der Konfiguration.
func Default() File {
	return File{
		Server: ServerConfig{
			Root:    defaultRoot,
			Address: defaultAddress,
			Port:    0,
		},
		Session:  SessionConfig{Timeout: defaultSessionTimeout.String()},
		Request:  RequestConfig{MaxBody: defaultMaxBody, CSRF: false},
		Shutdown: ShutdownConfig{Timeout: defaultShutdown.String()},
		Logging:  LoggingConfig{Level: defaultLogLevel},
	}
}

// Load liest, ergänzt und prüft eine Konfigurationsdatei. Fehlende Werte
// werden durch Standardwerte ersetzt; unbekannte Felder und ungültige
// Einstellungen werden abgelehnt.
func Load(path string) (*File, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("Konfigurationspfad %q: %w", path, err)
	}
	data, err := os.ReadFile(absolute)
	if err != nil {
		return nil, fmt.Errorf("Konfiguration %s: %w", path, err)
	}

	cfg := Default()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("Konfiguration %s: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("Konfiguration %s: unerwartete weitere Daten", path)
		}
		return nil, fmt.Errorf("Konfiguration %s: %w", path, err)
	}

	cfg.Path = absolute
	cfg.BaseDir = filepath.Dir(absolute)
	cfg.resolvePaths()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("Konfiguration %s: %w", path, err)
	}
	return &cfg, nil
}

// resolvePaths macht relative Pfade relativ zur Konfigurationsdatei absolut.
func (f *File) resolvePaths() {
	if f.Server.Root != "" {
		f.Server.Root = resolvePath(f.BaseDir, f.Server.Root)
	}
	if f.Server.TLS.Cert != "" {
		f.Server.TLS.Cert = resolvePath(f.BaseDir, f.Server.TLS.Cert)
	}
	if f.Server.TLS.Key != "" {
		f.Server.TLS.Key = resolvePath(f.BaseDir, f.Server.TLS.Key)
	}
}

func resolvePath(baseDir, value string) string {
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(baseDir, value)
}

// Validate prüft alle Einstellungen und lehnt fehlerhafte Werte ab.
func (f *File) Validate() error {
	if strings.TrimSpace(f.Server.Address) == "" {
		return errors.New("server.address fehlt")
	}
	if net.ParseIP(f.Server.Address) == nil && !strings.EqualFold(f.Server.Address, "localhost") {
		return fmt.Errorf("server.address %q ist keine gültige IP-Adresse", f.Server.Address)
	}
	if f.Server.Port < 0 || f.Server.Port > 65535 {
		return fmt.Errorf("server.port %d liegt außerhalb von 0 bis 65535", f.Server.Port)
	}
	if err := f.validateTLS(); err != nil {
		return err
	}
	if strings.TrimSpace(f.Server.Root) == "" {
		return errors.New("server.root fehlt")
	}
	info, err := os.Stat(f.Server.Root)
	if err != nil {
		return fmt.Errorf("server.root %q: %w", f.Server.Root, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("server.root %q ist kein Verzeichnis", f.Server.Root)
	}

	session, err := parseDuration("session.timeout", f.Session.Timeout, defaultSessionTimeout)
	if err != nil {
		return err
	}
	shutdown, err := parseDuration("shutdown.timeout", f.Shutdown.Timeout, defaultShutdown)
	if err != nil {
		return err
	}
	f.sessionTimeout = session
	f.shutdownTimeout = shutdown

	if f.Request.MaxBody <= 0 {
		return fmt.Errorf("request.max_body muss größer als 0 sein (ist %d)", f.Request.MaxBody)
	}
	if _, err := ParseLevel(f.Logging.Level); err != nil {
		return err
	}
	return nil
}

func (f *File) validateTLS() error {
	tlsCfg := f.Server.TLS
	if !tlsCfg.Enabled {
		if tlsCfg.Cert != "" || tlsCfg.Key != "" {
			return errors.New("server.tls ist deaktiviert, aber cert oder key ist gesetzt")
		}
		return nil
	}
	if tlsCfg.Cert == "" || tlsCfg.Key == "" {
		return errors.New("server.tls benötigt sowohl cert als auch key")
	}
	for _, file := range []struct {
		field string
		path  string
	}{
		{"server.tls.cert", tlsCfg.Cert},
		{"server.tls.key", tlsCfg.Key},
	} {
		info, err := os.Stat(file.path)
		if err != nil {
			return fmt.Errorf("%s %q: %w", file.field, file.path, err)
		}
		if info.IsDir() {
			return fmt.Errorf("%s %q ist ein Verzeichnis", file.field, file.path)
		}
	}
	if _, err := tls.LoadX509KeyPair(tlsCfg.Cert, tlsCfg.Key); err != nil {
		return fmt.Errorf("server.tls: Zertifikat und Schlüssel: %w", err)
	}
	return nil
}

func parseDuration(name, value string, fallback time.Duration) (time.Duration, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s %q: %w", name, value, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s muss größer als 0 sein", name)
	}
	return d, nil
}

// ParseLevel übersetzt die konfigurierte Protokollierungsstufe.
func ParseLevel(value string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warning", "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("logging.level %q ist ungültig (erwartet: debug, info, warning, error)", value)
	}
}

// EffectivePort liefert den tatsächlichen Port. Bei 0 entscheidet TLS.
func (f *File) EffectivePort() int {
	if f.Server.Port != 0 {
		return f.Server.Port
	}
	if f.Server.TLS.Enabled {
		return defaultHTTPSPort
	}
	return defaultHTTPPort
}

// BindAddr liefert die Bind-Adresse im Format host:port.
func (f *File) BindAddr() string {
	return net.JoinHostPort(f.Server.Address, strconv.Itoa(f.EffectivePort()))
}

// Scheme liefert "http" oder "https".
func (f *File) Scheme() string {
	if f.Server.TLS.Enabled {
		return "https"
	}
	return "http"
}

// SessionTimeout liefert die Lebensdauer einer Session.
func (f *File) SessionTimeout() time.Duration {
	if f.sessionTimeout <= 0 {
		return defaultSessionTimeout
	}
	return f.sessionTimeout
}

// ShutdownTimeout liefert die Frist für das geordnete Beenden.
func (f *File) ShutdownTimeout() time.Duration {
	if f.shutdownTimeout <= 0 {
		return defaultShutdown
	}
	return f.shutdownTimeout
}

// Level liefert die konfigurierte Protokollierungsstufe. Ein ungültiger Wert
// ist bereits in Validate abgelehnt worden; hier gilt dann info.
func (f *File) Level() slog.Level {
	level, err := ParseLevel(f.Logging.Level)
	if err != nil {
		return slog.LevelInfo
	}
	return level
}
