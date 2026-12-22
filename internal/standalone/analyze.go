package standalone

import (
	"sort"
	"strings"

	"vbx-core/bytecode"
	"vbx-core/vbxapp"
	"vbx-core/stdlib"
)

// Analysis beschreibt den Namensraumbedarf eines kompilierten Programms.
type Analysis struct {
	// Required sind die optionalen Namensräume, die das Profil enthalten
	// muss. Permanente Namensräume stehen nicht darin.
	Required []string
	// Standard sind permanente Namensräume, die das Programm nutzt. Nur zur
	// Anzeige; sie sind in jedem Profil vorhanden.
	Standard []string
	// Unknown sind #use-Module ohne eingebauten Namensraum. Das sind
	// WASM-Plugins oder Tippfehler; beides kann ein Standalone-Programm
	// nicht enthalten.
	Unknown []string
}

// Analyze ermittelt die benötigten Namensräume.
//
// Zwei Quellen zählen:
//  1. die #use-Angaben des Chunks,
//  2. jedes OpCall-Ziel, das über stdlib.Lookup einem Namensraum zugeordnet
//     werden kann.
//
// Aufrufziele stehen als statische Namensindizes im Chunk (OpCall.A). Es gibt
// keinen dynamischen Aufruf über Zeichenketten, deshalb ist die Auswertung
// vollständig. Ein Name, der zugleich Benutzerfunktion ist, führt höchstens zu
// einem zusätzlich eingebundenen Namensraum – nie zu einem fehlenden.
func Analyze(c *bytecode.Chunk) Analysis {
	known := builtinNamespaces()
	isOptional := func(name string) bool {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || name == "const" || name == "global" {
			return false
		}
		return !stdlib.IsStandardModule(name)
	}

	optional := make(map[string]bool)
	standard := make(map[string]bool)
	unknown := make(map[string]bool)

	for _, name := range vbxapp.SplitModules(c.Modules) {
		switch {
		case name == "const" || name == "global":
			// Konstanten und globale Funktionen gehören zum Kernbestand.
		case stdlib.IsStandardModule(name):
			standard[name] = true
		case known[name]:
			if isOptional(name) {
				optional[name] = true
			}
		default:
			unknown[name] = true
		}
	}

	for _, in := range allInstructions(c) {
		if in.Op != bytecode.OpCall || in.A < 0 || int(in.A) >= len(c.Names) {
			continue
		}
		callName := c.Names[in.A]
		info, ok := stdlib.Lookup(callName)
		if !ok {
			continue
		}
		name := resolveNamespace(callName, info, known)
		if name == "" || name == "const" || name == "global" {
			continue
		}
		if stdlib.IsStandardModule(name) {
			standard[name] = true
			continue
		}
		if known[name] {
			optional[name] = true
		}
	}

	return Analysis{
		Required: sortedKeys(optional),
		Standard: sortedKeys(standard),
		Unknown:  sortedKeys(unknown),
	}
}

// allInstructions liefert den Code des Hauptprogramms und aller Funktionen.
func allInstructions(c *bytecode.Chunk) []bytecode.Instr {
	count := len(c.Code)
	for i := range c.Funcs {
		count += len(c.Funcs[i].Code)
	}
	out := make([]bytecode.Instr, 0, count)
	out = append(out, c.Code...)
	for i := range c.Funcs {
		out = append(out, c.Funcs[i].Code...)
	}
	return out
}

// resolveNamespace bestimmt den Namensraum eines Aufrufs.
//
// Maßgeblich ist der Namenspräfix des Aufrufs ("json.Parse" -> json), wenn er
// ein bekannter Namensraum ist. Die Registry enthält einzelne Einträge, deren
// Module-Feld nicht zum Namen passt (net.Html ist mit Modul "Encode"
// registriert); der Präfix ist dort die verlässlichere Angabe. Ist kein
// Präfix vorhanden, gilt das Module-Feld.
func resolveNamespace(callName string, info stdlib.BuiltinInfo, known map[string]bool) string {
	if dot := strings.IndexByte(callName, '.'); dot > 0 {
		candidate := strings.ToLower(callName[:dot])
		if known[candidate] || stdlib.IsStandardModule(candidate) {
			return candidate
		}
	}
	return strings.ToLower(strings.TrimSpace(info.Module))
}

// builtinNamespaces liefert alle Namensräume, die in dieser VBXC-Version
// registriert sind.
func builtinNamespaces() map[string]bool {
	known := make(map[string]bool)
	for _, info := range stdlib.Builtins() {
		name := strings.ToLower(strings.TrimSpace(info.Module))
		if name != "" {
			known[name] = true
		}
	}
	return known
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
