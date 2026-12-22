// vbxc: Compiler und Entwicklungs-CLI.
//
//	vbxc datei.vb                       Skript direkt ausführen
//	                                    (nur VBXR-kompatible Programme)
//	vbxc build windows|linux datei.vb [-o datei.vbb] [-service|-interactive]
//	                                    Maschinencode-Datei schreiben; der
//	                                    Modus wird aus OnStart/OnStop erkannt.
//	                                    Dienstprogramme werden automatisch mit
//	                                    ML-DSA-65 signiert.
//	vbxc keygen                         Signieridentität (ML-DSA-65) in
//	                                    VBX_SIGN_DIR oder ~/.sign erzeugen
//	vbxc build windows|linux datei.vb --standalone [-o programm]
//	                                    eigenständig ausführbares Programm
//	                                    (Runtime eingebettet, kein vbxr nötig)
//	vbxc dis    datei.vb|datei.vbb      Datei lesbar ausgeben
//	vbxc ast    datei.vb                AST mit Zeilennummern
//	vbxc tokens datei.vb                Tokens mit Zeilennummern
//
// Ohne Befehl läuft die Datei direkt – es wird nichts auf die Festplatte
// geschrieben. Eine Maschinencode-Datei entsteht nur mit "build".
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"vbx-core/ast"
	"vbx-core/bytecode"
	"vbx-core/compiler"
	"vbx-core/evaluator"
	"vbxc/internal/standalone"
	"vbx-core/jit"
	"vbx-core/lexer"
	"vbx-core/parser"
	"vbx-core/plugin"
	"vbx-core/stdlib"
	"vbx-core/vbbsign"
)

// Version wird beim Build per -ldflags "-X main.Version=..." gesetzt.
var Version = "dev"

// blankDirectives ist nur ein Platzhalter für die Entwicklung: Zeilen, die
// mit '#' beginnen (#use, #requires), werden geleert, damit der Lexer nicht
// stolpert und die Zeilennummern erhalten bleiben. Der echte Ersatz ist
// ExtractUse aus dem Interpreter.
func blankDirectives(lines []string) ([]string, []string) {
	var modules []string
	out := make([]string, len(lines))
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "#") {
			if rest, ok := strings.CutPrefix(strings.ToLower(t), "#use"); ok {
				for _, module := range strings.Split(rest, ",") {
					module = strings.Trim(strings.TrimSpace(module), `"'`)
					if module != "" {
						modules = append(modules, module)
					}
				}
			}
			continue // Zeile bleibt leer
		}
		out[i] = l
	}
	return out, modules
}

