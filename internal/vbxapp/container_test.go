package vbxapp

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestAppendReadRoundtrip(t *testing.T) {
	profile := bytes.Repeat([]byte{0x90}, 4096)
	payload := []byte("VBXM" + strings.Repeat("x", 100))
	m := Manifest{
		App:        "demo.vb",
		GOOS:       "windows",
		GOARCH:     "amd64",
		Mode:       "interactive",
		Profile:    "core",
		Namespaces: []string{"json", "string"},
		VBXC:       "1.2.3",
		Built:      "2026-12-12T10:00:00Z",
	}
	data, err := Append(profile, payload, m)
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if !bytes.HasPrefix(data, profile) {
		t.Fatal("Profilbytes wurden verändert")
	}
	if got, want := len(data), len(profile)+len(payload)+FooterSize; got < want {
		t.Fatalf("Länge %d, erwartet mindestens %d", got, want)
	}

	got, gotPayload, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.Profile != "core" || got.App != "demo.vb" || got.GOOS != "windows" {
		t.Fatalf("Manifest falsch: %+v", got)
	}
	if len(got.Namespaces) != 2 || got.Namespaces[0] != "json" {
		t.Fatalf("Namensräume falsch: %v", got.Namespaces)
	}
	if !bytes.Equal(gotPayload, payload) {
		t.Fatal("Maschinenprogramm weicht ab")
	}
}

func TestReadWithoutContainer(t *testing.T) {
	data := bytes.Repeat([]byte{0x42}, 128)
	if _, _, err := Read(bytes.NewReader(data), int64(len(data))); err != ErrNoContainer {
		t.Fatalf("erwartet ErrNoContainer, bekommen %v", err)
	}
	if _, _, err := Read(bytes.NewReader(data[:10]), 10); err != ErrNoContainer {
		t.Fatalf("kurze Datei: erwartet ErrNoContainer, bekommen %v", err)
	}
}

func TestReadDetectsCorruption(t *testing.T) {
	profile := bytes.Repeat([]byte{1}, 64)
	payload := []byte("VBXM-abc")
	data, err := Append(profile, payload, Manifest{Profile: "core"})
	if err != nil {
		t.Fatal(err)
	}
	// Ein Byte im Maschinenprogramm verändern.
	data[len(profile)+2] ^= 0xFF
	if _, _, err := Read(bytes.NewReader(data), int64(len(data))); err == nil {
		t.Fatal("beschädigtes Programm wurde akzeptiert")
	}
}

func TestReadRejectsBadVersion(t *testing.T) {
	profile := bytes.Repeat([]byte{1}, 64)
	data, err := Append(profile, []byte("VBXM-x"), Manifest{Profile: "core"})
	if err != nil {
		t.Fatal(err)
	}
	footer := data[len(data)-FooterSize:]
	binary.LittleEndian.PutUint32(footer[offVersion:], 99)
	if _, _, err := Read(bytes.NewReader(data), int64(len(data))); err == nil {
		t.Fatal("unbekannte Version wurde akzeptiert")
	}
}

func TestSplitModules(t *testing.T) {
	got := SplitModules([]string{"db,string", `"json"`, "JSON", " db "})
	want := []string{"db", "string", "json"}
	if len(got) != len(want) {
		t.Fatalf("SplitModules = %v, erwartet %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("SplitModules = %v, erwartet %v", got, want)
		}
	}
}

func TestMissingModules(t *testing.T) {
	// global/file/math sind immer vorhanden; json steckt im Profil, db nicht.
	modules := []string{"db,json", "file,math"}
	missing := MissingModules(modules, []string{"json", "string"})
	if len(missing) != 1 || missing[0] != "db" {
		t.Fatalf("MissingModules = %v, erwartet [db]", missing)
	}
	if got := MissingModules([]string{"json"}, []string{"json"}); len(got) != 0 {
		t.Fatalf("unerwartet fehlend: %v", got)
	}
}
