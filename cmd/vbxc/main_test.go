package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"vbx-core/bytecode"
	"vbx-core/vbbsign"
)

func chunkWithProcs(names ...string) *bytecode.Chunk {
	c := &bytecode.Chunk{}
	for _, name := range names {
		c.Funcs = append(c.Funcs, bytecode.Func{Name: name, IsFunc: true})
	}
	return c
}

func TestRuntimeModeDuringBuild(t *testing.T) {
	cases := []struct {
		name             string
		procs            []string
		forceService     bool
		forceInteractive bool
		want             string
		wantErr          bool
	}{
		{
			name:  "interaktiv ohne Lebenszyklus",
			procs: []string{"Main", "Helper"},
			want:  bytecode.ModeInteractive,
		},
		{
			name:  "automatisch Dienst bei OnStart und OnStop",
			procs: []string{"OnStart", "OnStop"},
			want:  bytecode.ModeService,
		},
		{
			name:  "OnStart und OnStop mit weiteren Prozeduren",
			procs: []string{"OnStart", "OnStop", "OnTimer"},
			want:  bytecode.ModeService,
		},
		{
			name:    "nur OnStart ist mehrdeutig",
			procs:   []string{"OnStart"},
			wantErr: true,
		},
		{
			name:    "nur OnStop ist mehrdeutig",
			procs:   []string{"OnStop"},
			wantErr: true,
		},
		{
			name:             "ausdrücklich interaktiv",
			procs:            []string{"OnStart", "OnStop"},
			forceInteractive: true,
			want:             bytecode.ModeInteractive,
		},
		{
			name:         "ausdrücklich Dienst",
			procs:        []string{"OnStart", "OnStop"},
			forceService: true,
			want:         bytecode.ModeService,
		},
		{
			name:         "Dienst ohne OnStop wird abgelehnt",
			procs:        []string{"OnStart"},
			forceService: true,
			wantErr:      true,
		},
		{
			name:             "widersprüchliche Angaben",
			procs:            []string{"OnStart", "OnStop"},
			forceService:     true,
			forceInteractive: true,
			wantErr:          true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := runtimeModeDuringBuild(chunkWithProcs(c.procs...), c.forceService, c.forceInteractive)
			if c.wantErr {
				if err == nil {
					t.Fatalf("Fehler erwartet, Modus %q erhalten", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unerwarteter Fehler: %v", err)
			}
			if got != c.want {
				t.Fatalf("Modus %q, erwartet %q", got, c.want)
			}
		})
	}
}

func TestCheckBuildModules(t *testing.T) {
	chunk := &bytecode.Chunk{Modules: []string{"web,api"}}
	if err := checkBuildModules(bytecode.ModeInteractive, chunk); err == nil {
		t.Fatal("interaktives Programm mit api wurde nicht abgelehnt")
	}
	if err := checkBuildModules(bytecode.ModeService, chunk); err != nil {
		t.Fatalf("Dienstprogramm mit api wurde abgelehnt: %v", err)
	}

	withoutAPI := &bytecode.Chunk{Modules: []string{"web,map"}}
	if err := checkBuildModules(bytecode.ModeInteractive, withoutAPI); err != nil {
		t.Fatalf("interaktives Programm ohne api wurde abgelehnt: %v", err)
	}
}

func writeSourceFile(t *testing.T, dir, name, src string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckSourceFile(t *testing.T) {
	ok := []string{"script.vb", "Script.VB", filepath.Join("dir", "script.vb")}
	for _, path := range ok {
		if err := checkSourceFile(path); err != nil {
			t.Errorf("%s wurde abgelehnt: %v", path, err)
		}
	}
	cases := []struct {
		path    string
		mention string
	}{
		{"script.vbb", "vbxr"},
		{"seite.html", ".vb-Quelldateien"},
		{"notes.txt", ".vb-Quelldateien"},
		{"script", ".vb-Quelldateien"},
	}
	for _, tc := range cases {
		err := checkSourceFile(tc.path)
		if err == nil {
			t.Errorf("%s wurde akzeptiert", tc.path)
			continue
		}
		if !strings.Contains(err.Error(), tc.mention) {
			t.Errorf("%s: Fehlermeldung %q enthält %q nicht", tc.path, err, tc.mention)
		}
	}
}

func TestCheckDirectRun(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		src     string
		wantErr bool
	}{
		{
			name: "allgemeines Programm",
			src:  "Dim x = 1\nPrint x\n",
		},
		{
			name:    "Dienstprogramm",
			src:     "Sub OnStart()\nEnd Sub\nSub OnStop()\nEnd Sub\n",
			wantErr: true,
		},
		{
			name:    "nur OnStart",
			src:     "Sub OnStart()\nEnd Sub\n",
			wantErr: true,
		},
		{
			name:    "nur OnStop",
			src:     "Sub OnStop()\nEnd Sub\n",
			wantErr: true,
		},
		{
			name:    "OnStart als Function",
			src:     "Function OnStart()\nReturn 1\nEnd Function\n",
			wantErr: true,
		},
		{
			name:    "API-Modul",
			src:     "#use api\nDim x = 1\n",
			wantErr: true,
		},
		{
			name:    "API in Modulgruppe",
			src:     "#use web, API\nDim x = 1\n",
			wantErr: true,
		},
		{
			name: "Syntaxfehler bleibt der Ausführung überlassen",
			src:  "If Then\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeSourceFile(t, dir, "fall.vb", tc.src)
			err := checkDirectRun(path)
			if tc.wantErr && err == nil {
				t.Fatal("direkte Ausführung wurde nicht abgelehnt")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("direkte Ausführung wurde abgelehnt: %v", err)
			}
		})
	}
}

