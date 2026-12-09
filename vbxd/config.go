package vbxd

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"vbxc/vbxd/logging"
)

// Config ist die Dienstkonfiguration von VBXD. Sie wird als JSON neben der
// Programminformation abgelegt; die .vbb-Datei selbst bleibt unverändert.
type Config struct {
	Name            string        `json:"name"`
	DisplayName     string        `json:"display_name,omitempty"`
	Description     string        `json:"description,omitempty"`
	Program         string        `json:"program"`
	WorkingDir      string        `json:"working_dir,omitempty"`
	ShutdownTimeout int           `json:"shutdown_timeout"` // Millisekunden
	Log             LogConfig     `json:"log"`
	API             APIConfig     `json:"api"`
	Service         ServiceConfig `json:"service,omitempty"`
	Timers          TimerConfig   `json:"timers"`

	// BaseDir ist das Verzeichnis der geladenen JSON-Datei. Es dient zum
	// Auflösen relativer Pfade, insbesondere der Übergabedatei für die
	// API-Schlüsselinitialisierung, und wird nicht serialisiert.
	BaseDir string `json:"-"`

	// resolvedAPIKey enthält den zur Laufzeit ermittelten Schlüssel. Er wird
	// bewusst nicht in die JSON-Datei zurückgeschrieben.
	resolvedAPIKey string
}

// LogConfig konfiguriert die Protokollierung.
type LogConfig struct {
	Level       string `json:"level"`
	File        string `json:"file,omitempty"`
	Console     bool   `json:"console"`
	EventLog    bool   `json:"eventlog"`
	MaxSizeMB   int    `json:"max_size_mb,omitempty"`   // ältere Angabe in MiB
	MaxFileSize int64  `json:"max_file_size,omitempty"` // Rotationsgröße in Bytes
	MaxFiles    int    `json:"max_files,omitempty"`
}

// APIConfig konfiguriert den HTTP-Server.
type APIConfig struct {
	Enabled        bool           `json:"enabled"`
	Bind           string         `json:"bind"`
	APIKey         string         `json:"api_key,omitempty"` // ältere, direkte Schlüsselangabe
	TLSCert        string         `json:"tls_cert,omitempty"`
	TLSKey         string         `json:"tls_key,omitempty"`
	AllowedMethods []string       `json:"allowed_methods,omitempty"`
	MaxBodyBytes   int            `json:"max_body_bytes,omitempty"`
	Authentication AuthConfig     `json:"authentication"`
	Permissions    APIPermissions `json:"permissions"`
}

// APIPermissions steuert, welche Aktionen über die HTTP-API und über
// sicherheitsrelevante Runtime-Funktionen ausgeführt werden dürfen. Die Werte
// stammen ausschließlich aus der Dienstkonfiguration; eine VBB kann sie nicht
// erweitern. Nicht ausdrücklich freigegebene Aktionen sind verboten.
type APIPermissions struct {
	// Read erlaubt GET- und HEAD-Anfragen. Der Standard ist true, damit
	// bestehende lesende Routen unverändert funktionieren.
	Read bool `json:"read"`

	Services ServiceControlPermissions `json:"services"`
}

// ServiceControlPermissions schaltet die Dienststeuerung frei und begrenzt sie
// auf ausdrücklich genannte Dienstnamen. Ist Enabled false, sind alle
// Steuerungsaktionen gesperrt. Leere Listen erlauben nichts.
type ServiceControlPermissions struct {
	Enabled bool     `json:"enabled"`
	Start   []string `json:"start,omitempty"`
	Stop    []string `json:"stop,omitempty"`
	Restart []string `json:"restart,omitempty"`
}