func die(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func usage() {
	fmt.Fprintln(os.Stderr, `Aufruf:
  vbxc <datei.vb>                                  Skript direkt ausführen
                                                   (nur VBXR-kompatible Programme)
  vbxc build  windows|linux <datei.vb> [-o <datei.vbb>] [-service|-interactive]
                                      erzeugt eine Maschinencode-Datei (.vbb);
                                      OnStart + OnStop kennzeichnen automatisch ein
                                      Dienstprogramm, sonst interaktiv. Dienst-
                                      programme werden automatisch signiert
                                      (<datei.vbb>.sig, vbxc keygen)
  vbxc keygen
                                      erzeugt die Signieridentität (id_sig,
                                      id_sig.pub) in VBX_SIGN_DIR oder ~/.sign
  vbxc build  windows|linux <datei.vb> --standalone [-o <programm>]
                                      erzeugt eine eigenständige ausführbare Datei
                                      mit eingebetteter Runtime (keine .vbb, kein vbxr)
  vbxc -dryrun <datei.vb>             Skript prüfen, ohne es auszuführen
  vbxc -modules=<modul> -h            Hilfe zu einem Modul anzeigen
  vbxc -const -h                      Verfügbare Konstanten anzeigen
  vbxc -shell -h                      Shell-Shortcuts anzeigen
  vbxc dis    <datei.vb | datei`+bytecode.Extension+`>
  vbxc ast    <datei.vb>
  vbxc tokens <datei.vb>
  vbxc help [namespace]             Hilfe und Built-ins anzeigen
  vbxc -h [namespace]               Hilfe und Built-ins anzeigen
  vbxc -v                           Version anzeigen

Dienstprogramme (OnStart/OnStop) und Programme mit dem Modul 'api' gehören zu
VBXD und werden von vbxc nicht direkt ausgeführt.`)
	os.Exit(2)
}

func printHelp(filter string, showConstants bool) {
	const (
		bold    = "\033[1m"
		green   = "\033[32m"
		cyan    = "\033[36m"
		magenta = "\033[1;35m"
		white   = "\033[37m"
		reset   = "\033[0m"
	)
	builtins := stdlib.Builtins()
	filter = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(filter)), "-")
	if showConstants || filter == "const" {
		printConstantsHelp(builtins)
		return
	}

	counts := make(map[string]int)
	for _, info := range builtins {
		module := strings.ToLower(info.Module)
		if module == "" {
			module = "global"
		}
		counts[module]++
	}
	standard := map[string]bool{"app": true, "array": true, "date": true, "file": true, "folder": true, "global": true, "math": true}
	if filter == "" {
		standardCount, additionalCount := 0, 0
		for name, count := range counts {
			if standard[name] {
				standardCount += count
			} else {
				additionalCount += count
			}
		}
		fmt.Printf("Version: %s%s%s | Funktionen: %sStandard %d%s / %sWeitere %d%s / %sGesamt %d%s\n",
			bold, Version, reset, green, standardCount, reset, cyan, additionalCount, reset, magenta, len(builtins), reset)
		fmt.Println("\n" + bold + "Kurz-Übersicht:" + reset)
		fmt.Println("  vbxc <quelle.vb>                  Skript direkt ausführen (nur VBXR-kompatibel)")
		fmt.Println("  vbxc build windows <quelle.vb> [-o <ziel.vbb>] [-service|-interactive]  Maschinencode für Windows erzeugen")
		fmt.Println("  vbxc build linux <quelle.vb> [-o <ziel.vbb>] [-service|-interactive]    Maschinencode für Linux erzeugen")
		fmt.Println("  Dienstprogramme werden automatisch signiert (.vbb.sig); interaktive Programme nicht.")
		fmt.Println("  vbxc keygen                                                            Signieridentität erzeugen (ML-DSA-65)")
		fmt.Println("  vbxc build windows|linux <quelle.vb> --standalone [-o <programm>]       eigenständige EXE erzeugen")
		fmt.Println("  OnStart + OnStop kennzeichnen automatisch ein Dienstprogramm (VBXD).")
		fmt.Println("  vbxc -dryrun <quelle.vb>          Skript prüfen, ohne es auszuführen")
		fmt.Println("  vbxc -shell -h                    Shell-Shortcuts anzeigen")
		fmt.Println("  vbxc -h                           Diese Übersicht")
		fmt.Println("  vbxc -modules=<modul> -h          Hilfe zu einem Modul anzeigen")
		fmt.Println("  vbxc -const -h                    Verfügbare Konstanten")
		fmt.Println("  vbxc -v                           Versionsnummer")
		fmt.Println("\nInclude-Suche: VBX_INCLUDE_PATH ergänzt lokale Quellordner für Includes.")
		fmt.Println("Unter Windows mehrere Ordner mit Semikolon trennen.")
		fmt.Println("\n" + bold + "Module/Funktionsgruppen (Standard):" + reset)
		for _, name := range []string{"app", "array", "date", "file", "folder", "global", "math"} {
			if count := counts[name]; count > 0 {
				fmt.Printf("  %s%-12s%s (%s%2d Funktionen%s)\n", green, name, reset, white, count, reset)
			}
		}
		fmt.Println("\n" + bold + "Weitere Module:" + reset)
		modules := make([]string, 0, len(counts))
		for name := range counts {
			if !standard[name] {
				modules = append(modules, name)
			}
		}
		sort.Strings(modules)
		for _, name := range modules {
			fmt.Printf("  %s%-12s%s (%s%2d Funktionen%s)\n", cyan, name, reset, white, counts[name], reset)
		}
		//fmt.Println("\nDetails: vbxc help <modul>  |  vbxc -modules=<modul> -h")
		return
	}

	names := make([]string, 0)
	for name, info := range builtins {
		module := strings.ToLower(info.Module)
		lowName := strings.ToLower(name)
		match := module == filter || lowName == filter || strings.HasPrefix(lowName, filter+".")
		if filter == "global" {
			match = module == "global" || module == ""
		}
		if match {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		if filter != "" {
			fmt.Fprintf(os.Stderr, "Keine Funktionen für %q gefunden.\n", filter)
		}
		return
	}
	fmt.Printf("%sAktivierter Filter: %s%s\n", bold, cyan, filter+reset)
	for _, name := range names {
		info := builtins[name]
		params := ""
		if info.Params != "" {
			params = "(" + info.Params + ")"
		}
		deprecated := ""
		if info.Deprecated != "" {
			deprecated = "[veraltet: " + info.Deprecated + "] "
		}
		fmt.Printf("  %s%-34s%s %s%s\n", green, name+params, reset, deprecated, info.Beschreibung)
	}
}

