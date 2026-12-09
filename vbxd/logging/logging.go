// Package logging stellt die zentrale Protokollierung von VBXD bereit.
//
// Ausgabekanäle: Konsole, Logdatei (mit Größenrotation) und – unter Windows –
// das Windows-Ereignisprotokoll. Die Kanäle sind unabhängig von der
// Betriebssystemintegration; die Runtime kann auch ohne Dienst protokollieren.
package logging

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"vbxc/host"
)

// EventSource ist die gemeinsame Windows-Ereignisquelle aller VBX-Dienste.
const EventSource = "VBX"

// Version ist die Version der laufenden VBX-Runtime für EventLog-Einträge.
// Sie wird von cmd/vbxd gesetzt.
var Version = "dev"

// SetVersion setzt die Runtime-Version für EventLog-Einträge.
func SetVersion(v string) {
	if strings.TrimSpace(v) != "" {
		Version = strings.TrimSpace(v)
	}
}

// Feste Event-IDs. Die IDs sind dauerhaft stabil und dürfen nicht für andere
// Bedeutungen wiederverwendet werden.
//
// In das Windows-Anwendungsprotokoll gelangen ausschließlich Fehler. Die IDs
// 1000, 1001 und 1200 sind für die früher geschriebenen Erfolgs- und
// Warnmeldungen reserviert und werden nicht mehr ausgegeben: Den
// Dienstlebenszyklus protokolliert bereits der Service Control Manager im
// Systemprotokoll, und Warnungen gehören in das Datei-Log.
const (
	EventServiceStarted          uint32 = 1000 // reserviert, wird nicht geschrieben
	EventServiceStopped          uint32 = 1001 // reserviert, wird nicht geschrieben
	EventServiceStartFailed      uint32 = 1100
	EventRuntimeFatalError       uint32 = 1101
	EventAPIStartFailed          uint32 = 1102
	EventAPIKeyLoadFailed        uint32 = 1103
	EventServiceUnexpectedStop   uint32 = 1104
	EventServiceStopFailed       uint32 = 1105
	EventSecurityOperationFailed uint32 = 1106
	EventServiceWarning          uint32 = 1200 // reserviert, wird nicht geschrieben
)

// Event beschreibt einen EventLog-Eintrag. Nur Fehlerereignisse werden auf
// diesem Weg protokolliert; normale Meldungen laufen über Logf.
type Event struct {
	ID      uint32
	Name    string
	Level   host.Level
	Message string
}

// Options konfiguriert die Protokollierung.
type Options struct {
	Level     string // debug, info, warning, error, critical
	File      string // Pfad der Logdatei (leer = keine Datei)
	Console   bool   // Ausgabe auf stderr
	EventLog  bool   // Windows-Ereignisprotokoll
	Service   string // Dienstname für EventLog-Einträge
	MaxSizeMB int    // Rotationsgröße in MiB (ältere Angabe)
	// MaxSizeBytes hat Vorrang vor MaxSizeMB und erlaubt exakte Größen.
	MaxSizeBytes int64
	MaxFiles     int // Anzahl aufbewahrter Dateien (0 = 5)
}

// ParseLevel wandelt einen Text in einen Schweregrad.
func ParseLevel(s string) (host.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "info":
		return host.LevelInfo, nil
	case "debug":
		return host.LevelDebug, nil
	case "warning", "warn":
		return host.LevelWarning, nil
	case "error":
		return host.LevelError, nil
	case "critical", "fatal":
		return host.LevelCritical, nil
	default:
		return host.LevelInfo, fmt.Errorf("unbekannter Log-Level %q (erwartet: debug, info, warning, error, critical)", s)
	}
}

// Logger schreibt protokollierte Zeilen in alle konfigurierten Kanäle.
type Logger struct {
	mu      sync.Mutex
	level   host.Level
	service string
	console io.Writer
	file    *rotatingFile
	events  eventSink
	closed  bool
}

