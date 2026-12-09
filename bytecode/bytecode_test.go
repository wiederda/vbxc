package bytecode

import "testing"

func TestUsesModule(t *testing.T) {
	chunk := &Chunk{Modules: []string{"web,map", " API "}}
	for _, name := range []string{"api", "API", "web", "map"} {
		if !chunk.UsesModule(name) {
			t.Errorf("UsesModule(%q) = false, erwartet true", name)
		}
	}
	for _, name := range []string{"json", "timer", ""} {
		if chunk.UsesModule(name) {
			t.Errorf("UsesModule(%q) = true, erwartet false", name)
		}
	}

	var missing *Chunk
	if missing.UsesModule("api") {
		t.Error("nil-Chunk darf kein Modul verwenden")
	}
}