// AuthConfig konfiguriert die API-Authentifizierung.
type AuthConfig struct {
	Enabled bool   `json:"enabled,omitempty"`
	Type    string `json:"type,omitempty"`
	Sec     bool   `json:"sec,omitempty"`
	// Key ist bei sec=false ein Dateipfad und bei sec=true ein
	// Registry-Pfad (z. B. HKCU\Software\VBX\Services\Demo\ApiKey).
	Key string `json:"api_key,omitempty"`
	// HandoverFile ist die geschützte Klartextdatei für die einmalige
	// Schlüsselinitialisierung. Leer = api-key.txt im Konfigurationsordner.
	HandoverFile string `json:"handover_file,omitempty"`
}

// ServiceConfig konfiguriert das Dienststartverhalten.
type ServiceConfig struct {
	StartType string `json:"start_type,omitempty"`
	Account   string `json:"account,omitempty"`
}

// TimerConfig konfiguriert die Ereignisausführung.
type TimerConfig struct {
	// MaxConcurrent begrenzt die Zahl gleichzeitig aktiver Timer-Rückrufe.
	// Ein Rückruf belegt einen Platz, bis er zurückkehrt, auch während eines
	// blockierenden Builtins. Bei Erreichen des Limits wartet der nächste
	// Timer, bis ein Platz frei wird.
	MaxConcurrent int `json:"max_concurrent,omitempty"`
}

// DefaultConfig liefert die Standardwerte. Die Bind-Adresse ist absichtlich
// auf localhost beschränkt, damit ein API-Server nicht ungeschützt im Netz
// erreichbar ist.
func DefaultConfig() Config {
	return Config{
		ShutdownTimeout: 30000,
		Service:         ServiceConfig{StartType: "automatic", Account: "LocalSystem"},
		Log: LogConfig{
			Level:       "info",
			Console:     true,
			MaxSizeMB:   10,
			MaxFileSize: 10 << 20,
			MaxFiles:    5,
		},
		API: APIConfig{
			Enabled:        false,
			Bind:           "127.0.0.1:8080",
			AllowedMethods: []string{"GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE"},
			MaxBodyBytes:   1 << 20,
			// Lesen bleibt standardmäßig erlaubt; die Dienststeuerung ist
			// bewusst gesperrt, bis sie ausdrücklich freigegeben wird.
			Permissions: APIPermissions{Read: true},
		},
		Timers: TimerConfig{MaxConcurrent: 4},
	}
}

// LoadConfig liest eine Konfigurationsdatei und ergänzt fehlende Werte mit
// den Standardwerten.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("Konfiguration %s: %w", path, err)
	}
	cfg.applyDefaults()
	baseDir := filepath.Dir(path)
	if abs, err := filepath.Abs(baseDir); err == nil {
		baseDir = abs
	}
	cfg.BaseDir = baseDir
	cfg.resolvePaths(baseDir)
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("Konfiguration %s: %w", path, err)
	}
	return &cfg, nil
}

// Save schreibt die Konfiguration im JSON-Format.
func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (c *Config) applyDefaults() {
	def := DefaultConfig()
	if c.ShutdownTimeout <= 0 {
		c.ShutdownTimeout = def.ShutdownTimeout
	}
	if strings.TrimSpace(c.Log.Level) == "" {
		c.Log.Level = def.Log.Level
	}
	if c.Log.MaxFileSize <= 0 {
		if c.Log.MaxSizeMB > 0 {
			c.Log.MaxFileSize = int64(c.Log.MaxSizeMB) << 20
		} else {
			c.Log.MaxFileSize = def.Log.MaxFileSize
		}
	}
	if c.Log.MaxSizeMB <= 0 {
		c.Log.MaxSizeMB = int(c.Log.MaxFileSize >> 20)
	}
	if c.Log.MaxFiles <= 0 {
		c.Log.MaxFiles = def.Log.MaxFiles
	}
	if strings.TrimSpace(c.API.Bind) == "" {
		c.API.Bind = def.API.Bind
	}
	if c.API.Authentication.Enabled && strings.TrimSpace(c.API.Authentication.Type) == "" {
		c.API.Authentication.Type = "bearer"
	}
	if len(c.API.AllowedMethods) == 0 {
		c.API.AllowedMethods = def.API.AllowedMethods
	}
	if c.API.MaxBodyBytes <= 0 {
		c.API.MaxBodyBytes = def.API.MaxBodyBytes
	}
	if c.Timers.MaxConcurrent <= 0 {
		c.Timers.MaxConcurrent = def.Timers.MaxConcurrent
	}
	if c.DisplayName == "" {
		c.DisplayName = c.Name
	}
	if strings.TrimSpace(c.Service.StartType) == "" {
		c.Service.StartType = def.Service.StartType
	}
	if strings.TrimSpace(c.Service.Account) == "" {
		c.Service.Account = def.Service.Account
	}
}

