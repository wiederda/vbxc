package main

import (
	"strings"
	"testing"
)

// Die Vollvariante muss alle bestehenden Befehle und die schlanken Varianten
// in der Hilfe nennen.
func TestHelpMentionsCommandsAndVariants(t *testing.T) {
	h := help()
	for _, want := range []string{
		"service install",
		"service uninstall",
		"service eventlog",
		"service run",
		"apikey approve",
		"apikey status",
		"vbxd-service",
		"vbxd-api",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("Hilfe enthält %q nicht", want)
		}
	}
}
