package standalone

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"vbx-core/bytecode"
	"vbx-core/compiler"
	"vbx-core/vbxapp"
	"vbx-core/parser"
)

// testProfiles liefert das eingebettete Profilverzeichnis des Repositories.
// Sind die Profile nicht gebaut (Entwicklungsstand), werden die Tests
// übersprungen.
func testProfiles(t *testing.T) fs.FS {
	t.Helper()
	root := filepath.Join("..", "..", "cmd", "vbxc")
	fsys := os.DirFS(root)
	if _, err := fs.Stat(fsys, ProfileArchivePath); err != nil {
		t.Skip("Runtime-Profile nicht gebaut (go run ./cmd/vbxprofiles)")
	}
	if _, err := fs.Stat(fsys, ProfileManifestPath); err != nil {
		t.Skip("Runtime-Profil-Manifest nicht gebaut (go run ./cmd/vbxprofiles)")
	}
	return fsys
}

func compileForTest(t *testing.T, src string, modules ...string) *bytecode.Chunk {
	t.Helper()
	stmts, err := parser.ParseSource(src, parser.Options{File: "test.vb", BaseDir: ".", StrictIncludes: true})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	chunk, err := compiler.Compile("test.vb", stmts)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(modules) > 0 {
		chunk.Modules = append(chunk.Modules, modules...)
	}
	return chunk
}

func TestBuildRunsStandaloneProgram(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Ausführungstest nur unter Windows")
	}
	profiles := testProfiles(t)
	chunk := compileForTest(t, "Print \"Hallo Standalone\"\n")

	out := filepath.Join(t.TempDir(), "app.exe")
	res, err := Build(Options{
		Chunk: chunk, Source: "test.vb", Target: "windows", Out: out,
		Profiles: profiles, Version: "test",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if res.Profile != "core" {
		t.Fatalf("Profil = %q, erwartet core", res.Profile)
	}
	if res.Size <= res.ProfileSize {
		t.Fatalf("Ausgabe (%d) muss größer als das Profil (%d) sein", res.Size, res.ProfileSize)
	}

	manifest, payload, err := vbxapp.ReadExecutable(out)
	if err != nil {
		t.Fatalf("Container lesen: %v", err)
	}
	if manifest.Profile != "core" || manifest.GOOS != "windows" || len(payload) == 0 {
		t.Fatalf("Manifest unerwartet: %+v", manifest)
	}

	cmd := exec.Command(out)
	// Ohne PATH: das Programm darf keine externe Runtime oder Toolchain
	// benötigen.
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot")}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Ausführung: %v (%s)", err, output)
	}
	if !strings.Contains(string(output), "Hallo Standalone") {
		t.Fatalf("Ausgabe = %q", output)
	}
}