// resolvePaths macht relative Programmpfade relativ zur Konfigurationsdatei
// absolut. So bleibt eine Installation unabhängig vom Arbeitsverzeichnis des
// Dienstes.
func (c *Config) resolvePaths(baseDir string) {
	resolve := func(p string) string {
		if strings.TrimSpace(p) == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Clean(filepath.Join(baseDir, p))
	}
	c.Program = resolve(c.Program)
	c.WorkingDir = resolve(c.WorkingDir)
	c.Log.File = resolve(c.Log.File)
	c.API.TLSCert = resolve(c.API.TLSCert)
	c.API.TLSKey = resolve(c.API.TLSKey)
	if !c.API.Authentication.Sec {
		c.API.Authentication.Key = resolve(c.API.Authentication.Key)
	}
	c.API.Authentication.HandoverFile = resolve(c.API.Authentication.HandoverFile)
}

// HandoverPath liefert die Übergabedatei für die einmalige
// API-Schlüsselinitialisierung. Ohne ausdrückliche Angabe wird api-key.txt im
// Verzeichnis der Konfigurationsdatei verwendet.
func (c *Config) HandoverPath() string {
	if p := strings.TrimSpace(c.API.Authentication.HandoverFile); p != "" {
		if filepath.IsAbs(p) || strings.TrimSpace(c.BaseDir) == "" {
			return p
		}
		return filepath.Join(c.BaseDir, p)
	}
	if strings.TrimSpace(c.BaseDir) == "" {
		return ""
	}
	return filepath.Join(c.BaseDir, "api-key.txt")
}

// EffectiveAPIKey liefert den zur Laufzeit ermittelten oder den direkt in der
// Konfiguration angegebenen API-Schlüssel.
func (c *Config) EffectiveAPIKey() string {
	if c == nil {
		return ""
	}
	if c.resolvedAPIKey != "" {
		return c.resolvedAPIKey
	}
	return c.API.APIKey
}

