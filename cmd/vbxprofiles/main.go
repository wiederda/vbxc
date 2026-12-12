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
// Ergebnis: cmd/vbxc/profiles/<ziel>_amd64/<profil>
package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"vbxc/internal/standalone"
)

func main() {
	out := flag.String("out", filepath.Join("cmd", "vbxc", "profiles"), "Zielverzeichnis für die Profile")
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

	targets := splitList(targetsFlag)
	if len(targets) == 0 {
		return fmt.Errorf("mindestens eine Zielplattform angeben")
	}

	for _, target := range targets {
		if target != "windows" && target != "linux" {
			return fmt.Errorf("Zielplattform %q nicht unterstützt; erwartet: windows, linux", target)
		}
		dirName := target + "_amd64"
		targetDir := filepath.Join(out, dirName)
		// Alte Ausgaben entfernen, damit keine veralteten Profile eingebettet
		// werden und die Zuordnung Name -> Datei eindeutig bleibt.
		if err := os.RemoveAll(targetDir); err != nil {
			return err
		}
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return err
		}
		for _, profile := range standalone.Profiles() {
			tags := append([]string{"vbx_trim"}, profile.Tags...)
			raw := filepath.Join(targetDir, profile.Name+".bin")
			dst := filepath.Join(targetDir, profile.Name+".gz")
			args := []string{
				"build",
				"-trimpath",
				"-buildvcs=false",
				"-ldflags", "-s -w",
				"-tags", strings.Join(tags, ","),
				"-o", raw,
				"./cmd/vbxapp",
			}
			if !quiet {
				fmt.Printf("Profil %-6s %s/amd64 (%d Namensräume)\n", profile.Name, target, len(profile.Namespaces))
			}
			cmd := exec.Command(path, args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOOS="+target, "GOARCH=amd64", "CGO_ENABLED=0")
			output, err := cmd.CombinedOutput()
			if err != nil {
				os.Remove(raw)
				os.Remove(dst)
				return fmt.Errorf("Profil %s für %s/amd64 konnte nicht gebaut werden: %w\n%s", profile.Name, target, err, strings.TrimSpace(string(output)))
			}
			rawSize, err := compressFile(raw, dst)
			if err != nil {
				os.Remove(raw)
				return err
			}
			os.Remove(raw)
			if !quiet {
				fmt.Printf("  -> %s (%s, %s gepackt)\n", dst, humanSize(rawSize), humanSize(fileSize(dst)))
			}
		}
	}
	if !quiet {
		fmt.Printf("Profile fertig: %s\n", out)
	}
	return nil
}

// compressFile packt src mit gzip nach dst und liefert die Rohgröße.
func compressFile(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return 0, err
	}
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	zw, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		out.Close()
		return 0, err
	}
	if _, err := io.Copy(zw, in); err != nil {
		zw.Close()
		out.Close()
		os.Remove(dst)
		return 0, err
	}
	if err := zw.Close(); err != nil {
		out.Close()
		os.Remove(dst)
		return 0, err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return 0, err
	}
	return st.Size(), nil
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func humanSize(n int64) string {
	const mib = 1024 * 1024
	if n >= mib {
		return fmt.Sprintf("%.1f MiB", float64(n)/mib)
	}
	return fmt.Sprintf("%d KiB", n/1024)
}
