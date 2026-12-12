package vbxapp

import (
	"strings"

	"vbxc/stdlib"
)

// SplitModules zerlegt die #use-Angaben eines Chunks in einzelne,
// kleingeschriebene Modulnamen. Zusammengefasste Angaben wie "web,map" und
// Anführungszeichen werden berücksichtigt.
func SplitModules(groups []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(groups))
	for _, group := range groups {
		for _, module := range strings.Split(group, ",") {
			name := strings.ToLower(strings.Trim(strings.TrimSpace(module), `"'`))
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// MissingModules liefert die #use-Module, die weder zum Kernbestand gehören
// noch im Runtime-Profil enthalten sind. Für sie kann die Laufzeit keine
// Builtins bereitstellen; ohne Plugin-Runtime sind sie ein Fehler.
func MissingModules(modules, provided []string) []string {
	have := make(map[string]bool, len(provided))
	for _, name := range provided {
		have[strings.ToLower(strings.TrimSpace(name))] = true
	}
	var missing []string
	for _, name := range SplitModules(modules) {
		if name == "const" || stdlib.IsStandardModule(name) || have[name] {
			continue
		}
		missing = append(missing, name)
	}
	return missing
}
