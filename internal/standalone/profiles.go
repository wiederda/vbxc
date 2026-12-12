// Package standalone stellt eigenständig ausführbare VBX-Programme her, ohne
// dass dafür eine Go-Toolchain nötig ist.
//
// Grundlage sind mehrere Runtime-Profile. Ein Profil ist ein bei der
// VBXC-Erstellung mit Go gebautes Laufzeitprogramm, das nur eine feste Gruppe
// von Namensräumen enthält (siehe Profiles). Der Standalone-Build wählt das
// kleinste Profil, das alle vom Programm benötigten Namensräume abdeckt, und
// bettet den Maschinencode in dieses Profil ein (Package vbxapp).
//
// Damit ist die Laufzeit tatsächlich reduziert – aber nicht auf einzelne
// Funktionen genau: Ein Profil enthält alle Namensräume seiner Gruppe. Feiner
// wäre nur ein Linker-Schritt, der zur Build-Zeit des Programms nicht zur
// Verfügung steht.
package standalone

import (
	"io/fs"
	"math"
	"sort"
	"strings"
)

// Profile beschreibt eine baubare Runtime-Variante.
type Profile struct {
	// Name ist der Dateiname des Profils und erscheint im Manifest.
	Name string
	// Description ist der Hilfetext für vbxc.
	Description string
	// Namespaces sind die optionalen Namensräume, die das Profil enthält.
	// Permanente Namensräume (global, math, app, array, date, file, folder)
	// sind in jedem Profil enthalten und stehen hier nicht.
	Namespaces []string
	// Tags sind die Go-Build-Tags für den Profilbau. Das Tag vbx_trim wird
	// immer zusätzlich gesetzt.
	Tags []string
}

// coreNamespaces sind die leichten Namensräume, die jedes Profil enthält.
// Sie kosten zusammen rund ein Megabyte und decken Text-, Daten- und
// Einstellungsaufgaben ab.
var coreNamespaces = []string{
	"convert", "crypt", "debug", "env", "json", "map", "string", "template",
}

// alle optionalen Namensräume außer api und timer. Beide gehören zu VBXD und
// werden beim Standalone-Build abgelehnt. Das Modul web gehört zu VBXW und
// steht in keinem Runtime-Profil zur Verfügung.
var allNamespaces = []string{
	"7z", "acme", "ad", "cert", "computer", "convert", "crypt", "db", "debug",
	"env", "export", "geo", "git", "json", "keystore", "kuma", "makemkv",
	"map", "net", "password", "picture", "proc", "reg", "service", "sftp",
	"smtp", "ssh", "string", "template", "websocket", "win",
}

func concat(groups ...[]string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, group := range groups {
		for _, name := range group {
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func tagsFor(namespaces []string) []string {
	tags := make([]string, 0, len(namespaces))
	for _, name := range namespaces {
		tags = append(tags, "vbxns_"+name)
	}
	return tags
}

// Profiles liefert die verfügbaren Profile in der Reihenfolge aufsteigender
// erwarteter Größe. Der Standalone-Build prüft zusätzlich die tatsächliche
// Dateigröße.
func Profiles() []Profile {
	core := coreNamespaces
	netNames := concat(core, []string{
		"acme", "cert", "geo", "keystore", "kuma", "net", "password", "smtp", "websocket",
	})
	dbNames := concat(core, []string{"db"})
	fullNames := allNamespaces

	return []Profile{
		{
			Name:        "core",
			Description: "Kernbestand: permanente Namensräume plus Text, JSON, Map, Konvertierung, Umgebung, Template und Debug",
			Namespaces:  core,
			Tags:        tagsFor(core),
		},
		{
			Name:        "net",
			Description: "Kernbestand plus Netzwerk, HTTP, Websocket und Zertifikate",
			Namespaces:  netNames,
			Tags:        tagsFor(netNames),
		},
		{
			Name:        "db",
			Description: "Kernbestand plus Datenbanken (SQLite, MSSQL, PostgreSQL)",
			Namespaces:  dbNames,
			Tags:        tagsFor(dbNames),
		},
		{
			Name:        "full",
			Description: "alle Namensräume außer den VBXD-Modulen api und timer",
			Namespaces:  fullNames,
			Tags:        tagsFor(fullNames),
		},
	}
}

// ProfileByName liefert ein Profil über seinen Namen.
func ProfileByName(name string) (Profile, bool) {
	for _, p := range Profiles() {
		if p.Name == name {
			return p, true
		}
	}
	return Profile{}, false
}

// contains meldet, ob das Profil alle gewünschten Namensräume enthält.
func (p Profile) contains(names []string) bool {
	have := make(map[string]bool, len(p.Namespaces))
	for _, name := range p.Namespaces {
		have[name] = true
	}
	for _, name := range names {
		if !have[name] {
			return false
		}
	}
	return true
}

// Select wählt das kleinste Profil, das alle required-Namensräume abdeckt.
// sizes liefert die tatsächlichen Dateigrößen der Profile; fehlt ein Eintrag,
// wird die Reihenfolge aus Profiles verwendet.
func Select(required []string, sizes map[string]int64) (Profile, error) {
	candidates := make([]Profile, 0, len(Profiles()))
	for _, p := range Profiles() {
		if p.contains(required) {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		return Profile{}, &UnsupportedError{Namespaces: required}
	}
	// Das kleinste tatsächlich vorhandene Profil gewinnt. Fehlt eine
	// Größenangabe, wird das Profil hinten einsortiert; die Reihenfolge aus
	// Profiles bleibt bei Gleichstand erhalten.
	sizeKey := func(p Profile) int64 {
		if size, ok := sizes[p.Name]; ok && size > 0 {
			return size
		}
		return math.MaxInt64
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return sizeKey(candidates[i]) < sizeKey(candidates[j])
	})
	return candidates[0], nil
}

// UnsupportedError meldet Namensräume, für die kein Profil existiert.
type UnsupportedError struct {
	Namespaces []string
}

func (e *UnsupportedError) Error() string {
	var available []string
	for _, p := range Profiles() {
		available = append(available, p.Name)
	}
	return "kein Runtime-Profil enthält alle benötigten Namensräume (" +
		strings.Join(e.Namespaces, ", ") + "); verfügbare Profile: " +
		strings.Join(available, ", ")
}

// ProfileBinaryPath ist der Pfad eines Profils im eingebetteten Dateisystem.
// Die Profile liegen gzip-komprimiert vor, damit VBXC nicht die ungekürzte
// Summe aller Runtime-Varianten enthält.
func ProfileBinaryPath(target, name string) string {
	return "profiles/" + target + "_amd64/" + name + ".gz"
}

// ProfileSize liest die Größe eines eingebetteten Profils.
func ProfileSize(fsys fs.FS, target string) (map[string]int64, error) {
	sizes := make(map[string]int64)
	for _, p := range Profiles() {
		st, err := fs.Stat(fsys, ProfileBinaryPath(target, p.Name))
		if err != nil {
			continue
		}
		sizes[p.Name] = st.Size()
	}
	return sizes, nil
}
