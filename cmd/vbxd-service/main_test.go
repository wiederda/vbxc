package main

import (
	"strings"
	"testing"
)

func TestHelpMentionsServiceCommands(t *testing.T) {
	h := help()
	for _, want := range []string{"service install", "service uninstall", "service eventlog", "service run", "apikey approve"} {
		if !strings.Contains(h, want) {
			t.Errorf("Hilfe enthält %q nicht", want)
		}
	}
	if !strings.Contains(h, "keine HTTP-API") {
		t.Error("Hilfe muss auf die fehlende HTTP-API hinweisen")
	}
}
