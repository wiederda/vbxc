package standalone

import (
	"sort"
	"strings"
	"testing"
)

func TestProfilesAreConsistent(t *testing.T) {
	known := make(map[string]bool)
	for _, name := range allNamespaces {
		known[name] = true
	}
	seen := make(map[string]bool)
	for _, p := range Profiles() {
		if p.Name == "" {
			t.Fatal("Profil ohne Namen")
		}
		if seen[p.Name] {
			t.Fatalf("Profil %q doppelt", p.Name)
		}
		seen[p.Name] = true
		if len(p.Namespaces) != len(p.Tags) {
			t.Fatalf("Profil %q: %d Namensräume, %d Tags", p.Name, len(p.Namespaces), len(p.Tags))
		}
		for i, ns := range p.Namespaces {
			if !known[ns] {
				t.Fatalf("Profil %q enthält unbekannten Namensraum %q", p.Name, ns)
			}
			if p.Tags[i] != "vbxns_"+ns {
				t.Fatalf("Profil %q: Tag %q passt nicht zu %q", p.Name, p.Tags[i], ns)
			}
		}
	}

	// Jedes Profil muss den Kernbestand enthalten.
	for _, p := range Profiles() {
		for _, ns := range coreNamespaces {
			if !p.contains([]string{ns}) {
				t.Fatalf("Profil %q fehlt der Kern-Namensraum %q", p.Name, ns)
			}
		}
	}

	// api und timer gehören zu VBXD und dürfen in keinem Profil stecken.
	for _, p := range Profiles() {
		for _, ns := range []string{"api", "timer"} {
			if p.contains([]string{ns}) {
				t.Fatalf("Profil %q enthält das VBXD-Modul %q", p.Name, ns)
			}
		}
	}
}

func TestSelectPicksSmallestSufficientProfile(t *testing.T) {
	sizes := map[string]int64{"core": 1_000, "net": 2_000, "db": 3_000, "full": 9_999}

	cases := []struct {
		required []string
		want     string
	}{
		{nil, "core"},
		{[]string{"json"}, "core"},
		{[]string{"json", "string"}, "core"},
		{[]string{"net"}, "net"},
		{[]string{"cert"}, "net"},
		{[]string{"db"}, "db"},
		{[]string{"db", "json"}, "db"},
		{[]string{"db", "net"}, "full"},
		{[]string{"picture"}, "full"},
		{[]string{"git", "ad"}, "full"},
	}
	for _, tc := range cases {
		got, err := Select(tc.required, sizes)
		if err != nil {
			t.Fatalf("Select(%v): %v", tc.required, err)
		}
		if got.Name != tc.want {
			t.Fatalf("Select(%v) = %q, erwartet %q", tc.required, got.Name, tc.want)
		}
	}
}

func TestSelectUsesActualSizes(t *testing.T) {
	// Beide Profile decken json ab; das tatsächlich kleinere gewinnt.
	sizes := map[string]int64{"core": 5_000, "full": 4_000}
	got, err := Select([]string{"json"}, sizes)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "full" {
		t.Fatalf("Select = %q, erwartet full (kleiner laut Größenangabe)", got.Name)
	}
}

func TestSelectUnsupported(t *testing.T) {
	for _, namespace := range []string{"api", "web"} {
		_, err := Select([]string{namespace}, nil)
		if err == nil {
			t.Fatalf("%s darf kein Profil finden", namespace)
		}
		if !strings.Contains(err.Error(), namespace) {
			t.Fatalf("Fehlertext nennt den Namensraum %q nicht: %v", namespace, err)
		}
	}
}

func TestAllNamespacesSortedAndUnique(t *testing.T) {
	cp := append([]string(nil), allNamespaces...)
	sort.Strings(cp)
	for i := 1; i < len(cp); i++ {
		if cp[i] == cp[i-1] {
			t.Fatalf("Namensraum %q doppelt", cp[i])
		}
	}
	if !sort.StringsAreSorted(allNamespaces) {
		t.Fatal("allNamespaces muss sortiert sein")
	}
}

func TestDefaultOutputName(t *testing.T) {
	cases := []struct{ in, target, want string }{
		{`C:\projekte\app.vb`, "windows", `C:\projekte\app.exe`},
		{`C:\projekte\app.vb`, "linux", `C:\projekte\app`},
		{`app.VB`, "windows", `app.exe`},
		{"../tool.vb", "linux", "../tool"},
	}
	for _, tc := range cases {
		if got := DefaultOutputName(tc.in, tc.target); got != tc.want {
			t.Fatalf("DefaultOutputName(%q, %q) = %q, erwartet %q", tc.in, tc.target, got, tc.want)
		}
	}
}
