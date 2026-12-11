// Package apibridge verbindet die VBXD-Runtime mit der HTTP-Server-
// implementierung aus vbxd/api.
//
// Der Kern vbxc/vbxd kennt nur die Schnittstelle vbxd.APIServer und die
// hostneutrale Konfiguration vbxd.APIServerConfig. Varianten mit HTTP-API
// (vbxd und vbxd-api) installieren diese Brücke beim Prozessstart; die reine
// Dienstvariante vbxd-service importiert das Paket nicht.
package apibridge

import (
	"vbxc/vbxd"
	"vbxc/vbxd/api"
	"vbxc/vbxd/logging"
)

// New erzeugt einen HTTP-Server aus der hostneutralen Konfiguration.
func New(cfg vbxd.APIServerConfig, log *logging.Logger) vbxd.APIServer {
	readAllowed := cfg.ReadAllowed
	return api.New(api.Config{
		Bind:           cfg.Bind,
		APIKey:         cfg.APIKey,
		AuthEnabled:    cfg.AuthEnabled,
		TLSCert:        cfg.TLSCert,
		TLSKey:         cfg.TLSKey,
		AllowedMethods: cfg.AllowedMethods,
		MaxBodyBytes:   cfg.MaxBodyBytes,
		AccessCheck:    cfg.AccessCheck,
		ReadAllowed:    &readAllowed,
	}, log, cfg.Handler)
}

// Install macht die HTTP-Serverimplementierung für vbxd.NewRuntime verfügbar.
func Install() {
	vbxd.SetAPIFactory(New)
}
