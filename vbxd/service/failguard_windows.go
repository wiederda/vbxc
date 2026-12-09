//go:build windows

package service

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	failGuardThreshold = 5
	failedStartsValue  = "FailedStarts"
)

// failGuardLogger ist die minimale Protokollschnittstelle des Schutzmechanismus.
type failGuardLogger interface {
	Infof(string, ...any)
	Warnf(string, ...any)
	Errorf(string, ...any)
	Criticalf(string, ...any)
	EventSecurityOperationFailed(error)
}

func failGuardKey(name string) (registry.Key, error) {
	path := `Software\VBX\Services\` + name
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.QUERY_VALUE|registry.SET_VALUE)
	return key, err
}

func readFailedStarts(key registry.Key) int {
	n, _, err := key.GetIntegerValue(failedStartsValue)
	if err != nil {
		return 0
	}
	return int(n)
}

// markStartSuccess setzt den Fehlstartzähler nach einem erfolgreichen
// Dienststart zurück.
func markStartSuccess(name string, log failGuardLogger) {
	key, err := failGuardKey(name)
	if err != nil {
		if log != nil {
			log.Warnf("Fehlstartzähler konnte nicht geöffnet werden: %v", err)
		}
		return
	}
	defer key.Close()
	if err := key.SetDWordValue(failedStartsValue, 0); err != nil && log != nil {
		log.Warnf("Fehlstartzähler konnte nicht zurückgesetzt werden: %v", err)
	}
}

// markStartFailure zählt einen erfolglosen Start und greift nach fünf
// aufeinanderfolgenden Fehlstarts in die Windows-Dienstkonfiguration ein.
func markStartFailure(name string, log failGuardLogger) {
	key, err := failGuardKey(name)
	if err != nil {
		if log != nil {
			log.Warnf("Fehlstartzähler konnte nicht geöffnet werden: %v", err)
		}
		return
	}
	defer key.Close()

	// Der Mechanismus gilt nur für den Starttyp Automatisch. Bei einem
	// manuellen oder deaktivierten Dienst wird der Zähler zurückgesetzt,
	// damit ein späteres Zurücksetzen auf Automatisch wieder mit fünf
	// Versuchen beginnt.
	if startType, typeErr := currentStartType(name); typeErr == nil && startType != windows.SERVICE_AUTO_START {
		_ = key.SetDWordValue(failedStartsValue, 0)
		if log != nil {
			log.Infof("Fehlstartschutz: Dienst '%s' ist nicht auf Automatisch gesetzt; Zähler zurückgesetzt.", name)
		}
		return
	}

	n := readFailedStarts(key) + 1
	if err := key.SetDWordValue(failedStartsValue, uint32(n)); err != nil {
		if log != nil {
			log.Warnf("Fehlstartzähler konnte nicht geschrieben werden: %v", err)
		}
		return
	}
	if n < failGuardThreshold {
		if log != nil {
			log.Warnf("Dienststart fehlgeschlagen (%d von %d aufeinanderfolgenden Fehlstarts).", n, failGuardThreshold)
		}
		return
	}

	startType, err := currentStartType(name)
	if err != nil {
		if log != nil {
			log.Errorf("Starttyp des Dienstes konnte nicht geprüft werden: %v", err)
			log.EventSecurityOperationFailed(err)
		}
		return
	}
	if startType != windows.SERVICE_AUTO_START {
		if log != nil {
			log.Infof("Fehlstartschutz greift nicht: Dienst '%s' ist nicht auf Automatisch gesetzt.", name)
		}
		return
	}
	if err := setStartType(name, windows.SERVICE_DEMAND_START); err != nil {
		if log != nil {
			log.Criticalf(
				"Dienst '%s' konnte nach %d Fehlstarts nicht auf Manuell gesetzt werden: %v. Ein Administrator muss den Starttyp in der Windows-Dienstverwaltung ändern.",
				name, n, err,
			)
			log.EventSecurityOperationFailed(err)
		}
		return
	}
	if log != nil {
		log.Criticalf(
			"Dienst '%s' wurde nach %d aufeinanderfolgenden Fehlstarts von Automatisch auf Manuell gesetzt und bleibt gestoppt. Ein Administrator muss den Starttyp ausdrücklich wieder auf Automatisch setzen.",
			name, n,
		)
	}
	// Nach dem Eingriff beginnt ein späteres Zurücksetzen auf Automatisch
	// wieder mit einem frischen Zähler.
	_ = key.SetDWordValue(failedStartsValue, 0)
}

func serviceHandle(name string, access uint32) (windows.Handle, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, err
	}
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		windows.CloseServiceHandle(scm)
		return 0, err
	}
	h, err := windows.OpenService(scm, ptr, access)
	windows.CloseServiceHandle(scm)
	if err != nil {
		return 0, err
	}
	return h, nil
}

func currentStartType(name string) (uint32, error) {
	h, err := serviceHandle(name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return 0, err
	}
	defer windows.CloseServiceHandle(h)
	var needed uint32
	err = windows.QueryServiceConfig(h, nil, 0, &needed)
	if err != nil && !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
		return 0, err
	}
	if needed == 0 {
		return 0, errors.New("Dienstkonfiguration ist leer")
	}
	buf := make([]byte, needed)
	qsc := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
	if err := windows.QueryServiceConfig(h, qsc, needed, &needed); err != nil {
		return 0, err
	}
	return qsc.StartType, nil
}

func setStartType(name string, startType uint32) error {
	h, err := serviceHandle(name, windows.SERVICE_CHANGE_CONFIG)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(h)
	return windows.ChangeServiceConfig(
		h,
		windows.SERVICE_NO_CHANGE,
		startType,
		windows.SERVICE_NO_CHANGE,
		nil, nil, nil, nil, nil, nil, nil,
	)
}

// FailGuard prüft den Fehlstartzähler und wendet den Schutzmechanismus an.
// Die Funktion ist für die getrennte, privilegierte Verwaltung gedacht.
func FailGuard(name string) (string, error) {
	key, err := failGuardKey(name)
	if err != nil {
		return "", err
	}
	defer key.Close()
	n := readFailedStarts(key)
	if n < failGuardThreshold {
		return fmt.Sprintf("Dienst '%s': %d von %d Fehlstarts erreicht; keine Änderung.", name, n, failGuardThreshold), nil
	}
	startType, err := currentStartType(name)
	if err != nil {
		return "", err
	}
	if startType != windows.SERVICE_AUTO_START {
		return fmt.Sprintf("Dienst '%s': Starttyp ist bereits nicht mehr Automatisch.", name), nil
	}
	if err := setStartType(name, windows.SERVICE_DEMAND_START); err != nil {
		return "", fmt.Errorf("Starttyp ändern: %w", err)
	}
	return strings.TrimSpace(fmt.Sprintf("Dienst '%s' wurde auf Manuell gesetzt.", name)), nil
}
