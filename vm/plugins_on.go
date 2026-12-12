//go:build !vbx_trim

package vm

import "vbxc/plugin"

// loadPluginModules lädt WASM-Plugins für #use-Module nach. In der normalen
// Runtime (VBXR, VBXD, VBXW) gehört das Plugin-Paket fest dazu; im
// Standalone-Profil wird es über vbx_trim aus dem Binary entfernt.
func loadPluginModules(modules []string) error {
	return plugin.LoadModules(modules)
}
