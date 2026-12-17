// Package host verbindet die VBX-Standardbibliothek mit einem Hostprogramm.
//
// Die Runtime VBXD setzt beim Start einen Host. Builtins aus den Modulen
// "timer" und "api" leiten ihre Arbeit an diesen Host weiter, weil sie selbst
// keinen Zugriff auf die VM, den Dienst-Lebenszyklus oder die Konfiguration
// haben. Ohne Host (etwa unter VBXR) liefern diese Funktionen einen
// Fehlerwert, ohne die bestehende Ausführung zu verändern.
package host

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// ParseDailyTime liest eine Uhrzeit im 24-Stunden-Format. Erlaubt sind "06:00"
// und "6:00"; Stunden 0-23, Minuten 0-59. Maßgeblich ist die lokale Systemzeit.
func ParseDailyTime(text string) (hour, minute int, err error) {
	t := strings.TrimSpace(text)
	parts := strings.Split(t, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("Uhrzeit %q: erwartet HH:MM (24-Stunden-Format)", text)
	}
	h := strings.TrimSpace(parts[0])
	m := strings.TrimSpace(parts[1])
	if h == "" || m == "" || len(h) > 2 || len(m) > 2 {
		return 0, 0, fmt.Errorf("Uhrzeit %q: erwartet HH:MM (24-Stunden-Format)", text)
	}
	hour, err = strconv.Atoi(h)
	if err != nil {
		return 0, 0, fmt.Errorf("Uhrzeit %q: erwartet HH:MM (24-Stunden-Format)", text)
	}
	minute, err = strconv.Atoi(m)
	if err != nil {
		return 0, 0, fmt.Errorf("Uhrzeit %q: erwartet HH:MM (24-Stunden-Format)", text)
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("Uhrzeit %q: außerhalb des gültigen Bereichs (00:00 bis 23:59)", text)
	}
	return hour, minute, nil
}

// FormatDailyTime liefert die Uhrzeit im Format HH:MM.
func FormatDailyTime(hour, minute int) string {
	return fmt.Sprintf("%02d:%02d", hour, minute)
}

// Level sind die Schweregrade der Protokollierung.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarning
	LevelError
	LevelCritical
)

func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarning:
		return "WARN"
	case LevelError:
		return "ERROR"
	case LevelCritical:
		return "CRITICAL"
	default:
		return "INFO"
	}
}

// Logger ist die Protokollschnittstelle des Hosts.
type Logger interface {
	Logf(level Level, format string, args ...any)
}

// APIRequest ist eine eingehende HTTP-Anfrage in hostneutraler Form.
type APIRequest struct {
	Method     string
	Path       string
	Query      string
	RemoteAddr string
	Headers    map[string]string
	Body       string
	Params     map[string]string
}

// APIResponse ist eine HTTP-Antwort in hostneutraler Form.
type APIResponse struct {
	Status  int
	Headers map[string]string
	Body    string
}

// Host ist die Laufzeitumgebung für Dienstfunktionen.
type Host interface {
	Logger() Logger

	// Timer
	TimerStart(name string, interval time.Duration, oneShot bool) error
	// TimerStartDaily startet einen Timer, der täglich zur angegebenen lokalen
	// Uhrzeit ausgelöst wird.
	TimerStartDaily(name string, hour, minute int) error
	// TimerDaily liefert die Uhrzeit eines täglichen Timers.
	TimerDaily(name string) (hour, minute int, err error)
	TimerStop(name string) error
	TimerStopAll() error
	TimerRestart(name string) error
	TimerSetInterval(name string, interval time.Duration) error
	TimerSetEnabled(name string, enabled bool) error
	TimerExists(name string) bool
	TimerEnabled(name string) (bool, error)
	TimerInterval(name string) (time.Duration, error)

	// HTTP-API
	APIStart() error
	APIStop() error
	// APIRoute registriert eine Route. requireAuth erzwingt auch für
	// lesende Methoden (GET/HEAD) einen gültigen Token.
	APIRoute(method, path, handler string, requireAuth bool) error
	// SetAPIResponse merkt eine Antwort für den laufenden API-Aufruf vor.
	// Sie wird verwendet, wenn die Handler-Prozedur keine Antwort liefert
	// (Sub statt Function) und stattdessen ApiResponse aufruft.
	SetAPIResponse(resp APIResponse)

	// ServiceControlAllowed prüft die konfigurierte Dienststeuerung. action
	// ist "start", "stop" oder "restart". Die Prüfung gilt auch für direkte
	// Aufrufe aus der VBB, damit die HTTP-Berechtigungen nicht umgangen
	// werden können.
	ServiceControlAllowed(action, name string) error
	// LogServiceControlError protokolliert einen Fehler bei der Ausführung
	// einer zuvor freigegebenen Dienstaktion.
	LogServiceControlError(action, name string, err error)
}

// Der Host ist prozessweit eindeutig. VBXD betreibt genau eine Runtime pro
// Prozess; dadurch gehören Timer- und API-Aufrufe immer zu genau einem Dienst.
// Mehrere Runtimes im selben Prozess teilen sich diesen Host und bilden keinen
// regulären Dienstbetrieb ab.
var current atomic.Value // speichert holder

type holder struct{ h Host }

// Set legt den aktiven Host fest. nil entfernt ihn.
func Set(h Host) {
	current.Store(holder{h: h})
}

// Get liefert den aktiven Host oder nil.
func Get() Host {
	v, _ := current.Load().(holder)
	return v.h
}

// Logf schreibt über den aktiven Host; ohne Host passiert nichts.
func Logf(level Level, format string, args ...any) {
	if h := Get(); h != nil {
		if l := h.Logger(); l != nil {
			l.Logf(level, format, args...)
		}
	}
}

// TimerProcName ist die Namenskonvention für Timer-Rückrufe: Ein Timer mit
// dem Namen "pruefen" ruft bevorzugt die Prozedur OnTimer_pruefen auf. Fehlt
// sie, ruft die Runtime OnTimer mit dem Timernamen als Argument auf.
func TimerProcName(timer string) string { return "OnTimer_" + timer }
