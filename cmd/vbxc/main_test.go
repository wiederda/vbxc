package main

import (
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