func TestCheckDirectRunInclude(t *testing.T) {
	dir := t.TempDir()
	writeSourceFile(t, dir, "dienst.vb", "Sub OnStart()\nEnd Sub\n")
	main := writeSourceFile(t, dir, "haupt.vb", "include \"dienst.vb\"\nDim x = 1\n")
	if err := checkDirectRun(main); err == nil {
		t.Fatal("OnStart aus einer Include-Datei wurde nicht erkannt")
	}
}

func TestUsesModule(t *testing.T) {
	modules := []string{"web, API", "'map'"}
	for _, want := range []string{"web", "api", "map", "API"} {
		if !usesModule(modules, want) {
			t.Errorf("Modul %q wurde nicht erkannt", want)
		}
	}
	if usesModule(modules, "json") {
		t.Error("nicht vorhandenes Modul wurde erkannt")
	}
}

// buildVBXC baut das vbxc-Binary für Prozess-Tests und liefert dessen Pfad.
func buildVBXC(t *testing.T, dir string) string {
	t.Helper()
	exeName := "vbxc"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	exe := filepath.Join(dir, exeName)
	build := exec.Command("go", "build", "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("vbxc bauen: %v\n%s", err, out)
	}
	return exe
}

// runVBXC ruft vbxc mit festem Signaturverzeichnis auf.
func runVBXC(t *testing.T, exe, keyDir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), vbbsign.KeyDirEnv+"="+keyDir)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestBuildSignsVBB prüft den realen Kommandozeilenweg: "vbxc keygen" erzeugt
// die Signieridentität, und jedes Dienstprogramm wird ohne zusätzliche Option
// automatisch signiert. Interaktive Programme bleiben unsigniert für VBXR.
func TestBuildSignsVBB(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("Maschinencode-Tests benötigen amd64")
	}
	dir := t.TempDir()
	exe := buildVBXC(t, dir)

	keyDir := filepath.Join(dir, "sign")
	out, err := runVBXC(t, exe, keyDir, "keygen")
	if err != nil {
		t.Fatalf("vbxc keygen: %v\n%s", err, out)
	}
	for _, name := range []string{vbbsign.PrivateKeyName, vbbsign.PublicKeyName} {
		if _, err := os.Stat(filepath.Join(keyDir, name)); err != nil {
			t.Fatalf("keygen hat %s nicht angelegt: %v", name, err)
		}
	}
	// Eine zweite Identität überschreibt den vorhandenen Schlüssel nicht.
	out, err = runVBXC(t, exe, keyDir, "keygen")
	if err == nil || !strings.Contains(out, "existiert bereits") {
		t.Fatalf("zweites keygen wurde nicht abgelehnt: %v\n%s", err, out)
	}

	marker := filepath.ToSlash(filepath.Join(dir, "ablauf.txt"))
	src := writeSourceFile(t, dir, "dienst.vb", fmt.Sprintf(`file.AppendLine("%s", "hauptteil")

Sub OnStart()
    file.AppendLine("%s", "start")
End Sub

Sub OnStop()
    file.AppendLine("%s", "stop")
End Sub
`, marker, marker, marker))
	program := filepath.Join(dir, "dienst.vbb")
	if out, err := runVBXC(t, exe, keyDir, "build", "windows", src, "-o", program); err != nil {
		t.Fatalf("vbxc build (Dienst): %v\n%s", err, out)
	}
	if _, err := os.Stat(vbbsign.SignaturePath(program)); err != nil {
		t.Fatalf("Dienstprogramm wurde nicht automatisch signiert: %v", err)
	}

	publishers, err := vbbsign.LoadTrustedPublishers([]string{keyDir})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vbbsign.VerifyFile(program, publishers); err != nil {
		t.Fatalf("erzeugte VBB ist nicht gültig signiert: %v", err)
	}

	// Interaktive Programme für VBXR werden nicht signiert.
	interactiveSrc := writeSourceFile(t, dir, "interaktiv.vb", "file.AppendLine(\"x.txt\", \"hallo\")\n")
	interactive := filepath.Join(dir, "interaktiv.vbb")
	if out, err := runVBXC(t, exe, keyDir, "build", "windows", interactiveSrc, "-o", interactive); err != nil {
		t.Fatalf("vbxc build (interaktiv): %v\n%s", err, out)
	}
	if _, err := os.Stat(vbbsign.SignaturePath(interactive)); !os.IsNotExist(err) {
		t.Fatalf("interaktives Programm wurde signiert: %v", err)
	}
}

