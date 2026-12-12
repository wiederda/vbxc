//go:build vbx_trim

package vm

// loadPluginModules ist im Standalone-Profil absichtlich leer: WASM-Plugins
// werden dort nicht unterstützt, weil die Plugin-Runtime (wazero) nicht
// eingebunden ist. Der Standalone-Build lehnt #use-Module ohne eingebauten
// Namensraum bereits beim Kompilieren ab.
func loadPluginModules([]string) error {
	return nil
}