// New öffnet die konfigurierten Kanäle.
func New(opts Options) (*Logger, error) {
	level, err := ParseLevel(opts.Level)
	if err != nil {
		return nil, err
	}
	l := &Logger{level: level, service: strings.TrimSpace(opts.Service)}
	if opts.Console {
		l.console = os.Stderr
	}
	if strings.TrimSpace(opts.File) != "" {
		rf, err := newRotatingFile(opts.File, opts.MaxSizeMB, opts.MaxSizeBytes, opts.MaxFiles)
		if err != nil {
			l.Close()
			return nil, fmt.Errorf("Logdatei %q: %w", opts.File, err)
		}
		l.file = rf
	}
	if opts.EventLog {
		sink, err := openEventSink()
		if err != nil {
			// Das Ereignisprotokoll ist optional: ohne registrierte Quelle
			// läuft die Protokollierung über Konsole und Datei weiter.
			l.Logf(host.LevelWarning, "Windows-Ereignisprotokoll nicht verfügbar: %v", err)
		} else {
			l.events = sink
		}
	}
	return l, nil
}

// Logf schreibt eine normale Meldung in Konsole und Logdatei. EventLog-Einträge
// entstehen ausschließlich über die Event-Methoden; so bleibt das EventLog auf
// wichtige Betriebsereignisse beschränkt.
func (l *Logger) Logf(level host.Level, format string, args ...any) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	l.writeLocked(level, fmt.Sprintf(format, args...))
}

// writeLocked schreibt eine Zeile in die normalen Kanäle. Der Aufrufer hält
// l.mu.
func (l *Logger) writeLocked(level host.Level, msg string) {
	if level < l.level {
		return
	}
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().Format(time.RFC3339), level, msg)
	if l.console != nil {
		io.WriteString(l.console, line)
	}
	if l.file != nil {
		if _, err := l.file.Write([]byte(line)); err != nil && l.console != nil {
			io.WriteString(l.console, "vbxd: Logdatei nicht beschreibbar: "+err.Error()+"\n")
		}
	}
}

// Event schreibt ein Fehlerereignis in das Windows-Ereignisprotokoll.
//
// Erfolgreiche Start- und Beendigungsmeldungen sowie Warnungen sind dort nicht
// vorgesehen; sie gehören in Datei und Konsole und laufen ausschließlich über
// Logf. Die eingestellte Log-Stufe beeinflusst das Ereignisprotokoll nicht.
// Damit Fehler bei deaktiviertem Ereignisprotokoll nicht verloren gehen,
// protokolliert der Aufrufer die Einzelheiten zusätzlich über Logf.
func (l *Logger) Event(ev Event) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	if l.events == nil || !eventLogLevel(ev.Level) {
		return
	}
	if err := l.events.Write(ev.Level, ev.ID, l.formatEvent(ev)); err != nil {
		// Ein fehlgeschlagener EventLog-Schreibvorgang darf den Dienst nicht
		// beeinträchtigen. Er wird einmal im normalen Log vermerkt; danach
		// wird die Senke geschlossen, damit keine Fehlerschleife entsteht.
		l.writeLocked(host.LevelWarning, fmt.Sprintf("Windows-Ereignisprotokoll: %v", err))
		_ = l.events.Close()
		l.events = nil
	}
}

// eventLogLevel meldet, ob eine Stufe in das Windows-Anwendungsprotokoll
// gehört. Nur Fehler sind dort vorgesehen.
func eventLogLevel(level host.Level) bool {
	return level == host.LevelError || level == host.LevelCritical
}

func (l *Logger) formatEvent(ev Event) string {
	service := l.service
	if service == "" {
		service = "vbxd"
	}
	version := strings.TrimSpace(Version)
	if version == "" {
		version = "dev"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "EventID=%d\nEvent=%s\nService=%s\nLevel=%s\nVersion=%s\nMessage=%s",
		ev.ID, ev.Name, service, levelName(ev.Level), version, sanitizeEventText(ev.Message))
	if ev.Level == host.LevelError || ev.Level == host.LevelCritical {
		fmt.Fprintf(&b, "\nCode=%d", ev.ID)
	}
	return b.String()
}