// TestBuildRejectsRemovedSignOption prüft, dass der frühere optionale
// -sign-Parameter nicht mehr existiert.
func TestBuildRejectsRemovedSignOption(t *testing.T) {
	dir := t.TempDir()
	exe := buildVBXC(t, dir)
	src := writeSourceFile(t, dir, "interaktiv.vb", "file.AppendLine(\"x.txt\", \"hallo\")\n")
	out, err := runVBXC(t, exe, filepath.Join(dir, "sign"), "build", "windows", src, "-sign")
	if err == nil || !strings.Contains(out, "entfallen") {
		t.Fatalf("-sign wurde nicht abgelehnt: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "interaktiv.vbb")); !os.IsNotExist(err) {
		t.Fatalf("trotz Fehler wurde eine VBB angelegt: %v", err)
	}
}

// TestBuildRejectsRemovedSignOptions prüft, dass die früheren Schlüsseloptionen
// nicht mehr stillschweigend wirken.
func TestBuildRejectsRemovedSignOptions(t *testing.T) {
	dir := t.TempDir()
	exe := buildVBXC(t, dir)
	src := writeSourceFile(t, dir, "dienst.vb", "Sub OnStart()\nEnd Sub\n\nSub OnStop()\nEnd Sub\n")
	for _, opt := range []string{"-signkey", "-signpass"} {
		out, err := runVBXC(t, exe, filepath.Join(dir, "sign"), "build", "windows", src, opt, dir)
		if err == nil || !strings.Contains(out, "nicht mehr unterstützt") {
			t.Fatalf("%s wurde nicht abgelehnt: %v\n%s", opt, err, out)
		}
	}
}

// TestBuildServiceWithoutKeyFails stellt sicher, dass ein Dienstprogramm ohne
// Signieridentität nicht als unsignierte VBB liegen bleibt.
func TestBuildServiceWithoutKeyFails(t *testing.T) {
	dir := t.TempDir()
	exe := buildVBXC(t, dir)
	src := writeSourceFile(t, dir, "dienst.vb", "Sub OnStart()\n    file.AppendLine(\"x.txt\", \"start\")\nEnd Sub\n\nSub OnStop()\nEnd Sub\n")
	program := filepath.Join(dir, "dienst.vbb")
	out, err := runVBXC(t, exe, filepath.Join(dir, "leer"), "build", "windows", src, "-o", program)
	if err == nil || !strings.Contains(out, "Signierung fehlgeschlagen") {
		t.Fatalf("Build ohne Signieridentität wurde nicht abgelehnt: %v\n%s", err, out)
	}
	if _, err := os.Stat(program); !os.IsNotExist(err) {
		t.Fatalf("unsignierte VBB blieb liegen: %v", err)
	}
	if _, err := os.Stat(vbbsign.SignaturePath(program)); !os.IsNotExist(err) {
		t.Fatalf("Signaturdatei blieb liegen: %v", err)
	}
}
