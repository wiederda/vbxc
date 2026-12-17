package standalone

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/klauspost/compress/zstd"
)

type fixtureEntry struct {
	target  string
	profile string
	data    []byte
}

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// fixture erzeugt ein kleines Archiv samt Manifest für die Tests.
func fixture(t *testing.T, entries []fixtureEntry) (fstest.MapFS, *ProfileManifest) {
	t.Helper()
	var archive bytes.Buffer
	zw, err := zstd.NewWriter(&archive, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	var offset int64
	manifest := &ProfileManifest{
		Format:      ProfileFormatVersion,
		Compression: ProfileCompression,
		Window:      ProfileWindow,
	}
	for _, e := range entries {
		if _, err := zw.Write(e.data); err != nil {
			t.Fatalf("Archiv schreiben: %v", err)
		}
		manifest.Entries = append(manifest.Entries, ProfileEntry{
			ID:      e.target + "/" + e.profile,
			Target:  e.target,
			Profile: e.profile,
			Offset:  offset,
			Size:    int64(len(e.data)),
			SHA256:  shaHex(e.data),
		})
		offset += int64(len(e.data))
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("Archiv abschließen: %v", err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("Manifest kodieren: %v", err)
	}
	return fstest.MapFS{
		ProfileArchivePath:  &fstest.MapFile{Data: archive.Bytes()},
		ProfileManifestPath: &fstest.MapFile{Data: data},
	}, manifest
}

func storeManifest(t *testing.T, fsys fstest.MapFS, m *ProfileManifest) {
	t.Helper()
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("Manifest kodieren: %v", err)
	}
	fsys[ProfileManifestPath] = &fstest.MapFile{Data: data}
}

func TestReadProfileFromArchive(t *testing.T) {
	core := []byte("windows/core: kleiner Testinhalt")
	full := bytes.Repeat([]byte("linux/full:"), 4096)
	fsys, _ := fixture(t, []fixtureEntry{
		{"windows", "core", core},
		{"linux", "full", full},
	})

	got, err := ReadProfile(fsys, "windows", "core")
	if err != nil {
		t.Fatalf("ReadProfile windows/core: %v", err)
	}
	if !bytes.Equal(got, core) {
		t.Fatal("windows/core wurde nicht byte-identisch extrahiert")
	}

	got, err = ReadProfile(fsys, "linux", "full")
	if err != nil {
		t.Fatalf("ReadProfile linux/full: %v", err)
	}
	if !bytes.Equal(got, full) {
		t.Fatal("linux/full wurde nicht byte-identisch extrahiert")
	}

	sizes, err := ProfileSize(fsys, "windows")
	if err != nil {
		t.Fatalf("ProfileSize: %v", err)
	}
	if sizes["core"] != int64(len(core)) {
		t.Fatalf("Größe windows/core = %d, erwartet %d", sizes["core"], len(core))
	}
	if _, ok := sizes["full"]; ok {
		t.Fatal("ProfileSize liefert Linux-Profil für Windows")
	}

	if _, err := ReadProfile(fsys, "linux", "core"); err == nil {
		t.Fatal("nicht vorhandenes Profil wurde gelesen")
	} else if !strings.Contains(err.Error(), "nicht enthalten") {
		t.Fatalf("Fehlertext = %q", err)
	}
}

func TestReadProfileRejectsWrongChecksum(t *testing.T) {
	fsys, m := fixture(t, []fixtureEntry{{"windows", "core", []byte("inhalt")}})
	m.Entries[0].SHA256 = strings.Repeat("0", sha256.Size*2)
	storeManifest(t, fsys, m)

	_, err := ReadProfile(fsys, "windows", "core")
	if err == nil {
		t.Fatal("Profil mit falscher Prüfsumme wurde akzeptiert")
	}
	if !strings.Contains(err.Error(), "Prüfsumme") {
		t.Fatalf("Fehlertext = %q", err)
	}
}

func TestReadProfileRejectsTruncatedArchive(t *testing.T) {
	fsys, _ := fixture(t, []fixtureEntry{{"windows", "full", bytes.Repeat([]byte("x"), 64*1024)}})
	archive := fsys[ProfileArchivePath].Data
	fsys[ProfileArchivePath] = &fstest.MapFile{Data: archive[:len(archive)/2]}

	if _, err := ReadProfile(fsys, "windows", "full"); err == nil {
		t.Fatal("unvollständiges Archiv wurde akzeptiert")
	}
}

func TestReadProfileRejectsMissingArchive(t *testing.T) {
	fsys, _ := fixture(t, []fixtureEntry{{"windows", "core", []byte("inhalt")}})
	delete(fsys, ProfileArchivePath)

	_, err := ReadProfile(fsys, "windows", "core")
	if err == nil {
		t.Fatal("fehlendes Archiv wurde akzeptiert")
	}
	if !strings.Contains(err.Error(), "fehlt") {
		t.Fatalf("Fehlertext = %q", err)
	}
}

func TestLoadProfileManifestMissing(t *testing.T) {
	_, err := LoadProfileManifest(fstest.MapFS{})
	if err == nil {
		t.Fatal("fehlendes Manifest wurde akzeptiert")
	}
	if !strings.Contains(err.Error(), "fehlt") {
		t.Fatalf("Fehlertext = %q", err)
	}
}

func TestLoadProfileManifestRejectsInvalid(t *testing.T) {
	valid := func() *ProfileManifest {
		return &ProfileManifest{
			Format:      ProfileFormatVersion,
			Compression: ProfileCompression,
			Window:      ProfileWindow,
			Entries: []ProfileEntry{{
				ID:      "windows/core",
				Target:  "windows",
				Profile: "core",
				Offset:  0,
				Size:    16,
				SHA256:  strings.Repeat("a", sha256.Size*2),
			}},
		}
	}

	cases := []struct {
		name   string
		mutate func(*ProfileManifest)
		want   string
	}{
		{"Formatversion", func(m *ProfileManifest) { m.Format = 99 }, "Formatversion"},
		{"Kompressionsverfahren", func(m *ProfileManifest) { m.Compression = "gzip" }, "Kompressionsverfahren"},
		{"Fenstergröße null", func(m *ProfileManifest) { m.Window = 0 }, "Fenstergröße"},
		{"Fenstergröße abweichend", func(m *ProfileManifest) { m.Window = ProfileWindow / 2 }, "Fenstergröße"},
		{"keine Einträge", func(m *ProfileManifest) { m.Entries = nil }, "keine Profile"},
		{"Zielplattform", func(m *ProfileManifest) { m.Entries[0].Target = "darwin" }, "Zielplattform"},
		{"Profilname", func(m *ProfileManifest) { m.Entries[0].Profile = "media" }, "Profil"},
		{"Profil-ID", func(m *ProfileManifest) { m.Entries[0].ID = "linux/core" }, "Profil-ID"},
		{"Offset", func(m *ProfileManifest) { m.Entries[0].Offset = 1 }, "Offset"},
		{"Größe null", func(m *ProfileManifest) { m.Entries[0].Size = 0 }, "Größe"},
		{"Größe zu groß", func(m *ProfileManifest) { m.Entries[0].Size = maxProfileSize + 1 }, "Limit"},
		{"Prüfsumme kurz", func(m *ProfileManifest) { m.Entries[0].SHA256 = "abcd" }, "Prüfsumme"},
		{"Prüfsumme kein Hex", func(m *ProfileManifest) { m.Entries[0].SHA256 = strings.Repeat("z", sha256.Size*2) }, "Prüfsumme"},
		{"doppelte ID", func(m *ProfileManifest) {
			m.Entries = append(m.Entries, ProfileEntry{
				ID: "windows/core", Target: "windows", Profile: "core",
				Offset: 16, Size: 16, SHA256: strings.Repeat("a", sha256.Size*2),
			})
		}, "doppelt"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := valid()
			tc.mutate(m)
			data, err := json.Marshal(m)
			if err != nil {
				t.Fatalf("Manifest kodieren: %v", err)
			}
			fsys := fstest.MapFS{ProfileManifestPath: &fstest.MapFile{Data: data}}
			_, err = LoadProfileManifest(fsys)
			if err == nil {
				t.Fatal("ungültiges Manifest wurde akzeptiert")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fehlertext %q enthält %q nicht", err, tc.want)
			}
		})
	}

	m := valid()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("Manifest kodieren: %v", err)
	}
	if _, err := LoadProfileManifest(fstest.MapFS{ProfileManifestPath: &fstest.MapFile{Data: data}}); err != nil {
		t.Fatalf("gültiges Manifest abgelehnt: %v", err)
	}
}

