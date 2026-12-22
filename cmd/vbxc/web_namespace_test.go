package main

import (
	"testing"

	"vbx-core/stdlib"
)

// TestVBXCDoesNotProvideWebNamespace prüft, dass VBXC den ausschließlich zu
// VBXW gehörenden Namespace web nicht registriert.
func TestVBXCDoesNotProvideWebNamespace(t *testing.T) {
	for _, name := range []string{
		"web.Query", "web.Write", "web.Html", "web.SessionSet",
	} {
		if _, ok := stdlib.Lookup(name); ok {
			t.Errorf("VBXC registriert %s; der Namespace gehört zu VBXW", name)
		}
	}
}
