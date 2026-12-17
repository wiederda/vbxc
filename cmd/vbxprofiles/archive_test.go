package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/klauspost/compress/zstd"

	"vbxc/internal/standalone"
)

func writeFixture(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("Fixture schreiben: %v", err)
	}
	return path
}

func TestWriteProfileArchiveDeterministic(t *testing.T) {
	dir := t.TempDir()
	items := []archiveItem{
		{"windows", "core", writeFixture(t, dir, "windows-core.bin", bytes.Repeat([]byte("core windows "), 2048))},
		{"linux", "core", writeFixture(t, dir, "linux-core.bin", bytes.Repeat([]byte("core linux "), 2048))},
		{"windows", "full", writeFixture(t, dir, "windows-full.bin", bytes.Repeat([]byte("full windows "), 4096))},
	}

	var first, second bytes.Buffer
	entries1, err := writeProfileArchive(&first, items)
	if err != nil {
		t.Fatalf("erster Lauf: %v", err)
	}
	entries2, err := writeProfileArchive(&second, items)
	if err != nil {
		t.Fatalf("zweiter Lauf: %v", err)
	}

	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("Archiv ist nicht deterministisch")
	}
	manifest1, err := standalone.EncodeProfileManifest(entries1)
	if err != nil {
		t.Fatalf("Manifest 1: %v", err)
	}
	manifest2, err := standalone.EncodeProfileManifest(entries2)
	if err != nil {
		t.Fatalf("Manifest 2: %v", err)
	}
	if !bytes.Equal(manifest1, manifest2) {
		t.Fatal("Manifest ist nicht deterministisch")
	}
	if !reflect.DeepEqual(entries1, entries2) {
		t.Fatal("Manifesteinträge sind nicht deterministisch")
	}

	// Erwartete Verkettung und Einträge gegen die Fixtures prüfen.
	var want []byte
	var offset int64
	for i, item := range items {
		data, err := os.ReadFile(item.path)
		if err != nil {
			t.Fatal(err)
		}
		e := entries1[i]
		if e.ID != item.target+"/"+item.profile {
			t.Fatalf("Eintrag %d: ID = %q", i, e.ID)
		}
		if e.Offset != offset {
			t.Fatalf("Eintrag %d: Offset = %d, erwartet %d", i, e.Offset, offset)
		}
		if e.Size != int64(len(data)) {
			t.Fatalf("Eintrag %d: Größe = %d, erwartet %d", i, e.Size, len(data))
		}
		sum := sha256.Sum256(data)
		if e.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("Eintrag %d: falsche Prüfsumme", i)
		}
		want = append(want, data...)
		offset += e.Size
	}

	zr, err := zstd.NewReader(bytes.NewReader(first.Bytes()), zstd.WithDecoderConcurrency(1))
	if err != nil {
		t.Fatalf("Archiv öffnen: %v", err)
	}
	defer zr.Close()
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("Archiv lesen: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("Archivinhalt weicht von der erwarteten Verkettung ab")
	}
}

func TestWriteArchiveReplacesFiles(t *testing.T) {
	dir := t.TempDir()
	items := []archiveItem{
		{"windows", "core", writeFixture(t, dir, "core.bin", []byte("inhalt"))},
	}
	dst := filepath.Join(dir, "runtime.zst")
	if err := os.WriteFile(dst, []byte("alt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := writeArchive(dst, items); err != nil {
		t.Fatalf("writeArchive: %v", err)
	}
	st, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() <= 3 {
		t.Fatalf("Archiv wurde nicht ersetzt (%d Byte)", st.Size())
	}
	// Es dürfen keine temporären Dateien zurückbleiben.
	leftovers, err := filepath.Glob(filepath.Join(dir, ".runtime-*.zst"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("temporäre Dateien geblieben: %v", leftovers)
	}
}

func TestSplitTargets(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"windows,linux", []string{"windows", "linux"}},
		{"linux,windows", []string{"windows", "linux"}},
		{" Linux , ", []string{"linux"}},
		{"", nil},
	}
	for _, tc := range cases {
		got, err := splitTargets(tc.in)
		if tc.want == nil {
			if err == nil {
				t.Fatalf("%q: Fehler erwartet", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q: %v, erwartet %v", tc.in, got, tc.want)
		}
	}
	if _, err := splitTargets("darwin"); err == nil {
		t.Fatal("unbekannte Zielplattform wurde akzeptiert")
	}
}
