package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vbxc/host"
)

func TestLevelFilteringAndFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.log")
	l, err := New(Options{Level: "warning", File: path})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	l.Debugf("debug")
	l.Infof("info")
	l.Warnf("warnung")
	l.Errorf("fehler")
	l.Criticalf("kritisch")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"warnung", "fehler", "kritisch"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q fehlt in der Logdatei", want)
		}
	}
	for _, unwanted := range []string{"debug", "[INFO] info"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("%q wurde trotz Level warning geschrieben", unwanted)
		}
	}
}

func TestParseLevel(t *testing.T) {
	ok := map[string]host.Level{
		"":         host.LevelInfo,
		"debug":    host.LevelDebug,
		"INFO":     host.LevelInfo,
		"warn":     host.LevelWarning,
		"warning":  host.LevelWarning,
		"error":    host.LevelError,
		"critical": host.LevelCritical,
		"fatal":    host.LevelCritical,
	}
	for in, want := range ok {
		if got, err := ParseLevel(in); err != nil || got != want {
			t.Errorf("ParseLevel(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseLevel("quatsch"); err == nil {
		t.Error("ungültiger Level akzeptiert")
	}
}

func TestRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rot.log")
	l, err := New(Options{Level: "debug", File: path, MaxSizeMB: 1, MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("x", 1024) + "\n"
	for i := 0; i < 1100; i++ { // ~1,1 MiB -> mindestens eine Rotation
		l.Infof("%s", line)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("aktuelle Logdatei fehlt: %v", err)
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("rotierte Datei fehlt: %v", err)
	}
	if _, err := os.Stat(path + ".3"); err == nil {
		t.Fatal("mehr Dateien als maxFiles aufbewahrt")
	}
}

func TestWriterSplitsLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "w.log")
	l, err := New(Options{Level: "info", File: path})
	if err != nil {
		t.Fatal(err)
	}
	w := l.Writer()
	if _, err := w.Write([]byte("erste")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(" zeile\nzweite\n")); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "erste zeile") {
		t.Fatalf("Zeilenpuffer falsch: %q", data)
	}
	if strings.Count(string(data), "[INFO]") != 2 {
		t.Fatalf("erwartet zwei Zeilen: %q", data)
	}
}