func printConstantsHelp(builtins map[string]stdlib.BuiltinInfo) {
	const (
		bold  = "\033[1m"
		green = "\033[32m"
		reset = "\033[0m"
	)
	groups := map[string][]string{}
	for name, info := range builtins {
		if strings.EqualFold(info.Module, "const") {
			category := info.Category
			if category == "" {
				category = "Other"
			}
			groups[category] = append(groups[category], name)
		}
	}
	categoryLabels := map[string]string{
		"Color":      "Textfarben",
		"Background": "Hintergrundfarben",
		"Style":      "Textstil und Zurücksetzen",
		"Logic":      "Logik und Leerwerte",
		"System":     "Zeichen und Zeilenumbrüche",
		"Other":      "Weitere Konstanten",
	}
	categoryOrder := []string{"Color", "Background", "Style", "Logic", "System", "Other"}
	var additionalCategories []string
	for category := range groups {
		if _, known := categoryLabels[category]; !known {
			additionalCategories = append(additionalCategories, category)
		}
	}
	sort.Strings(additionalCategories)
	categoryOrder = append(categoryOrder, additionalCategories...)
	fmt.Printf("\n%sVerfügbare Konstanten%s\n", bold, reset)
	for _, category := range categoryOrder {
		names := groups[category]
		if len(names) == 0 {
			continue
		}
		sort.Strings(names)
		label := categoryLabels[category]
		if label == "" {
			label = category
		}
		fmt.Printf("\n%s%s%s\n", bold, label, reset)
		for _, name := range names {
			fmt.Printf("  %s%-24s%s %s\n", green, name+"()", reset, builtins[name].Beschreibung)
		}
	}
}

func readSource(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		die(err)
	}
	return strings.TrimPrefix(string(data), "\uFEFF")
}

// checkSourceFile stellt sicher, dass VBXC ausschließlich .vb-Quelldateien
// verarbeitet. .vbb-Dateien sind kompilierte Programme; sie werden von VBXR
// beziehungsweise VBXD ausgeführt.
func checkSourceFile(path string) error {
	ext := filepath.Ext(path)
	if strings.EqualFold(ext, ".vb") {
		return nil
	}
	if strings.EqualFold(ext, bytecode.Extension) {
		return fmt.Errorf("%s: .vbb-Dateien werden von vbxc nicht ausgeführt, sondern mit vbxr gestartet", path)
	}
	return fmt.Errorf("%s: vbxc verarbeitet ausschließlich .vb-Quelldateien", path)
}

func parseOptions(path string, modules *[]string) parser.Options {
	return parser.Options{
		File:           filepath.Base(path),
		BaseDir:        filepath.Dir(path),
		StrictIncludes: true,
		ExtractUse:     blankDirectives,
		OnModules:      func(m []string) { *modules = append(*modules, m...) },
	}
}

// checkDirectRun prüft, ob eine Quelldatei direkt unter VBXR ausgeführt werden
// darf. Dienstprogramme (OnStart/OnStop) und Programme mit dem VBXD-Modul
// "api" werden abgelehnt. Syntaxfehler bleiben hier ungemeldet; sie erscheinen
// bei der Ausführung im gewohnten Format.
func checkDirectRun(path string) error {
	var modules []string
	stmts, err := parser.ParseSource(readSource(path), parseOptions(path, &modules))
	if err != nil {
		return nil
	}
	if usesModule(modules, "api") {
		return fmt.Errorf("%s: das Modul 'api' gehört zu VBXD; direkt ausführen lassen sich nur VBXR-kompatible Programme", path)
	}
	if usesModule(modules, "timer") {
		return fmt.Errorf("%s: das Modul 'timer' gehört zu VBXD; direkt ausführen lassen sich nur VBXR-kompatible Programme; es muss im Dienstprogramm (Service-Modus) mit OnStart/OnStop definiert sein.", path)
	}
	if start, stop := lifecycleProcs(stmts); start || stop {
		return fmt.Errorf("%s: OnStart/OnStop kennzeichnen ein Dienstprogramm; bitte mit VBXD testen statt direkt auszuführen", path)
	}
	return nil
}

