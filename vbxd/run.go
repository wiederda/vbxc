package vbxd

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// RunForeground lädt die Konfiguration, startet die Runtime und wartet, bis
// ctx endet. Anschließend wird der Dienst kontrolliert beendet.
func RunForeground(ctx context.Context, cfgPath string) error {
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return err
	}
	return RunConfig(ctx, cfg)
}

// RunConfig startet die Runtime für eine bereits geladene Konfiguration und
// wartet, bis ctx endet.
func RunConfig(ctx context.Context, cfg *Config) error {
	log, err := cfg.NewLogger()
	if err != nil {
		return err
	}
	defer log.Close()

	initialized, err := PrepareAPIKey(cfg, log)
	if err != nil {
		log.Criticalf("API-Schlüssel: %v", err)
		log.EventAPIKeyLoadFailed(err)
		log.EventServiceStartFailed(err)
		return err
	}
	if initialized {
		log.Infof("API-Schlüsselinitialisierung abgeschlossen; Programm wird nicht ausgeführt.")
		return nil
	}

	rt, err := NewRuntime(cfg, log)
	if err != nil {
		log.EventServiceStartFailed(err)
		return err
	}
	if err := rt.Start(ctx); err != nil {
		log.Criticalf("Start fehlgeschlagen: %v", err)
		log.EventServiceStartFailed(err)
		return err
	}

	<-ctx.Done()

	timeout := time.Duration(cfg.ShutdownTimeout) * time.Millisecond
	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := rt.Shutdown(shutdownCtx, ReasonStop); err != nil {
		log.Criticalf("Beendigung: %v", err)
		if errors.Is(err, ErrShutdownTimeout) {
			return fmt.Errorf("Dienst reagiert nicht innerhalb von %s und wird abgebrochen: %w", timeout, err)
		}
		return err
	}
	return nil
}

// LoadConfigByName lädt die Konfiguration eines installierten Dienstes.
func LoadConfigByName(name string) (*Config, string, error) {
	path := ConfigPath(name)
	cfg, err := LoadConfig(path)
	if err != nil {
		return nil, path, err
	}
	return cfg, path, nil
}
