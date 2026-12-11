//go:build !windows

package main

import (
	"os"
	"syscall"
)

// shutdownSignals liefert die Signale für ein geordnetes Herunterfahren.
// SIGTERM ist für Container und systemd maßgeblich, SIGINT für die Konsole.
func shutdownSignals() []os.Signal {
	return []os.Signal{os.Interrupt, syscall.SIGTERM}
}
