package standalone

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"strings"

	"github.com/klauspost/compress/zstd"
)

const (
	// ProfileArchivePath ist der Pfad des solid-komprimierten Archivs im
	// eingebetteten Dateisystem.
	ProfileArchivePath = "profiles/runtime.zst"
	// ProfileManifestPath ist der Pfad des zugehörigen Manifests.
	ProfileManifestPath = "profiles/manifest.json"

	// ProfileFormatVersion ist die Version des Manifestformats.
	ProfileFormatVersion = 1
	// ProfileCompression ist das im Archiv verwendete Verfahren.
	ProfileCompression = "zstd"
	// ProfileWindow ist die Fenstergröße, mit der das Archiv erzeugt wird.
	ProfileWindow = 64 << 20

	// maxProfileSize begrenzt die Größe eines einzelnen Profils bei der
	// Manifestprüfung. Das größte reale Profil liegt bei rund 31 MiB.
	maxProfileSize = 512 << 20
)

// ProfileManifest beschreibt den Aufbau des eingebetteten Profilarchivs.
//
// Die Offsets beziehen sich auf den unkomprimierten, fortlaufenden
// Datenstrom des Archivs. Das erste Profil beginnt bei Offset 0; jedes
// weitere Profil folgt unmittelbar auf das vorhergehende
// (offset = vorheriger Offset + vorherige Größe).
type ProfileManifest struct {
	Format      int            `json:"format"`
	Compression string         `json:"compression"`
	Window      int64          `json:"window"`
	Entries     []ProfileEntry `json:"entries"`
}

// ProfileEntry beschreibt ein Profil im Archiv.
type ProfileEntry struct {
	// ID ist die eindeutige Profil-ID in der Form "<ziel>/<profil>".
	ID string `json:"id"`
	// Target ist die Zielplattform ("windows" oder "linux").
	Target string `json:"target"`
	// Profile ist der Profilname ("core", "net", "db" oder "full").
	Profile string `json:"profile"`
	// Offset ist der Beginn des Profils im unkomprimierten Datenstrom.
	Offset int64 `json:"offset"`
	// Size ist die Anzahl der unkomprimierten Profilbytes.
	Size int64 `json:"size"`
	// SHA256 ist die Prüfsumme der unkomprimierten Profilbytes.
	SHA256 string `json:"sha256"`
}

// LoadProfileManifest liest und validiert das eingebettete Manifest.
func LoadProfileManifest(fsys fs.FS) (*ProfileManifest, error) {
	data, err := fs.ReadFile(fsys, ProfileManifestPath)
	if err != nil {
		return nil, fmt.Errorf("Runtime-Profil-Manifest %s fehlt oder ist nicht lesbar: %w", ProfileManifestPath, err)
	}
	var m ProfileManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("Runtime-Profil-Manifest %s ist ungültig: %w", ProfileManifestPath, err)
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("Runtime-Profil-Manifest %s ist ungültig: %w", ProfileManifestPath, err)
	}
	return &m, nil
}

// validate prüft das Manifest vollständig, bevor es verwendet wird.
func (m *ProfileManifest) validate() error {
	if m.Format != ProfileFormatVersion {
		return fmt.Errorf("unbekannte Formatversion %d (erwartet %d)", m.Format, ProfileFormatVersion)
	}
	if m.Compression != ProfileCompression {
		return fmt.Errorf("unbekanntes Kompressionsverfahren %q (erwartet %q)", m.Compression, ProfileCompression)
	}
	if m.Window != ProfileWindow {
		return fmt.Errorf("unerwartete Fenstergröße %d (erwartet %d)", m.Window, ProfileWindow)
	}
	if len(m.Entries) == 0 {
		return errors.New("enthält keine Profile")
	}

	known := make(map[string]bool, len(Profiles()))
	for _, p := range Profiles() {
		known[p.Name] = true
	}

	seen := make(map[string]bool, len(m.Entries))
	next := int64(0)
	for i := range m.Entries {
		e := &m.Entries[i]
		if e.Target != "windows" && e.Target != "linux" {
			return fmt.Errorf("Eintrag %d: unbekannte Zielplattform %q", i, e.Target)
		}
		if !known[e.Profile] {
			return fmt.Errorf("Eintrag %d: unbekanntes Profil %q", i, e.Profile)
		}
		wantID := e.Target + "/" + e.Profile
		if e.ID != wantID {
			return fmt.Errorf("Eintrag %d: Profil-ID %q passt nicht zu %q", i, e.ID, wantID)
		}
		if seen[e.ID] {
			return fmt.Errorf("Eintrag %d: Profil-ID %q ist doppelt", i, e.ID)
		}
		seen[e.ID] = true

		if e.Offset != next {
			return fmt.Errorf("Eintrag %d (%s): Offset %d, erwartet %d", i, e.ID, e.Offset, next)
		}
		if e.Size <= 0 {
			return fmt.Errorf("Eintrag %d (%s): ungültige Größe %d", i, e.ID, e.Size)
		}
		if e.Size > maxProfileSize {
			return fmt.Errorf("Eintrag %d (%s): Größe %d überschreitet das Limit %d", i, e.ID, e.Size, maxProfileSize)
		}
		if next > math.MaxInt64-e.Size {
			return fmt.Errorf("Eintrag %d (%s): Gesamtgröße läuft über", i, e.ID)
		}

		sum, err := hex.DecodeString(e.SHA256)
		if err != nil || len(sum) != sha256.Size {
			return fmt.Errorf("Eintrag %d (%s): ungültige SHA-256-Prüfsumme", i, e.ID)
		}
		next += e.Size
	}
	return nil
}