func TestLoadProfileManifestRejectsMalformedJSON(t *testing.T) {
	fsys := fstest.MapFS{ProfileManifestPath: &fstest.MapFile{Data: []byte("{")}}
	if _, err := LoadProfileManifest(fsys); err == nil {
		t.Fatal("fehlerhaftes JSON wurde akzeptiert")
	}
}

// TestEmbeddedProfilesReadable prüft das im Repository gebaute Archiv.
func TestEmbeddedProfilesReadable(t *testing.T) {
	fsys := testProfiles(t)
	m, err := LoadProfileManifest(fsys)
	if err != nil {
		t.Fatalf("Manifest: %v", err)
	}
	if len(m.Entries) == 8 {
		want := []string{
			"windows/core", "linux/core", "windows/net", "linux/net",
			"windows/db", "linux/db", "windows/full", "linux/full",
		}
		for i, id := range want {
			if m.Entries[i].ID != id {
				t.Fatalf("Eintrag %d = %q, erwartet %q", i, m.Entries[i].ID, id)
			}
		}
	}

	seen := 0
	for _, target := range []string{"windows", "linux"} {
		sizes, err := ProfileSize(fsys, target)
		if err != nil {
			t.Fatalf("ProfileSize %s: %v", target, err)
		}
		for _, p := range Profiles() {
			want, ok := sizes[p.Name]
			if !ok {
				continue
			}
			data, err := ReadProfile(fsys, target, p.Name)
			if err != nil {
				t.Fatalf("ReadProfile %s/%s: %v", target, p.Name, err)
			}
			if int64(len(data)) != want {
				t.Fatalf("%s/%s: %d Byte, Manifest meldet %d", target, p.Name, len(data), want)
			}
			seen++
		}
	}
	if seen == 0 {
		t.Fatal("keine Profile im eingebetteten Archiv")
	}
}
