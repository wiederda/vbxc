// vbxapp ist die Laufzeit eines Standalone-Programms.
//
// Das Binary ist ein mit Go gebautes, auf die benötigten Namensräume
// reduziertes Runtime-Profil. Das eigentliche VBX-Programm liegt als
// Maschinencode im selben Binary (siehe Package vbx-core/vbxapp). Wird
// das Profil ohne eingebettetes Programm gestartet, meldet es das und beendet
// sich – es gibt keinen zweiten Betriebsmodus.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"vbx-core/bytecode"
	"vbx-core/vbxapp"
	"vbx-core/jit"
	"vbx-core/vm"
)

// Version wird beim Bau der Profile per -ldflags gesetzt.
var Version = "dev"

func help() string {
	return fmt.Sprintf(`VBX-Standalone-Programm (Profil %s)

Dieses Binary enthält Runtime und VBX-Programm in einer Datei. Es wird
zusammen mit dem Programm ausgeliefert und erwartet keine Argumente.

  %s -h        diese Hilfe
  %s -info     eingebettetes Programm und Profil anzeigen`, Version, progName(), progName())
}

func progName() string {
	if len(os.Args) > 0 && os.Args[0] != "" {
		return os.Args[0]
	}
	return "programm"
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Programmpfad konnte nicht ermittelt werden: %v\n", err)
		os.Exit(1)
	}
	manifest, payload, err := vbxapp.ReadExecutable(exe)
	if err != nil {
		if errors.Is(err, vbxapp.ErrNoContainer) {
			fmt.Fprintf(os.Stderr,
				"%s ist ein VBX-Runtime-Profil ohne eingebettetes Programm.\n"+
					"Standalone-Programme entstehen mit: vbxc build %s <quelle.vb> --standalone\n",
				exe, runtime.GOOS)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "%s: %v\n", exe, err)
		os.Exit(1)
	}

	if len(os.Args) > 1 {
		switch strings.ToLower(strings.TrimSpace(os.Args[1])) {
		case "-h", "--help", "help", "/?":
			fmt.Println(help())
			return
		case "-v", "--version", "version":
			fmt.Println("vbxapp " + Version)
			return
		case "-info", "--info":
			fmt.Printf("Programm:   %s\nProfil:     %s\nZiel:       %s/%s\nModus:      %s\nNamensraum: %s\nGebaut mit: VBXC %s am %s\n",
				manifest.App, manifest.Profile, manifest.GOOS, manifest.GOARCH, manifest.Mode,
				strings.Join(manifest.Namespaces, ", "), manifest.VBXC, manifest.Built)
			return
		default:
			fmt.Fprintf(os.Stderr, "Dieses Programm erwartet keine Argumente.\n\n%s\n", help())
			os.Exit(2)
		}
	}

	chunk, prog, err := jit.LoadRunFile(bytes.NewReader(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", manifest.App, err)
		os.Exit(1)
	}
	if mode := chunk.RuntimeMode(); mode != bytecode.ModeInteractive {
		fmt.Fprintf(os.Stderr, "%s: dieses Programm ist für den Dienstbetrieb (%s) gebaut und läuft nur unter VBXD.\n", manifest.App, mode)
		os.Exit(1)
	}
	if missing := vbxapp.MissingModules(chunk.Modules, manifest.Namespaces); len(missing) > 0 {
		fmt.Fprintf(os.Stderr,
			"%s: das Runtime-Profil %q enthält die benötigten Namensräume nicht: %s\n"+
				"Das Programm bitte mit vbxc neu bauen.\n",
			manifest.App, manifest.Profile, strings.Join(missing, ", "))
		os.Exit(1)
	}

	m := vm.New()
	m.SetJIT(prog)
	if err := m.Run(chunk); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