// usesModule prüft die gesammelten #use-Angaben, auch zusammengefasste wie
// "web,api".
func usesModule(modules []string, want string) bool {
	for _, group := range modules {
		for _, module := range strings.Split(group, ",") {
			if strings.EqualFold(strings.Trim(strings.TrimSpace(module), `"'`), want) {
				return true
			}
		}
	}
	return false
}

// lifecycleProcs meldet, ob OnStart oder OnStop definiert ist. Includes bindet
// der Parser als MultiStmtNode ein; sie werden deshalb mit durchsucht.
func lifecycleProcs(stmts []ast.Stmt) (start, stop bool) {
	for _, stmt := range stmts {
		switch node := stmt.(type) {
		case *ast.SubNode:
			start = start || node.Name == "OnStart"
			stop = stop || node.Name == "OnStop"
		case *ast.FuncNode:
			start = start || node.Name == "OnStart"
			stop = stop || node.Name == "OnStop"
		case *ast.MultiStmtNode:
			s, e := lifecycleProcs(node.Stmts)
			start = start || s
			stop = stop || e
		}
	}
	return start, stop
}

func parseFile(path string) []ast.Stmt {
	if err := checkSourceFile(path); err != nil {
		die(err)
	}
	var modules []string
	stmts, err := parser.ParseSource(readSource(path), parseOptions(path, &modules))
	if err != nil {
		die(err)
	}
	return stmts
}

func compileFile(path string) *bytecode.Chunk {
	chunk, _ := compileFileWithStmts(path)
	return chunk
}

// compileFileWithStmts liefert zusätzlich den AST. Der Service-Build prüft
// daran die Timer-Regeln, bevor eine VBB-Datei angelegt wird.
func compileFileWithStmts(path string) (*bytecode.Chunk, []ast.Stmt) {
	if err := checkSourceFile(path); err != nil {
		die(err)
	}
	var modules []string
	stmts, err := parser.ParseSource(readSource(path), parseOptions(path, &modules))
	if err != nil {
		die(err)
	}
	chunk, err := compiler.Compile(filepath.Base(path), stmts)
	if err != nil {
		die(err)
	}
	chunk.Modules = modules
	return chunk, stmts
}

// loadRunChunk liest eine .vbb-Datei (Bytecode oder Maschinencode).
// Maschinencode-Dateien liefern ein lauffähiges JIT-Programm mit.
func loadRunChunk(path string) (*bytecode.Chunk, *jit.Program) {
	f, err := os.Open(path)
	if err != nil {
		die(err)
	}
	defer f.Close()
	c, prog, err := jit.LoadRunFile(f)
	if err != nil {
		die(fmt.Errorf("%s: %w", path, err))
	}
	return c, prog
}

// loadChunk liest eine .vbb-Datei (Bytecode oder Maschinencode) oder
// kompiliert Quelltext. Maschinencode-Dateien liefern ein lauffähiges
// JIT-Programm mit.
func loadChunk(path string) (*bytecode.Chunk, *jit.Program) {
	if strings.EqualFold(filepath.Ext(path), bytecode.Extension) {
		return loadRunChunk(path)
	}
	return compileFile(path), nil
}