// Validate prüft die Konfiguration vor dem Start.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Program) == "" {
		return errors.New("program fehlt")
	}
	if c.ShutdownTimeout <= 0 {
		return errors.New("shutdown_timeout muss größer als 0 sein")
	}
	if c.Log.Level != "" {
		switch strings.ToLower(c.Log.Level) {
		case "debug", "info", "warning", "warn", "error", "critical", "fatal":
		default:
			return fmt.Errorf("unbekannter Log-Level %q", c.Log.Level)
		}
	}
	if strings.TrimSpace(c.API.Bind) != "" {
		if _, _, err := net.SplitHostPort(c.API.Bind); err != nil {
			return fmt.Errorf("api.bind %q ist keine gültige Adresse host:port: %w", c.API.Bind, err)
		}
	}
	for _, m := range c.API.AllowedMethods {
		switch strings.ToUpper(strings.TrimSpace(m)) {
		case "GET", "POST", "PUT", "DELETE", "HEAD", "OPTIONS", "PATCH":
		default:
			return fmt.Errorf("api.allowed_methods: unbekannte Methode %q", m)
		}
	}
	for _, group := range []struct {
		name string
		list []string
	}{
		{"start", c.API.Permissions.Services.Start},
		{"stop", c.API.Permissions.Services.Stop},
		{"restart", c.API.Permissions.Services.Restart},
	} {
		for _, svc := range group.list {
			if strings.TrimSpace(svc) == "" {
				return fmt.Errorf("api.permissions.services.%s: leerer Dienstname", group.name)
			}
			if strings.ContainsAny(svc, "\r\n") {
				return fmt.Errorf("api.permissions.services.%s: Dienstname darf keine Zeilenumbrüche enthalten", group.name)
			}
		}
	}
	if (c.API.TLSCert == "") != (c.API.TLSKey == "") {
		return errors.New("api.tls_cert und api.tls_key müssen gemeinsam gesetzt werden")
	}
	if c.API.TLSCert != "" {
		if _, err := os.Stat(c.API.TLSCert); err != nil {
			return fmt.Errorf("api.tls_cert: %w", err)
		}
		if _, err := os.Stat(c.API.TLSKey); err != nil {
			return fmt.Errorf("api.tls_key: %w", err)
		}
	}
	if c.Service.Account != "" {
		if strings.ContainsAny(c.Service.Account, "\r\n") {
			return errors.New("service.account darf keine Zeilenumbrüche enthalten")
		}
	}
	switch strings.ToLower(strings.TrimSpace(c.Service.StartType)) {
	case "auto", "automatic", "manual", "disabled", "delayed", "delayed-auto":
	default:
		return fmt.Errorf("unbekannter service.start_type %q", c.Service.StartType)
	}
	if c.API.Enabled && c.API.Authentication.Enabled {
		authType := strings.ToUpper(strings.TrimSpace(c.API.Authentication.Type))
		if authType != "" && authType != "BEARER" {
			return fmt.Errorf("api.authentication.type: nicht unterstütztes Verfahren %q (erwartet: bearer)", c.API.Authentication.Type)
		}
		if strings.TrimSpace(c.API.Authentication.Key) == "" {
			return errors.New("api.authentication.api_key fehlt")
		}
		if !c.API.Authentication.Sec {
			if _, err := os.Stat(c.API.Authentication.Key); err != nil {
				return fmt.Errorf("api.authentication.api_key: %w", err)
			}
		}
	}
	return nil
}

// NewLogger erstellt den Logger aus der Konfiguration.
func (c *Config) NewLogger() (*logging.Logger, error) {
	return logging.New(logging.Options{
		Level:        c.Log.Level,
		File:         c.Log.File,
		Console:      c.Log.Console,
		EventLog:     c.Log.EventLog,
		Service:      c.Name,
		MaxSizeBytes: c.Log.MaxFileSize,
		MaxFiles:     c.Log.MaxFiles,
	})
}

// Home liefert das VBXD-Datenverzeichnis. VBXD_HOME hat Vorrang.
func Home() string {
	if h := strings.TrimSpace(os.Getenv("VBXD_HOME")); h != "" {
		return h
	}
	if os.Getenv("ProgramData") != "" {
		return filepath.Join(os.Getenv("ProgramData"), "vbxd")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "vbxd")
	}
	return filepath.Join(os.TempDir(), "vbxd")
}

// ConfigPath liefert den Konfigurationspfad eines Dienstnamens.
func ConfigPath(name string) string {
	return filepath.Join(Home(), normalizeName(name)+".json")
}

// normalizeName macht aus einem Programmnamen einen sicheren Dienstnamen.
func normalizeName(name string) string {
	name = strings.TrimSpace(name)
	if ext := filepath.Ext(name); strings.EqualFold(ext, ".vbb") || strings.EqualFold(ext, ".vb") {
		name = strings.TrimSuffix(name, ext)
	}
	name = filepath.Base(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "vbxd"
	}
	return out
}

// ServiceName leitet den Dienstnamen aus einem Programmnamen ab.
func ServiceName(program string) string {
	return normalizeName(program)
}
