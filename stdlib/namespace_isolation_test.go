package stdlib

import "testing"

// TestWebNamespaceNotInStdlib stellt sicher, dass die allgemeine
// Standardbibliothek den ausschließlich zu VBXW gehörenden Namespace web
// nicht selbst registriert.
func TestWebNamespaceNotInStdlib(t *testing.T) {
	for _, name := range []string{
		"web.Query", "web.Write", "web.Html", "web.SessionSet",
	} {
		if _, ok := Lookup(name); ok {
			t.Errorf("stdlib registriert %s; der Namespace gehört zu VBXW", name)
		}
	}
}
