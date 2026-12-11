//go:build windows

package main

import "os"

// shutdownSignals liefert die Signale für ein geordnetes Herunterfahren.
// Windows kennt kein SIGTERM im POSIX-Sinn; der Vordergrundprozess wird über
// Strg+C beendet.
func shutdownSignals() []os.Signal {
	return []os.Signal{os.Interrupt}
}
