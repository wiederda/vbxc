// vbxprofiles baut die Runtime-Profile, die VBXC für Standalone-Programme
// einbettet.
//
// Dieses Werkzeug gehört zur Entwicklung von VBXC selbst: Es ruft den
// Go-Compiler auf. Später, beim Standalone-Build durch den Anwender, wird kein
// Go mehr benötigt.
//
// Aufruf im Modulwurzelverzeichnis:
//
//	go run ./cmd/vbxprofiles
//
// Ergebnis:
//
//	cmd/vbxc/profiles/runtime.zst    solid-komprimiertes zstd-Archiv
//	cmd/vbxc/profiles/manifest.json  Offsets, Größen und Prüfsummen
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"vbxc/internal/standalone"
)

func main() {
	out := flag.String("out", filepath.Join("cmd", "vbxc", "profiles"), "Zielverzeichnis für Archiv und Manifest")
	root := flag.String("root", ".", "Modulwurzel (enthält go.mod)")
	targetsFlag := flag.String("targets", "windows,linux", "Zielplattformen (kommagetrennt)")
	goCmd := flag.String("go", "", "Go-Compiler (Standard: PATH bzw. VBX_GO)")
	quiet := flag.Bool("quiet", false, "nur Fehler ausgeben")
	flag.Parse()

	if err := run(*root, *out, *targetsFlag, *goCmd, *quiet); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(root, out, targetsFlag, goCmd string, quiet bool) error {
	if goCmd == "" {
		goCmd = strings.TrimSpace(os.Getenv("VBX_GO"))
	}
	if goCmd == "" {
		goCmd = "go"
	}
	path, err := exec.LookPath(goCmd)
	if err != nil {
		return fmt.Errorf("Go-Compiler %q nicht gefunden: %w", goCmd, err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return fmt.Errorf("%s enthält keine go.mod: %w", root, err)
	}

	targets, err := splitTargets(targetsFlag)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	rawDir, err := os.MkdirTemp(out, ".vbxprofiles-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(rawDir)

	// Profile in Archivreihenfolge bauen und sammeln: für jedes Profil erst
	// Windows, dann Linux. So liegen die Plattformvarianten nebeneinander und
	// das Linux-Profil kann auf das unmittelbar vorhergehende Windows-Profil
	// verweisen.
	var items []archiveItem
	for _, profile := range standalone.Profiles() {
		for _, target := range targets {
			raw := filepath.Join(rawDir, target+"_amd64", profile.Name+".bin")
			if err := os.MkdirAll(filepath.Dir(raw), 0o755); err != nil {
				return err
			}
			if !quiet {
				fmt.Printf("Profil %-6s %s/amd64 (%d Namensräume)\n", profile.Name, target, len(profile.Namespaces))
			}
			if err := buildProfile(path, root, target, raw, profile.Tags); err != nil {
				return fmt.Errorf("Profil %s für %s/amd64 konnte nicht gebaut werden: %w", profile.Name, target, err)
			}
			if !quiet {
				fmt.Printf("  -> %s\n", humanSize(fileSize(raw)))
			}
			items = append(items, archiveItem{target: target, profile: profile.Name, path: raw})
		}
	}

	archivePath := filepath.Join(out, filepath.Base(standalone.ProfileArchivePath))
	entries, err := writeArchive(archivePath, items)
	if err != nil {
		return fmt.Errorf("Archiv konnte nicht erzeugt werden: %w", err)
	}
	manifest, err := standalone.EncodeProfileManifest(entries)
	if err != nil {
		return fmt.Errorf("Manifest konnte nicht erzeugt werden: %w", err)
	}
	manifestPath := filepath.Join(out, filepath.Base(standalone.ProfileManifestPath))
	if err := writeFileAtomic(manifestPath, manifest, 0o644); err != nil {
		return fmt.Errorf("Manifest konnte nicht geschrieben werden: %w", err)
	}

	// Die früheren Einzeldateien würden sonst zusätzlich eingebettet.
	for _, target := range []string{"windows", "linux"} {
		if err := os.RemoveAll(filepath.Join(out, target+"_amd64")); err != nil {
			return err
		}
	}

	if !quiet {
		fmt.Printf("Archiv: %s (%s)\n", archivePath, humanSize(fileSize(archivePath)))
		fmt.Printf("Manifest: %s (%d Profile)\n", manifestPath, len(entries))
		fmt.Printf("Profile fertig: %s\n", out)
	}
	return nil
}

// buildProfile baut ein Runtime-Profil für eine Zielplattform.
func buildProfile(goCmd, root, target, out string, profileTags []string) error {
	tags := append([]string{"vbx_trim"}, profileTags...)
	args := []string{
		"build",
		"-trimpath",
		"-buildvcs=false",
		"-ldflags", "-s -w",
		"-tags", strings.Join(tags, ","),
		"-o", out,
		"./cmd/vbxapp",
	}
	cmd := exec.Command(goCmd, args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS="+target, "GOARCH=amd64", "CGO_ENABLED=0")
	output, err := cmd.CombinedOutput()
	if err != nil {
		os.Remove(out)
		return fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// splitTargets liefert die angeforderten Zielplattformen in kanonischer
// Reihenfolge (windows vor linux), damit das Archiv unabhängig von der
// Reihenfolge des Flags deterministisch bleibt.
func splitTargets(s string) ([]string, error) {
	requested := make(map[string]bool)
	for _, part := range strings.Split(s, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		if part != "windows" && part != "linux" {
			return nil, fmt.Errorf("Zielplattform %q nicht unterstützt; erwartet: windows, linux", part)
		}
		requested[part] = true
	}
	if len(requested) == 0 {
		return nil, fmt.Errorf("mindestens eine Zielplattform angeben")
	}
	var out []string
	for _, target := range []string{"windows", "linux"} {
		if requested[target] {
			out = append(out, target)
		}
	}
	return out, nil
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

func humanSize(n int64) string {
	const mib = 1024 * 1024
	if n >= mib {
		return fmt.Sprintf("%.1f MiB", float64(n)/mib)
	}
	return fmt.Sprintf("%d KiB", n/1024)
}
