// Package vbxapp liest und schreibt den Container, mit dem ein
// Standalone-Programm seinen Maschinencode trägt.
//
// Ein Standalone-Binary besteht aus drei Teilen:
//
//	[Runtime-Profil]     das mit Go gebaute, auf die benötigten Namensräume
//	                     reduzierte Laufzeitprogramm (PE bzw. ELF)
//	[Maschinenprogramm]  die .vbb-Daten (VBXM: gzip+gob mit Chunk und Code)
//	[Fuß]                Manifest und feste 64-Byte-Kennung am Dateiende
//
// Weder der PE- noch der ELF-Loader wertet Daten hinter dem Programm aus.
// Die Laufzeit liest deshalb ihre eigene Datei, prüft die Kennung am Ende und
// lädt das eingebettete Programm. Das Format ist plattformunabhängig und
// benötigt keine Änderung an PE/ELF.
package vbxapp

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"os"
)

const (
	// FooterSize ist die feste Größe des Fußes am Dateiende.
	FooterSize = 64

	// FormatVersion wird bei inkompatiblen Änderungen am Fuß erhöht.
	FormatVersion uint32 = 1

	// Magic steht am Anfang des Fußes. Sie ist bewusst kein gültiges
	// Maschinencode-Magic, damit .vbb-Dateien nicht verwechselt werden.
	Magic = "VBXAPP01"

	// MaxManifestSize begrenzt das Manifest, damit beschädigte Dateien nicht
	// zu großen Allokationen führen.
	MaxManifestSize = 1 << 16
)

// Manifest beschreibt das eingebettete Programm. Es dient der Diagnose und
// erlaubt der Laufzeit eine klare Fehlermeldung, wenn ein Namensraum im
// Profil fehlt.
type Manifest struct {
	App        string   `json:"app"`
	GOOS       string   `json:"goos"`
	GOARCH     string   `json:"goarch"`
	Mode       string   `json:"mode"`
	Profile    string   `json:"profile"`
	Namespaces []string `json:"namespaces"`
	VBXC       string   `json:"vbxc"`
	Built      string   `json:"built"`
}

// Layout des Fußes (Little Endian):
//
//	 0..8   Magic "VBXAPP01"
//	 8..12  FormatVersion
//	12..16  Flags (reserviert, 0)
//	16..24  Offset des Maschinenprogramms
//	24..32  Länge des Maschinenprogramms
//	32..36  CRC32 des Maschinenprogramms
//	36..40  Länge des Manifests
//	40..48  Offset des Manifests
//	48..64  reserviert (0)
const (
	offMagic     = 0
	offVersion   = 8
	offFlags     = 12
	offPayload   = 16
	offPayloadL  = 24
	offCRC       = 32
	offManifest  = 36
	offManifestL = 40
)

// Append erzeugt aus einem Runtime-Profil und einem Maschinenprogramm die
// vollständige Standalone-Datei. Das Profil bleibt byteweise unverändert.
func Append(profile, payload []byte, m Manifest) ([]byte, error) {
	if len(profile) == 0 {
		return nil, fmt.Errorf("Runtime-Profil ist leer")
	}
	if len(payload) == 0 {
		return nil, fmt.Errorf("Maschinenprogramm ist leer")
	}
	man, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("Manifest: %w", err)
	}
	if len(man) > MaxManifestSize {
		return nil, fmt.Errorf("Manifest ist zu groß (%d Byte)", len(man))
	}

	payloadOff := int64(len(profile))
	manifestOff := payloadOff + int64(len(payload))
	out := make([]byte, manifestOff+int64(len(man))+FooterSize)
	copy(out, profile)
	copy(out[payloadOff:], payload)
	copy(out[manifestOff:], man)

	footer := out[manifestOff+int64(len(man)):]
	copy(footer[offMagic:], Magic)
	binary.LittleEndian.PutUint32(footer[offVersion:], FormatVersion)
	binary.LittleEndian.PutUint32(footer[offFlags:], 0)
	binary.LittleEndian.PutUint64(footer[offPayload:], uint64(payloadOff))
	binary.LittleEndian.PutUint64(footer[offPayloadL:], uint64(len(payload)))
	binary.LittleEndian.PutUint32(footer[offCRC:], crc32.ChecksumIEEE(payload))
	binary.LittleEndian.PutUint32(footer[offManifest:], uint32(len(man)))
	binary.LittleEndian.PutUint64(footer[offManifestL:], uint64(manifestOff))
	return out, nil
}

// ErrNoContainer meldet, dass die Datei kein eingebettetes Programm trägt.
var ErrNoContainer = fmt.Errorf("kein eingebettetes VBX-Programm gefunden")

// Read liest Manifest und Maschinenprogramm aus einer Datei. r muss die
// gesamte Datei abdecken; size ist ihre Länge.
func Read(r io.ReaderAt, size int64) (Manifest, []byte, error) {
	var empty Manifest
	if size < FooterSize {
		return empty, nil, ErrNoContainer
	}

	footer := make([]byte, FooterSize)
	if _, err := r.ReadAt(footer, size-FooterSize); err != nil {
		return empty, nil, fmt.Errorf("Fuß konnte nicht gelesen werden: %w", err)
	}
	if string(footer[offMagic:offMagic+len(Magic)]) != Magic {
		return empty, nil, ErrNoContainer
	}
	version := binary.LittleEndian.Uint32(footer[offVersion:])
	if version != FormatVersion {
		return empty, nil, fmt.Errorf("Container-Version %d wird nicht unterstützt (erwartet: %d); Programm bitte mit vbxc neu erzeugen", version, FormatVersion)
	}

	payloadOff := int64(binary.LittleEndian.Uint64(footer[offPayload:]))
	payloadLen := int64(binary.LittleEndian.Uint64(footer[offPayloadL:]))
	wantCRC := binary.LittleEndian.Uint32(footer[offCRC:])
	manifestLen := int64(binary.LittleEndian.Uint32(footer[offManifest:]))
	manifestOff := int64(binary.LittleEndian.Uint64(footer[offManifestL:]))

	bodyEnd := size - FooterSize
	if payloadOff < 0 || payloadLen <= 0 || manifestLen < 0 || manifestLen > MaxManifestSize {
		return empty, nil, fmt.Errorf("Container ist beschädigt: Längenangaben ungültig")
	}
	if payloadOff+payloadLen > bodyEnd || manifestOff+manifestLen > bodyEnd || manifestOff < payloadOff {
		return empty, nil, fmt.Errorf("Container ist beschädigt: Bereiche liegen außerhalb der Datei")
	}

	payload := make([]byte, payloadLen)
	if _, err := r.ReadAt(payload, payloadOff); err != nil {
		return empty, nil, fmt.Errorf("Maschinenprogramm konnte nicht gelesen werden: %w", err)
	}
	if got := crc32.ChecksumIEEE(payload); got != wantCRC {
		return empty, nil, fmt.Errorf("Maschinenprogramm ist beschädigt (Prüfsumme weicht ab); Programm bitte neu bauen")
	}

	rawManifest := make([]byte, manifestLen)
	if _, err := r.ReadAt(rawManifest, manifestOff); err != nil {
		return empty, nil, fmt.Errorf("Manifest konnte nicht gelesen werden: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		return empty, nil, fmt.Errorf("Manifest ist beschädigt: %w", err)
	}
	return m, payload, nil
}

// ReadExecutable liest den Container aus einer ausführbaren Datei.
func ReadExecutable(path string) (Manifest, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return Manifest{}, nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Manifest{}, nil, err
	}
	return Read(f, st.Size())
}