// runtimeModeDuringBuild bestimmt den Laufzeitmodus einer .vbb.
//
// Ohne ausdrückliche Angabe gilt ein Programm, das OnStart und OnStop
// definiert, automatisch als Dienstprogramm. Das entspricht der Pflicht von
// VBXD: Dienstprogramme müssen beide Prozeduren besitzen, interaktive
// Programme definieren sie normalerweise nicht. Ein einzelnes OnStart oder
// OnStop ist mehrdeutig und wird als Fehler gemeldet, damit ein Dienst nicht
// versehentlich als interaktives Programm gebaut wird.
func runtimeModeDuringBuild(chunk *bytecode.Chunk, forceService, forceInteractive bool) (string, error) {
	if forceService && forceInteractive {
		return "", fmt.Errorf("-service und -interactive dürfen nicht gemeinsam angegeben werden")
	}
	hasStart := chunk.HasProc("OnStart")
	hasStop := chunk.HasProc("OnStop")

	if forceService {
		if !hasStart || !hasStop {
			return "", fmt.Errorf("Dienstprogramm: OnStart und OnStop müssen beide definiert sein (OnStart=%t, OnStop=%t)", hasStart, hasStop)
		}
		return bytecode.ModeService, nil
	}
	if forceInteractive {
		return bytecode.ModeInteractive, nil
	}
	if hasStart && hasStop {
		return bytecode.ModeService, nil
	}
	if hasStart || hasStop {
		missing := "OnStop"
		if hasStop {
			missing = "OnStart"
		}
		return "", fmt.Errorf("OnStart und OnStop müssen gemeinsam definiert werden; %s fehlt", missing)
	}
	return bytecode.ModeInteractive, nil
}

// checkBuildModules lehnt Module ab, die zur gewählten Runtime nicht passen.
// Das Dienst-Modul "api" ist nur unter VBXD verfügbar; interaktive Programme
// laufen unter VBXR und nutzen für HTTP-Aufrufe net.*.
func checkBuildModules(mode string, chunk *bytecode.Chunk) error {
	if mode == bytecode.ModeInteractive {
		if chunk.UsesModule("api") {
			return fmt.Errorf("das Modul 'api' ist nur für Dienstprogramme (VBXD) verfügbar; interaktive Programme nutzen für HTTP-Aufrufe net.*")
		}
		if chunk.UsesModule("timer") {
			return fmt.Errorf("Das Modul 'timer' gehört zu VBXD; es kann nur im Dienstprogramm (Service-Modus) verwendet werden. Ohne OnStart/OnStop wird kein Dienstprogramm erzeugt. Bitte mit -service/-interactive oder OnStart/OnStop definieren.")
		}
	}
	return nil
}

