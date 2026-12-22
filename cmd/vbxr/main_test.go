package main

import (
	"strings"
	"testing"

	"vbx-core/bytecode"
)

func TestCheckRuntimeModules(t *testing.T) {
	chunk := &bytecode.Chunk{Modules: []string{"web,map", "API"}}
	err := checkRuntimeModules(chunk)
	if err == nil || !strings.Contains(err.Error(), "api") {
		t.Fatalf("api-Modul wurde nicht abgelehnt: %v", err)
	}

	allowed := &bytecode.Chunk{Modules: []string{"web,map", "json"}}
	if err := checkRuntimeModules(allowed); err != nil {
		t.Fatalf("erlaubte Module wurden abgelehnt: %v", err)
	}
}