func levelName(level host.Level) string {
	switch level {
	case host.LevelWarning:
		return "Warning"
	case host.LevelError, host.LevelCritical:
		return "Error"
	default:
		return "Information"
	}
}

// sanitizeEventText entfernt Zeilenumbrüche und begrenzt die Länge, damit der
// key=value-Aufbau nicht durch mehrzeilige Fehlertexte zerstört wird.
func sanitizeEventText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.TrimSpace(s)
	const max = 500
	if len(s) > max {
		s = s[:max] + "..."
	}
	return s
}

// EventServiceStartFailed meldet einen fehlgeschlagenen Dienststart. Pro
// fehlgeschlagenem Start entsteht genau ein Eintrag; die Ursache steht in der
// Meldung.
func (l *Logger) EventServiceStartFailed(cause error) {
	l.Event(Event{ID: EventServiceStartFailed, Name: "ServiceStartFailed", Level: host.LevelError,
		Message: fmt.Sprintf("VBX-Dienst '%s' konnte nicht gestartet werden. Ursache: %s", l.serviceName(), errText(cause))})
}

// EventRuntimeFatalError meldet einen schwerwiegenden Laufzeitfehler.
func (l *Logger) EventRuntimeFatalError(cause error) {
	l.Event(Event{ID: EventRuntimeFatalError, Name: "RuntimeFatalError", Level: host.LevelError,
		Message: fmt.Sprintf("VBX-Dienst '%s': schwerwiegender Laufzeitfehler. Ursache: %s", l.serviceName(), errText(cause))})
}

// EventAPIStartFailed meldet einen fehlgeschlagenen API-Start im laufenden
// Betrieb. Beim Dienststart übernimmt EventServiceStartFailed diese Meldung.
func (l *Logger) EventAPIStartFailed(cause error) {
	l.Event(Event{ID: EventAPIStartFailed, Name: "ApiStartFailed", Level: host.LevelError,
		Message: fmt.Sprintf("VBX-Dienst '%s': API-Server konnte nicht gestartet werden. Ursache: %s", l.serviceName(), errText(cause))})
}

// EventAPIKeyLoadFailed meldet einen nicht ladbaren API-Schlüssel.
func (l *Logger) EventAPIKeyLoadFailed(cause error) {
	l.Event(Event{ID: EventAPIKeyLoadFailed, Name: "ApiKeyLoadFailed", Level: host.LevelError,
		Message: fmt.Sprintf("VBX-Dienst '%s': API-Schlüssel konnte nicht geladen werden. Ursache: %s", l.serviceName(), errText(cause))})
}

// EventServiceUnexpectedStop meldet ein unerwartetes Dienstende.
func (l *Logger) EventServiceUnexpectedStop(cause error) {
	l.Event(Event{ID: EventServiceUnexpectedStop, Name: "ServiceUnexpectedStop", Level: host.LevelError,
		Message: fmt.Sprintf("VBX-Dienst '%s' wurde unerwartet beendet. Ursache: %s", l.serviceName(), errText(cause))})
}

// EventServiceStopFailed meldet ein Dienstende mit Fehlern.
func (l *Logger) EventServiceStopFailed(cause error) {
	l.Event(Event{ID: EventServiceStopFailed, Name: "ServiceStopFailed", Level: host.LevelError,
		Message: fmt.Sprintf("VBX-Dienst '%s' wurde mit Fehlern beendet. Ursache: %s", l.serviceName(), errText(cause))})
}

// EventSecurityOperationFailed meldet einen Fehler bei einer
// sicherheitsrelevanten Operation, etwa beim Fehlstartschutz.
func (l *Logger) EventSecurityOperationFailed(cause error) {
	l.Event(Event{ID: EventSecurityOperationFailed, Name: "SecurityOperationFailed", Level: host.LevelError,
		Message: fmt.Sprintf("VBX-Dienst '%s': sicherheitsrelevante Operation fehlgeschlagen. Ursache: %s", l.serviceName(), errText(cause))})
}