func build(args []string) {
	serviceMode := false
	interactiveMode := false
	standaloneMode := false
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		name, _, _ := splitOption(a)
		switch strings.ToLower(name) {
		case "-service", "--service", "/service":
			serviceMode = true
		case "-interactive", "--interactive", "/interactive":
			interactiveMode = true
		case "-standalone", "--standalone", "/standalone":
			standaloneMode = true
		case "-sign", "--sign", "/sign":
			die(fmt.Errorf("%s ist entfallen: Dienstprogramme werden automatisch signiert; interaktive Programme laufen unter VBXR und werden nicht signiert", name))
		case "-signkey", "--signkey", "/signkey", "-signpass", "--signpass", "/signpass":
			die(fmt.Errorf("%s wird nicht mehr unterstützt: Die Signieridentität liegt fest im Signaturverzeichnis (vbxc keygen)", name))
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) != 2 && len(rest) != 4 {
		usage()
	}
	target := strings.ToLower(strings.TrimSpace(rest[0]))
	in := rest[1]
	// VBXC kompiliert ausschließlich VBX-Quelldateien.
	if err := checkSourceFile(in); err != nil {
		die(err)
	}
	var out string
	if standaloneMode {
		out = standalone.DefaultOutputName(in, target)
	} else {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + bytecode.Extension
	}
	if len(rest) == 4 {
		if rest[2] != "-o" || strings.TrimSpace(rest[3]) == "" {
			usage()
		}
		out = rest[3]
	}
	if target != "windows" && target != "linux" {
		die(fmt.Errorf("Ziel-OS %q nicht unterstützt; erwartet: windows oder linux", rest[0]))
	}
	inAbs, err := filepath.Abs(in)
	if err != nil {
		die(fmt.Errorf("Quelldatei %q: %w", in, err))
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		die(fmt.Errorf("Zieldatei %q: %w", out, err))
	}
	samePath := inAbs == outAbs
	if filepath.VolumeName(inAbs) != "" {
		samePath = strings.EqualFold(inAbs, outAbs)
	}
	if samePath {
		die(fmt.Errorf("Zieldatei darf die Quelldatei nicht überschreiben: %s", in))
	}
	chunk, stmts := compileFileWithStmts(in)
	mode, err := runtimeModeDuringBuild(chunk, serviceMode, interactiveMode)
	if err != nil {
		die(fmt.Errorf("%s: %w", in, err))
	}
	chunk.Mode = mode

	if standaloneMode {
		buildStandalone(in, target, out, chunk)
		return
	}

	// Timer-Definitionen werden nur im Dienstbetrieb statisch geprüft. Die
	// Prüfung läuft vor dem Anlegen der Zieldatei, damit ein fehlerhaftes
	// Programm keine unvollständige VBB hinterlässt.
	if mode == bytecode.ModeService {
		if err := compiler.ValidateServiceTimers(stmts); err != nil {
			die(err)
		}
	}
	if mode == bytecode.ModeService && !serviceMode {
		fmt.Fprintf(os.Stderr, "Hinweis: %s definiert OnStart und OnStop und wird als Dienstprogramm gebaut (Modus %s).\n", in, bytecode.ModeService)
	}
	// Das API-Modul gehört zur Dienstruntime VBXD. Interaktive Programme
	// laufen unter VBXR, das die API nicht bereitstellt; HTTP-Aufrufe
	// erfolgen dort über net.*. Der Fehler beim Bauen verhindert eine
	// später nicht startbare VBB-Datei.
	if err := checkBuildModules(mode, chunk); err != nil {
		die(fmt.Errorf("%s: %w", in, err))
	}
	// Nicht-blockierende Plugin-Prüfung: Auf der Build-Maschine fehlende
	// Plugin-WASM-Dateien sind hier kein Fehler (Build- und
	// Ausführmaschine können unterschiedliche Plugin-Verzeichnisse
	// haben), aber der Hinweis verhindert späteres Rätselraten.
	if missing := plugin.FindMissing(chunk.Modules); len(missing) > 0 {
		fmt.Fprintf(os.Stderr,
			"Hinweis: %s benötigt WASM-Plugins, die hier nicht gefunden wurden: %s\n",
			in, strings.Join(missing, ", "))
	}

	f, err := os.Create(out)
	if err != nil {
		die(err)
	}

	stats, _, err := jit.WriteMachineFile(f, target, "amd64", chunk)
	if err != nil {
		f.Close()
		os.Remove(out)
		die(err)
	}
	if err := f.Close(); err != nil {
		die(err)
	}
	// Dienstprogramme für VBXD werden immer signiert. Es gibt keinen Weg,
	// unabsichtlich eine unsignierte Dienst-VBB zu erzeugen: Schlägt die
	// Signierung fehl, wird die erzeugte Datei wieder entfernt.
	if mode == bytecode.ModeService {
		signer, err := loadSigner()
		if err != nil {
			os.Remove(out)
			die(fmt.Errorf("%s: Signierung fehlgeschlagen: %w", in, err))
		}
		if err := vbbsign.SignFile(out, signer); err != nil {
			os.Remove(out)
			os.Remove(vbbsign.SignaturePath(out))
			die(fmt.Errorf("%s: Signierung fehlgeschlagen: %w", in, err))
		}
		fmt.Printf("Signiert mit ML-DSA-65 (Herausgeber-Fingerabdruck %s) -> %s\n",
			signer.Fingerprint(), vbbsign.SignaturePath(out))
	}
	fmt.Printf("%s: %d Regionen, %d Einstiege, %d Bytes Maschinencode (%d Instruktionen VM-Rückfall) -> %s [%s/amd64, Modus %s]\n",
		in, stats.Regions, stats.Entries, stats.CodeBytes, stats.Skipped, out, target, chunk.Mode)
}

// loadSigner lädt die Signieridentität aus dem festen Signaturverzeichnis.
func loadSigner() (*vbbsign.Signer, error) {
	dir, err := vbbsign.KeyDir()
	if err != nil {
		return nil, err
	}
	signer, err := vbbsign.LoadSigner(dir, "")
	if err != nil {
		return nil, fmt.Errorf("%w (Signieridentität mit 'vbxc keygen' erzeugen)", err)
	}
	return signer, nil
}

