package standalone

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"vbxc/bytecode"
	"vbxc/internal/vbxapp"
	"vbxc/jit"
)

// Options steuert einen Standalone-Build.
type Options struct {
	// Chunk ist das kompilierte Programm.
	Chunk *bytecode.Chunk
	// Source ist der Anzeigename der Quelldatei (nur für Meldungen).
	Source string
	// Target ist "windows" oder "linux".
	Target string
	// Out ist der Zieldateiname.
	Out string
	// Profiles ist das eingebettete Dateisystem mit den Runtime-Profilen
	// (Wurzel enthält "profiles/<ziel>_amd64/<profil>").
	Profiles fs.FS
	// Version ist die VBXC-Version für das Manifest.
	Version string
	// Now ist der Build-Zeitpunkt; nil bedeutet time.Now().
	Now time.Time
}

// Result beschreibt das Ergebnis eines Standalone-Builds.
type Result struct {
	Out          string
	Profile      string
	Required     []string
	Namespaces   []string
	Standard     []string
	Size         int64
	ProfileSize  int64
	PayloadSize  int64
	MachineStats jit.Stats
}

// Build erzeugt eine eigenständig ausführbare Datei.
func Build(o Options) (Result, error) {
	var res Result
	if o.Chunk == nil {
		return res, fmt.Errorf("kein Programm zum Bauen")
	}
	target := strings.ToLower(strings.TrimSpace(o.Target))
	if target != "windows" && target != "linux" {
		return res, fmt.Errorf("Ziel-OS %q nicht unterstützt; erwartet: windows oder linux", o.Target)
	}
	if strings.TrimSpace(o.Out) == "" {
		return res, fmt.Errorf("kein Zieldateiname angegeben")
	}
	if mode := o.Chunk.RuntimeMode(); mode != bytecode.ModeInteractive {
		return res, fmt.Errorf("Standalone-Programme sind interaktiv; dieses Programm ist für den Dienstbetrieb (%s) bestimmt und gehört zu VBXD", mode)
	}
	if o.Chunk.HasProc("OnStart") || o.Chunk.HasProc("OnStop") {
		return res, fmt.Errorf("OnStart/OnStop kennzeichnen ein Dienstprogramm; Standalone-Programme unterstützen keine Dienst-Lebenszyklusprozeduren (VBXD)")
	}
	if o.Chunk.UsesModule("api") {
		return res, fmt.Errorf("das Modul 'api' gehört zu VBXD und ist im Standalone-Build nicht verfügbar")
	}
	if o.Chunk.UsesModule("timer") {
		return res, fmt.Errorf("das Modul 'timer' gehört zu VBXD und ist im Standalone-Build nicht verfügbar")
	}

	analysis := Analyze(o.Chunk)
	if len(analysis.Unknown) > 0 {
		return res, fmt.Errorf(
			"#use %s: kein eingebauter Namensraum; WASM-Plugins werden im Standalone-Build nicht unterstützt",
			strings.Join(analysis.Unknown, ", "))
	}

	sizes, err := ProfileSize(o.Profiles, target)
	if err != nil {
		return res, err
	}
	if len(sizes) == 0 {
		return res, fmt.Errorf(
			"in dieser VBXC-Version sind keine Runtime-Profile für %s/amd64 eingebettet; "+
				"bitte VBXC mit den Profilen bauen (go run ./cmd/vbxprofiles, siehe cmd/vbxc/profiles/README.md)", target)
	}
	profile, err := Select(analysis.Required, sizes)
	if err != nil {
		return res, err
	}

	profilePath := ProfileBinaryPath(target, profile.Name)
	compressed, err := fs.ReadFile(o.Profiles, profilePath)
	if err != nil {
		return res, fmt.Errorf("Runtime-Profil %q fehlt in dieser VBXC-Version: %w", profile.Name, err)
	}
	profileBytes, err := gunzip(compressed)
	if err != nil {
		return res, fmt.Errorf("Runtime-Profil %q ist beschädigt: %w", profile.Name, err)
	}

	var payload bytes.Buffer
	stats, ok, err := jit.WriteMachineFile(&payload, target, "amd64", o.Chunk)
	if err != nil {
		return res, err
	}
	if !ok {
		return res, fmt.Errorf("es konnte kein Maschinencode für %s/amd64 erzeugt werden", target)
	}

	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	manifest := vbxapp.Manifest{
		App:        programName(o.Source, o.Chunk),
		GOOS:       target,
		GOARCH:     "amd64",
		Mode:       o.Chunk.RuntimeMode(),
		Profile:    profile.Name,
		Namespaces: profile.Namespaces,
		VBXC:       o.Version,
		Built:      now.Format(time.RFC3339),
	}
	data, err := vbxapp.Append(profileBytes, payload.Bytes(), manifest)
	if err != nil {
		return res, err
	}

	out := filepath.Clean(o.Out)
	if err := os.WriteFile(out, data, 0o755); err != nil {
		os.Remove(out)
		return res, err
	}
	// Windows kennt kein Ausführungsbit; unter Linux muss die Datei startbar
	// sein, auch wenn die Zielpfade über ein gemeinsam genutztes Laufwerk
	// gehen.
	if runtime.GOOS != "windows" {
		_ = os.Chmod(out, 0o755)
	}

	res = Result{
		Out:          out,
		Profile:      profile.Name,
		Required:     analysis.Required,
		Namespaces:   profile.Namespaces,
		Standard:     analysis.Standard,
		Size:         int64(len(data)),
		ProfileSize:  int64(len(profileBytes)),
		PayloadSize:  int64(payload.Len()),
		MachineStats: stats,
	}
	return res, nil
}

// gunzip entpackt ein eingebettetes Runtime-Profil.
func gunzip(data []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// programName leitet einen Anzeigenamen aus Quelldatei oder Chunk ab.
func programName(source string, c *bytecode.Chunk) string {
	if source != "" {
		return filepath.Base(source)
	}
	if c != nil && c.Name != "" {
		return c.Name
	}
	return "Programm"
}

// DefaultOutputName leitet den Zieldateinamen aus der Quelldatei ab:
// app.vb -> app.exe (Windows) bzw. app (Linux). Der Ordner der Quelldatei
// bleibt erhalten – wie beim .vbb-Build.
func DefaultOutputName(source, target string) string {
	base := strings.TrimSuffix(source, filepath.Ext(source))
	if base == "" {
		base = "programm"
	}
	if target == "windows" {
		return base + ".exe"
	}
	return base
}
