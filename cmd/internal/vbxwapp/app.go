// Package vbxwapp bündelt die Initialisierung der VBXW-Startprogramme.
package vbxwapp

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"vbxc/vbxw/configfile"
	"vbxc/vbxw/service"
	"vbxc/vbxw/vbxhtml"
)

func LoadConfig(path string) (*configfile.File, error) {
	if configfile.InContainer() {
		return configfile.LoadContainer()
	}
	return configfile.Load(path)
}

func Logger(cfg *configfile.File) (*slog.Logger, io.Closer, error) {
	if cfg.Container {
		return ContainerLogger(cfg.Level(), cfg.LogTarget)
	}
	return service.Logger(cfg.Level())
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

func ContainerLogger(level slog.Level, target string) (*slog.Logger, io.Closer, error) {
	var out io.Writer
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "", "stdout":
		out = os.Stdout
	case "stderr":
		out = os.Stderr
	default:
		return nil, nil, fmt.Errorf("%s %q ist ungültig (erwartet: stdout oder stderr)", configfile.EnvLogTarget, target)
	}
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level})), nopCloser{}, nil
}

func NewSite(cfg *configfile.File, logger *slog.Logger) (*vbxhtml.Site, error) {
	site, err := vbxhtml.New(cfg.Server.Root, vbxhtml.Options{
		MaxBodyBytes: cfg.Request.MaxBody,
		Logger:       logger,
		SessionTTL:   cfg.SessionTimeout(),
		RequireCSRF:  cfg.Request.CSRF,
	})
	if err != nil {
		return nil, fmt.Errorf("Dokumentenverzeichnis: %w", err)
	}
	return site, nil
}