// keygen erzeugt die Signieridentität im Signaturverzeichnis. Der private
// Schlüssel wird unverschlüsselt abgelegt und ist damit über die Dateirechte
// des Signaturverzeichnisses geschützt.
func keygen(args []string) {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "/?" {
			fmt.Println("Aufruf: vbxc keygen")
			fmt.Println("Erzeugt ein ML-DSA-65-Schlüsselpaar (id_sig, id_sig.pub) im Signaturverzeichnis.")
			return
		}
	}
	if len(args) != 0 {
		usage()
	}
	dir, err := vbbsign.KeyDir()
	if err != nil {
		die(err)
	}
	signer, err := vbbsign.CreateIdentity(dir)
	if err != nil {
		die(err)
	}
	fmt.Printf("Signieridentität erzeugt: %s\n", dir)
	fmt.Printf("  Privater Schlüssel:  %s\n", signer.Path)
	fmt.Printf("  Öffentlicher Schlüssel: %s\n", vbbsign.PublicKeyPath(dir))
	fmt.Printf("  Herausgeber-Fingerabdruck: %s\n", signer.Fingerprint())
	fmt.Println("Für VBXD ausschließlich id_sig.pub in VBX_SIGN_DIR oder neben vbxd ablegen; der private Schlüssel bleibt auf der Build-Maschine.")
}

// splitOption trennt "-name=wert" in Name und Wert. Ohne '=' bleibt der Wert
// leer und hasValue ist false.
func splitOption(a string) (name, value string, hasValue bool) {
	if idx := strings.IndexByte(a, '='); idx >= 0 {
		return a[:idx], a[idx+1:], true
	}
	return a, "", false
}

// buildStandalone erzeugt eine eigenständig ausführbare Datei. Das Profil
// (die reduzierte Runtime) ist in VBXC eingebettet; der Maschinencode des
// Programms wird eingeschrieben. Es wird kein Go-Compiler aufgerufen.
func buildStandalone(in, target, out string, chunk *bytecode.Chunk) {
	start := time.Now()
	res, err := standalone.Build(standalone.Options{
		Chunk:    chunk,
		Source:   in,
		Target:   target,
		Out:      out,
		Profiles: embeddedProfiles,
		Version:  Version,
	})
	if err != nil {
		die(fmt.Errorf("%s: %w", in, err))
	}
	modeInfo := res.Profile
	if len(res.Required) > 0 {
		modeInfo += ": " + strings.Join(res.Required, ", ")
	}
	fmt.Printf("%s: Standalone-Programm -> %s [%s/amd64, Profil %s, %d Regionen, %.2f MiB, %.2fs]\n",
		in, res.Out, target, modeInfo, res.MachineStats.Regions, float64(res.Size)/(1024*1024), time.Since(start).Seconds())
}

// runScript führt eine .vb-Datei direkt aus – dabei wird nichts auf die
// Festplatte geschrieben. Es laufen nur VBXR-kompatible Programme; Dienste und
// API-Programme gehören zu VBXD. Maschinencode-Dateien führt vbxr aus.
func runScript(path string) {
	if _, err := os.Stat(path); err != nil && filepath.Ext(path) == "" {
		// Weder vorhanden noch mit Endung: eher ein vertippter Befehl.
		fmt.Fprintf(os.Stderr, "Unbekannter Befehl: %s\n\n", path)
		usage()
	}
	if err := checkSourceFile(path); err != nil {
		die(err)
	}
	if err := checkDirectRun(path); err != nil {
		die(err)
	}

	if err := evaluator.RunFile(path, Version); err != nil {
		die(err)
	}
}

