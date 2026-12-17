package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/klauspost/compress/zstd"

	"vbxc/internal/standalone"
)

// archiveItem beschreibt ein zu archivierendes Profil. Die Reihenfolge der
// Items bestimmt die Reihenfolge im Archiv und damit die Offsets im Manifest.
type archiveItem struct {
	target  string
	profile string
	path    string
}

// writeArchive erzeugt das zstd-Archiv atomar und liefert die zugehörigen
// Manifesteinträge.
func writeArchive(dst string, items []archiveItem) ([]standalone.ProfileEntry, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("keine Profile zum Archivieren")
	}
	f, err := os.CreateTemp(filepath.Dir(dst), ".runtime-*.zst")
	if err != nil {
		return nil, err
	}
	tmp := f.Name()
	keep := false
	defer func() {
		if !keep {
			os.Remove(tmp)
		}
	}()

	entries, err := writeProfileArchive(f, items)
	if err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return nil, err
	}
	keep = true
	return entries, nil
}

// writeProfileArchive schreibt alle Items als einen solid-komprimierten
// zstd-Stream und berechnet Offset, Größe und SHA-256 jedes Profils.
func writeProfileArchive(w io.Writer, items []archiveItem) (entries []standalone.ProfileEntry, err error) {
	zw, err := zstd.NewWriter(w,
		zstd.WithEncoderLevel(zstd.SpeedBestCompression),
		zstd.WithWindowSize(standalone.ProfileWindow),
		zstd.WithEncoderConcurrency(1),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := zw.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("Archiv abschließen: %w", cerr)
		}
	}()

	entries = make([]standalone.ProfileEntry, 0, len(items))
	var offset int64
	for _, item := range items {
		n, sum, err := appendProfile(zw, item)
		if err != nil {
			return nil, err
		}
		entries = append(entries, standalone.ProfileEntry{
			ID:      item.target + "/" + item.profile,
			Target:  item.target,
			Profile: item.profile,
			Offset:  offset,
			Size:    n,
			SHA256:  sum,
		})
		offset += n
	}
	return entries, nil
}

// appendProfile überträgt eine Datei in den Archivstrom und liefert Größe
// und SHA-256 der unkomprimierten Daten.
func appendProfile(w io.Writer, item archiveItem) (int64, string, error) {
	f, err := os.Open(item.path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), f)
	if err != nil {
		return 0, "", fmt.Errorf("Profil %s/%s lesen: %w", item.target, item.profile, err)
	}
	if n != st.Size() {
		return 0, "", fmt.Errorf("Profil %s/%s: %d von %d Byte gelesen", item.target, item.profile, n, st.Size())
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// writeFileAtomic schreibt data über eine temporäre Datei an den Zielpfad.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	keep := false
	defer func() {
		if !keep {
			os.Remove(tmp)
		}
	}()

	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	keep = true
	return nil
}