func TestBuildSelectsDatabaseProfile(t *testing.T) {
	profiles := testProfiles(t)
	chunk := compileForTest(t, "Print \"db\"\n", "db")
	out := filepath.Join(t.TempDir(), "app.exe")
	res, err := Build(Options{
		Chunk: chunk, Source: "db.vb", Target: "windows", Out: out,
		Profiles: profiles, Version: "test",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if res.Profile != "db" {
		t.Fatalf("Profil = %q, erwartet db", res.Profile)
	}
	// Deutlich kleiner als das Vollprofil, aber größer als der Kern.
	if res.Size >= 25*1024*1024 {
		t.Fatalf("db-Programm ist %d Byte groß; Reduktion fehlt", res.Size)
	}
}

func TestBuildRejectsUnsupportedPrograms(t *testing.T) {
	profiles := testProfiles(t)
	out := filepath.Join(t.TempDir(), "app.exe")

	cases := []struct {
		name string
		src  string
		mods []string
		want string
	}{
		{"api", `Print "x"` + "\n", []string{"api"}, "api"},
		{"timer", `Print "x"` + "\n", []string{"timer"}, "timer"},
		{"plugin", `Print "x"` + "\n", []string{"zip"}, "zip"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chunk := compileForTest(t, tc.src, tc.mods...)
			_, err := Build(Options{Chunk: chunk, Source: "x.vb", Target: "windows", Out: out, Profiles: profiles, Version: "test"})
			if err == nil {
				t.Fatalf("%s wurde akzeptiert", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fehlertext %q enthält %q nicht", err, tc.want)
			}
		})
	}
}

func TestBuildRejectsServiceProgram(t *testing.T) {
	profiles := testProfiles(t)
	chunk := compileForTest(t, "Sub OnStart()\nEnd Sub\nSub OnStop()\nEnd Sub\n")
	if chunk.RuntimeMode() != "service" {
		// Der Compiler setzt den Modus nicht; VBXC macht das. Für den Test
		// setzen wir ihn wie der Build-Pfad.
		chunk.Mode = "service"
	}
	chunk.Mode = "service"
	_, err := Build(Options{Chunk: chunk, Source: "svc.vb", Target: "windows", Out: filepath.Join(t.TempDir(), "svc.exe"), Profiles: profiles, Version: "test"})
	if err == nil {
		t.Fatal("Dienstprogramm wurde als Standalone akzeptiert")
	}
}

// TestBuildContainsNoUnneededNamespaces prüft, dass ein Kernprogramm die
// großen Bibliotheken anderer Profile nicht enthält und ein Datenbankprogramm
// sie enthält.
func TestBuildContainsNoUnneededNamespaces(t *testing.T) {
	profiles := testProfiles(t)
	dir := t.TempDir()

	corePath := filepath.Join(dir, "core.exe")
	if _, err := Build(Options{
		Chunk: compileForTest(t, "Print \"kern\"\n"), Source: "core.vb",
		Target: "windows", Out: corePath, Profiles: profiles, Version: "test",
	}); err != nil {
		t.Fatalf("Core-Build: %v", err)
	}
	dbPath := filepath.Join(dir, "db.exe")
	if _, err := Build(Options{
		Chunk: compileForTest(t, "Print \"db\"\n", "db"), Source: "db.vb",
		Target: "windows", Out: dbPath, Profiles: profiles, Version: "test",
	}); err != nil {
		t.Fatalf("DB-Build: %v", err)
	}

	core, err := os.ReadFile(corePath)
	if err != nil {
		t.Fatal(err)
	}
	db, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		"modernc.org/sqlite",
		"gorilla/websocket",
		"go-git",
		"excelize",
	} {
		if bytes.Contains(core, []byte(marker)) {
			t.Errorf("Kernprogramm enthält %q, obwohl das Profil es nicht vorsieht", marker)
		}
	}
	if !bytes.Contains(db, []byte("modernc.org/sqlite")) {
		t.Error("Datenbankprogramm enthält kein SQLite")
	}
}

// TestBuildSizesReflectProfiles vergleicht die erzeugten Größen mit der
// bisherigen Runtime (vbxrWindowsSize) und untereinander.
func TestBuildSizesReflectProfiles(t *testing.T) {
	profiles := testProfiles(t)
	dir := t.TempDir()

	build := func(name, src string, modules ...string) Result {
		t.Helper()
		res, err := Build(Options{
			Chunk: compileForTest(t, src, modules...), Source: name + ".vb",
			Target: "windows", Out: filepath.Join(dir, name+".exe"),
			Profiles: profiles, Version: "test",
		})
		if err != nil {
			t.Fatalf("Build %s: %v", name, err)
		}
		return res
	}

	core := build("core", "Print 1\n")
	db := build("db", "Print 1\n", "db")
	full := build("full", "Print 1\n", "db", "net", "git")

	if !(core.Size < db.Size && db.Size < full.Size) {
		t.Fatalf("Größen nicht aufsteigend: core=%d db=%d full=%d", core.Size, db.Size, full.Size)
	}
	// Die bisherige Runtime (vbxr, -s -w) ist rund 31,25 MB groß.
	const vbxrWindowsSize = 31254528
	if core.Size >= vbxrWindowsSize {
		t.Fatalf("Kernprogramm (%d Byte) ist nicht kleiner als vbxr (%d Byte)", core.Size, vbxrWindowsSize)
	}
}

// TestBuildAllProfiles prüft alle vier Profilvarianten für Windows und Linux.
func TestBuildAllProfiles(t *testing.T) {
	profiles := testProfiles(t)
	cases := []struct {
		profile string
		modules []string
	}{
		{"core", nil},
		{"net", []string{"net"}},
		{"db", []string{"db"}},
		{"full", []string{"db", "net", "git"}},
	}
	for _, target := range []string{"windows", "linux"} {
		for _, tc := range cases {
			t.Run(target+"/"+tc.profile, func(t *testing.T) {
				ext := ""
				if target == "windows" {
					ext = ".exe"
				}
				out := filepath.Join(t.TempDir(), "app"+ext)
				res, err := Build(Options{
					Chunk: compileForTest(t, "Print 1\n", tc.modules...), Source: "app.vb",
					Target: target, Out: out, Profiles: profiles, Version: "test",
				})
				if err != nil {
					t.Fatalf("Build: %v", err)
				}
				if res.Profile != tc.profile {
					t.Fatalf("Profil = %q, erwartet %q", res.Profile, tc.profile)
				}
				data, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				if target == "windows" {
					if len(data) < 2 || !bytes.Equal(data[:2], []byte("MZ")) {
						t.Fatal("Ausgabe ist keine PE-Datei")
					}
				} else if len(data) < 4 || !bytes.Equal(data[:4], []byte{0x7F, 'E', 'L', 'F'}) {
					t.Fatal("Ausgabe ist keine ELF-Datei")
				}
			})
		}
	}
}

func TestBuildMissingProfiles(t *testing.T) {
	_, err := Build(Options{
		Chunk: compileForTest(t, "Print 1\n"), Source: "app.vb",
		Target: "windows", Out: filepath.Join(t.TempDir(), "app.exe"),
		Profiles: fstest.MapFS{}, Version: "test",
	})
	if err == nil {
		t.Fatal("Build ohne Profile wurde akzeptiert")
	}
	if !strings.Contains(err.Error(), "keine Runtime-Profile") {
		t.Fatalf("Fehlertext = %q", err)
	}
}

func TestBuildRejectsInvalidManifest(t *testing.T) {
	profiles := fstest.MapFS{
		ProfileManifestPath: &fstest.MapFile{Data: []byte("{}")},
	}
	_, err := Build(Options{
		Chunk: compileForTest(t, "Print 1\n"), Source: "app.vb",
		Target: "windows", Out: filepath.Join(t.TempDir(), "app.exe"),
		Profiles: profiles, Version: "test",
	})
	if err == nil {
		t.Fatal("Build mit ungültigem Manifest wurde akzeptiert")
	}
	if !strings.Contains(err.Error(), "Manifest") || !strings.Contains(err.Error(), "ungültig") {
		t.Fatalf("Fehlertext = %q", err)
	}
}

// TestBuildLinuxProducesELF prüft Zielplattform und Manifest für Linux.
func TestBuildLinuxProducesELF(t *testing.T) {
	profiles := testProfiles(t)
	out := filepath.Join(t.TempDir(), "app")
	res, err := Build(Options{
		Chunk: compileForTest(t, "Print \"linux\"\n"), Source: "app.vb",
		Target: "linux", Out: out, Profiles: profiles, Version: "test",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if res.Profile != "core" {
		t.Fatalf("Profil = %q, erwartet core", res.Profile)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 4 || !bytes.Equal(data[:4], []byte{0x7F, 'E', 'L', 'F'}) {
		t.Fatal("Ausgabe ist keine ELF-Datei")
	}
	manifest, _, err := vbxapp.ReadExecutable(out)
	if err != nil {
		t.Fatalf("Container lesen: %v", err)
	}
	if manifest.GOOS != "linux" || manifest.GOARCH != "amd64" {
		t.Fatalf("Manifest meldet %s/%s", manifest.GOOS, manifest.GOARCH)
	}
}