func main() {
	if len(os.Args) == 1 {
		printHelp("", false)
		return
	}
	cmd := os.Args[1]
	if cmd == "-dryrun" {
		if len(os.Args) != 3 {
			usage()
		}
		warnings, err := dryRun(os.Args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "\n[DRYRUN FEHLER] %v\n", err)
			os.Exit(1)
		}
		if warnings > 0 {
			fmt.Printf("[DRYRUN] %d Warnung(en) gefunden; das Skript kann zur Laufzeit fehlschlagen.\n", warnings)
			os.Exit(1)
		}
		fmt.Println("[DRYRUN OK] Skript ist syntaktisch gültig.")
		return
	}
	if cmd == "-shell" {
		filter := ""
		showHelp := false
		for _, arg := range os.Args[2:] {
			switch arg {
			case "-h", "--help":
				showHelp = true
			default:
				filter = strings.TrimPrefix(arg, "-")
			}
		}
		if !showHelp {
			fmt.Fprintln(os.Stderr, "Für die Shell-Shortcut-Hilfe: vbxc -shell -h")
			os.Exit(2)
		}
		printShellHelp(filter)
		return
	}
	if strings.HasPrefix(strings.ToLower(cmd), "-modules=") {
		var requestedModules, positional []string
		showHelp := false
		for _, arg := range os.Args[1:] {
			switch {
			case strings.HasPrefix(strings.ToLower(arg), "-modules="):
				requestedModules = append(requestedModules, strings.Split(arg[len("-modules="):], ",")...)
			case arg == "-h" || arg == "--help" || arg == "/?":
				showHelp = true
			default:
				positional = append(positional, arg)
			}
		}
		if err := plugin.LoadModules(requestedModules); err != nil {
			die(fmt.Errorf("Modul(e) %q konnten nicht geladen werden: %w", strings.Join(requestedModules, ","), err))
		}
		if showHelp {
			filter := ""
			if len(requestedModules) == 1 {
				filter = strings.TrimSpace(requestedModules[0])
			}
			printHelp(filter, false)
			return
		}
		if len(positional) == 0 {
			fmt.Fprintln(os.Stderr, "Für die Modulhilfe: vbxc -modules=<modul> -h")
			os.Exit(2)
		}
		if used, err := executeShortcut(strings.TrimSuffix(positional[0], "()"), positional[1:]); used {
			if err != nil {
				die(err)
			}
			return
		}
		if len(positional) != 1 {
			usage()
		}
		runScript(positional[0])
		return
	}
	if cmd == "help" || cmd == "-h" || cmd == "--help" || cmd == "/?" || cmd == "-const" || (strings.HasPrefix(cmd, "-") && cmd != "-" && cmd != "-v" && cmd != "--version") {
		filter := ""
		showConstants := cmd == "-const"
		showHelp := cmd == "-h" || cmd == "--help" || cmd == "/?"
		if strings.HasPrefix(cmd, "-") && cmd != "-h" && cmd != "--help" && cmd != "/?" && cmd != "-const" {
			filter = strings.TrimPrefix(cmd, "-")
		}
		for _, arg := range os.Args[2:] {
			switch {
			case arg == "-const":
				showConstants = true
			case arg == "-h" || arg == "--help" || arg == "/?":
				showHelp = true
			case arg == "help":
			case strings.HasPrefix(arg, "-"):
				filter = strings.TrimPrefix(arg, "-")
			default:
				filter = arg
			}
		}
		if showConstants && !showHelp {
			fmt.Fprintln(os.Stderr, "Für die Konstantenhilfe: vbxc -const -h")
			os.Exit(2)
		}
		printHelp(filter, showConstants)
		return
	}
	if cmd == "-v" || cmd == "--version" {
		fmt.Println("vbxc " + Version)
		return
	}
	args := os.Args[2:]

	switch cmd {
	case "build":
		build(args)

	case "keygen":
		keygen(args)

	case "dis":
		if len(args) != 1 {
			usage()
		}
		c, prog := loadChunk(args[0])
		if prog != nil {
			s := prog.Stats
			fmt.Printf("Maschinencode-Datei: %d Regionen, %d Einstiege, %d Bytes Code\n\n",
				s.Regions, s.Entries, s.CodeBytes)
		}
		bytecode.Disassemble(os.Stdout, c)

	case "ast":
		if len(args) != 1 {
			usage()
		}
		for _, s := range parseFile(args[0]) {
			ast.Dump(os.Stdout, s)
		}

	case "tokens":
		if len(args) != 1 {
			usage()
		}
		if err := checkSourceFile(args[0]); err != nil {
			die(err)
		}
		lines, _ := blankDirectives(strings.Split(readSource(args[0]), "\n"))
		for _, t := range lexer.Tokenize(strings.Join(lines, "\n")) {
			fmt.Printf("%4d  %-10v %q\n", t.Line, t.Type, t.Value)
		}

	default:
		// Kein Befehl: die Datei selbst ist das Argument.
		if len(os.Args) != 2 {
			if used, err := executeShortcut(strings.TrimSuffix(cmd, "()"), os.Args[2:]); used {
				if err != nil {
					fmt.Fprintf(os.Stderr, "\033[31m[SHORTCUT FEHLER]\033[0m %v\n", err)
					os.Exit(1)
				}
				return
			}
			usage()
		}
		if used, err := executeShortcut(strings.TrimSuffix(cmd, "()"), nil); used {
			if err != nil {
				fmt.Fprintf(os.Stderr, "\033[31m[SHORTCUT FEHLER]\033[0m %v\n", err)
				os.Exit(1)
			}
			return
		}
		runScript(cmd)
	}
}
