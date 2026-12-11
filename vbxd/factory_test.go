package vbxd

import (
	"os"
	"testing"

	"vbxc/vbxd/api"
	"vbxc/vbxd/logging"
)

// TestMain installiert für die Runtime-Tests dieselbe API-Implementierung, die
// auch die Varianten vbxd und vbxd-api beim Prozessstart installieren. Ohne
// diese Installation würde jede api.Start-Prozedur erwartungsgemäß mit
// ErrAPIUnavailable abbrechen.
var testAPIFactory APIFactory

func TestMain(m *testing.M) {
	testAPIFactory = func(cfg APIServerConfig, log *logging.Logger) APIServer {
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
	SetAPIFactory(testAPIFactory)
	os.Exit(m.Run())
}