// entry liefert den Manifesteintrag für Ziel und Profil.
func (m *ProfileManifest) entry(target, name string) (ProfileEntry, bool) {
	for _, e := range m.Entries {
		if e.Target == target && e.Profile == name {
			return e, true
		}
	}
	return ProfileEntry{}, false
}

// ProfileSize liefert die unkomprimierten Größen der eingebetteten Profile
// für eine Zielplattform. Fehlt das Manifest, wird der Fehler unverändert
// weitergereicht, damit der Aufrufer einen frischen Checkout erkennen kann.
func ProfileSize(fsys fs.FS, target string) (map[string]int64, error) {
	m, err := LoadProfileManifest(fsys)
	if err != nil {
		return nil, err
	}
	sizes := make(map[string]int64)
	for _, e := range m.Entries {
		if e.Target == target {
			sizes[e.Profile] = e.Size
		}
	}
	return sizes, nil
}

// ReadProfile liest genau ein Profil aus dem zstd-Archiv. Vorhergehende
// Daten werden sequenziell verworfen; nur das angeforderte Profil wird
// vollständig im Speicher gehalten. Größe und SHA-256-Prüfsumme müssen zum
// Manifest passen.
func ReadProfile(fsys fs.FS, target, name string) ([]byte, error) {
	m, err := LoadProfileManifest(fsys)
	if err != nil {
		return nil, err
	}
	e, ok := m.entry(target, name)
	if !ok {
		return nil, fmt.Errorf("Profil %s/%s ist im Manifest nicht enthalten", target, name)
	}

	f, err := fsys.Open(ProfileArchivePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("Runtime-Profil-Archiv %s fehlt", ProfileArchivePath)
		}
		return nil, fmt.Errorf("Runtime-Profil-Archiv %s kann nicht geöffnet werden: %w", ProfileArchivePath, err)
	}
	defer f.Close()

	zr, err := zstd.NewReader(f,
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderMaxWindow(uint64(m.Window)),
	)
	if err != nil {
		return nil, fmt.Errorf("Runtime-Profil-Archiv %s kann nicht gelesen werden: %w", ProfileArchivePath, err)
	}
	defer zr.Close()

	if e.Offset > 0 {
		if _, err := io.CopyN(io.Discard, zr, e.Offset); err != nil {
			return nil, fmt.Errorf("Runtime-Profil-Archiv ist unvollständig oder beschädigt (Offset %d): %w", e.Offset, err)
		}
	}

	data := make([]byte, int(e.Size))
	if _, err := io.ReadFull(zr, data); err != nil {
		return nil, fmt.Errorf("Runtime-Profil-Archiv ist unvollständig oder beschädigt (Profil %s/%s): %w", target, name, err)
	}

	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, e.SHA256) {
		return nil, fmt.Errorf("Prüfsumme für Profil %s/%s stimmt nicht: erwartet %s, erhalten %s", target, name, strings.ToLower(e.SHA256), got)
	}
	return data, nil
}

// EncodeProfileManifest kodiert ein Manifest deterministisch als JSON. Die
// Funktion wird auch vom Profilbauer verwendet, damit Erzeuger und Leser
// dasselbe Format nutzen.
func EncodeProfileManifest(entries []ProfileEntry) ([]byte, error) {
	data, err := json.MarshalIndent(ProfileManifest{
		Format:      ProfileFormatVersion,
		Compression: ProfileCompression,
		Window:      ProfileWindow,
		Entries:     entries,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
