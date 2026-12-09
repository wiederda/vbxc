package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vbxc/bytecode"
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
