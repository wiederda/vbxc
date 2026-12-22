package main

import (
	"testing"

	"vbx-core/stdlib"
)

// TestVBXRDoesNotProvideWebNamespace prüft, dass VBXR den ausschließlich zu
// VBXW gehörenden Namespace web nicht registriert.
func TestVBXRDoesNotProvideWebNamespace(t *testing.T) {
	for _, name := range []string{
		"web.Query", "web.Write", "web.Html", "web.SessionSet",
	} {
		if _, ok := stdlib.Lookup(name); ok {
			t.Errorf("VBXR registriert %s; der Namespace gehört zu VBXW", name)
		}
	}
}