func (l *Logger) serviceName() string {
	if l != nil && strings.TrimSpace(l.service) != "" {
		return l.service
	}
	return "vbxd"
}

func errText(err error) string {
	if err == nil {
		return "unbekannter Fehler"
	}
	return sanitizeEventText(err.Error())
}

func (l *Logger) Debugf(format string, args ...any) { l.Logf(host.LevelDebug, format, args...) }
func (l *Logger) Infof(format string, args ...any)  { l.Logf(host.LevelInfo, format, args...) }
func (l *Logger) Warnf(format string, args ...any)  { l.Logf(host.LevelWarning, format, args...) }
func (l *Logger) Errorf(format string, args ...any) { l.Logf(host.LevelError, format, args...) }
func (l *Logger) Criticalf(format string, args ...any) {
	l.Logf(host.LevelCritical, format, args...)
}

// Writer liefert einen io.Writer, der Zeilen als Info protokolliert. VBXD
// leitet die Programmausgabe (Print/Println) dorthin um, weil ein Dienst
// keine Konsole besitzt.
func (l *Logger) Writer() io.Writer {
	return &lineWriter{log: l}
}

// Close schließt Datei und Ereignisprotokoll.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	var first error
	if l.file != nil {
		if err := l.file.Close(); err != nil {
			first = err
		}
		l.file = nil
	}
	if l.events != nil {
		if err := l.events.Close(); err != nil && first == nil {
			first = err
		}
		l.events = nil
	}
	return first
}

// lineWriter puffert bis zum Zeilenende und protokolliert dann eine Zeile.
type lineWriter struct {
	log *Logger
	mu  sync.Mutex
	buf strings.Builder
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		s := w.buf.String()
		idx := strings.IndexByte(s, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimRight(s[:idx], "\r")
		w.buf.Reset()
		w.buf.WriteString(s[idx+1:])
		if strings.TrimSpace(line) != "" {
			w.log.Infof("%s", line)
		}
	}
	return len(p), nil
}

// rotatingFile schreibt in eine Datei und rotiert sie bei Überschreiten der
// Größe. Die Rotation läuft unter dem Mutex des Loggers.
type rotatingFile struct {
	path    string
	maxSize int64
	maxKeep int
	f       *os.File
	size    int64
}

func newRotatingFile(path string, maxSizeMB int, maxSizeBytes int64, maxFiles int) (*rotatingFile, error) {
	if maxSizeBytes <= 0 {
		if maxSizeMB <= 0 {
			maxSizeMB = 10
		}
		maxSizeBytes = int64(maxSizeMB) << 20
	}
	if maxFiles <= 0 {
		maxFiles = 5
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &rotatingFile{
		path:    path,
		maxSize: maxSizeBytes,
		maxKeep: maxFiles,
		f:       f,
		size:    info.Size(),
	}, nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	if r.size+int64(len(p)) > r.maxSize {
		if err := r.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotatingFile) rotate() error {
	if err := r.f.Close(); err != nil {
		return err
	}
	// Älteste Datei entfernen und die übrigen nummerierten Dateien
	// weiterrücken: path.N-1 -> path.N.
	_ = os.Remove(fmt.Sprintf("%s.%d", r.path, r.maxKeep))
	for i := r.maxKeep - 1; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", r.path, i)
		if _, err := os.Stat(old); err == nil {
			_ = os.Rename(old, fmt.Sprintf("%s.%d", r.path, i+1))
		}
	}
	if _, err := os.Stat(r.path); err == nil {
		if err := os.Rename(r.path, r.path+".1"); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	r.f = f
	r.size = 0
	return nil
}

func (r *rotatingFile) Close() error {
	return r.f.Close()
}
